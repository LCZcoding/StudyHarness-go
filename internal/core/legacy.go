package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

type legacy struct {
	app        *platform.App
	guide      string
	dataDir    string
	mcpURL     string
	locks      [64]sync.Mutex
	agentChats sync.Map
}

// RegisterLegacy 保留旧版对话和 LiManus 的访问路径，供现有调用方继续使用。
func RegisterLegacy(api *gin.RouterGroup, app *platform.App, guide, dataDir, mcpURL string) {
	h := &legacy{app: app, guide: guide, dataDir: dataDir, mcpURL: mcpURL}
	platform.GET(api, "/ai/love_app/chat/sync", func(w http.ResponseWriter, r *http.Request) {
		h.guideChat(w, r, false)
	})
	platform.GET(api, "/ai/love_app/chat/sse", func(w http.ResponseWriter, r *http.Request) {
		h.guideChat(w, r, true)
	})
	platform.GET(api, "/ai/manus/chat", h.manusChat)
}

func (h *legacy) historyKey(r *http.Request, kind string) (string, func()) {
	chatID := r.URL.Query().Get("chatId")
	if chatID == "" {
		return "", func() {}
	}
	digest := sha256.Sum256([]byte(kind + "\x00" + h.app.UserID(r) + "\x00" + chatID))
	lock := &h.locks[int(digest[0])%len(h.locks)]
	lock.Lock()
	return hex.EncodeToString(digest[:]), lock.Unlock
}

func (h *legacy) guideChat(w http.ResponseWriter, r *http.Request, stream bool) {
	prompt := r.URL.Query().Get("message")
	if strings.TrimSpace(prompt) == "" {
		platform.Error(w, http.StatusBadRequest, "message 不能为空")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()
	key, unlock := h.historyKey(r, "guide")
	defer unlock()
	request := platform.Request{Messages: h.messages(h.guide, h.loadGuide(key), prompt)}
	if stream {
		startLegacySSE(w)
	}
	var reply platform.Response
	var err error
	if stream {
		reply, err = h.app.AI.Stream(ctx, request, func(text string) error { return legacyEvent(w, text) })
	} else {
		reply, err = h.app.AI.Complete(ctx, request)
	}
	if err != nil {
		if stream {
			slog.Warn("legacy stream failed", "error", err)
			_ = legacyEvent(w, "执行错误: 模型调用失败")
		} else {
			platform.InternalError(w, err)
		}
		return
	}
	h.saveGuide(key, h.addReply(request.Messages[1:], reply.Text))
	if !stream {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(reply.Text))
	}
}

const manusPrompt = `You are LiManus, an all-capable AI assistant, aimed at solving any task presented by the user.
You have various tools at your disposal that you can call upon to efficiently complete complex requests.
Based on user needs, proactively select the most appropriate tool or combination of tools.
For complex tasks, break down the problem into steps. After using each tool, clearly explain the result and suggest next steps.
Use the terminate tool when you have finished using tools and are ready to give the final answer.`

func (h *legacy) manusChat(w http.ResponseWriter, r *http.Request) {
	startLegacySSE(w)
	prompt := r.URL.Query().Get("message")
	if strings.TrimSpace(prompt) == "" {
		_ = legacyEvent(w, "错误：不能使用空提示词运行代理")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	key, unlock := h.historyKey(r, "manus")
	defer unlock()
	prior, _ := h.agentChats.Load(key)
	history, _ := prior.([]platform.Message)

	tools := h.app.ChatTools(true)
	if userID := h.app.UserID(r); userID != "" {
		root, err := openToolRoot(h.dataDir, userID)
		if err != nil {
			slog.Warn("open agent workspace", "error", err)
		} else {
			defer root.Close()
			tools = append(tools, localTools(root)...)
		}
	}
	if h.mcpURL != "" {
		tools = append(tools, imageSearchTool(h.mcpURL))
	}
	terminated := false
	tools = append(tools, platform.Tool{
		Name: "doTerminate", Description: "Terminate tool use and return the final answer",
		Parameters: platform.ToolParams(nil),
		Run: func(context.Context, json.RawMessage) (string, error) {
			terminated = true
			return "Task terminated", nil
		},
	})
	request := platform.Request{
		Messages: h.messages(manusPrompt, history, prompt), Tools: tools, MaxToolTurns: 20,
		DoneUsingTools: func() bool { return terminated },
	}
	step := 0
	request.OnToolEnd = func(name, result string, _ error) {
		step++
		if err := legacyEvent(w, fmt.Sprintf("Step %d: %s\n%s", step, name, result)); err != nil {
			cancel()
		}
	}
	result, err := h.app.AI.Complete(ctx, request)
	if err != nil {
		slog.Warn("agent execution failed", "error", err)
		_ = legacyEvent(w, "执行错误: 模型调用失败")
		return
	}
	if key != "" {
		h.agentChats.Store(key, h.addReply(request.Messages[1:], result.Text))
	}
	if result.Text != "" {
		_ = legacyEvent(w, result.Text)
	}
}

func (h *legacy) messages(system string, history []platform.Message, prompt string) []platform.Message {
	messages := []platform.Message{{Role: "system", Content: system}}
	messages = append(messages, history...)
	return append(messages, platform.Message{Role: "user", Content: prompt})
}

func (h *legacy) addReply(history []platform.Message, text string) []platform.Message {
	history = append(history, platform.Message{Role: "assistant", Content: text})
	total := 0
	for i := len(history) - 1; i >= 0; i-- {
		total += platform.TextLen(history[i].Content)
		if i < len(history)-2 && (total > h.app.HistoryChars || len(history)-i > 30) {
			return history[i+1:]
		}
	}
	return history
}

func (h *legacy) loadGuide(key string) []platform.Message {
	if key == "" {
		return nil
	}
	content, err := os.ReadFile(filepath.Join(h.dataDir, "chat-memory", key+".json"))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("read legacy chat history", "error", err)
		}
		return nil
	}
	var history []platform.Message
	if err := json.Unmarshal(content, &history); err != nil {
		slog.Warn("decode legacy chat history", "error", err)
		return nil
	}
	return history
}

func (h *legacy) saveGuide(key string, history []platform.Message) {
	if key == "" {
		return
	}
	if err := h.writeGuide(key, history); err != nil {
		slog.Warn("write legacy chat history", "error", err)
	}
}

func (h *legacy) writeGuide(key string, history []platform.Message) error {
	dir := filepath.Join(h.dataDir, "chat-memory")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".chat-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(history)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, key+".json"))
}

func startLegacySSE(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
}

func legacyEvent(w http.ResponseWriter, text string) error {
	var frame strings.Builder
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		frame.WriteString("data: ")
		frame.WriteString(line)
		frame.WriteByte('\n')
	}
	frame.WriteByte('\n')
	_, err := w.Write([]byte(frame.String()))
	if err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}
