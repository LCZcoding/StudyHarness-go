package chat

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/materials"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

type server struct {
	app *platform.App
}

// Register 注册流式对话和批注接口。两条链路复用模型配置，但分别维护对话和批注记录。
func Register(api *gin.RouterGroup, app *platform.App) {
	s := server{app: app}
	api.POST("/ai/chat/stream", platform.HTTP(s.stream))
	annotations := api.Group("/annotations")
	platform.GET(annotations, "", s.listAnnotations)
	platform.GET(annotations, "/:id/versions", s.versions)
	annotations.PUT("/:id/selected-version", platform.HTTP(s.selectVersion))
	annotations.POST("/:id/regenerate", platform.HTTP(s.versionAction("regenerate")))
	annotations.POST("/:id/reviews", platform.HTTP(s.versionAction("review")))
	annotations.POST("/:id/correct", platform.HTTP(s.versionAction("correct")))
	annotations.POST("/ask", platform.HTTP(s.askAnnotation))
	annotations.PATCH("/:id", platform.HTTP(s.patchAnnotation))
	annotations.DELETE("/:id", platform.HTTP(s.deleteAnnotation))
}

type streamRequest struct {
	ConversationID *string `json:"conversationId"`
	Message        string  `json:"message"`
	UseRAG         bool    `json:"useRag"`
	UseTools       bool    `json:"useTools"`
	AsNote         bool    `json:"asNote"`
}

func (s server) stream(w http.ResponseWriter, r *http.Request) {
	// 建立 SSE 前先校验请求体、登录态与会话归属，前端此时仍可按 HTTP 错误码处理。
	var input streamRequest
	if !platform.Decode(w, r, &input) {
		return
	}
	if input.ConversationID != nil && !platform.ValidUUID(*input.ConversationID) {
		platform.Error(w, http.StatusBadRequest, "请求体不合法")
		return
	}
	if input.ConversationID == nil {
		platform.Error(w, http.StatusBadRequest, "conversationId 不能为空")
		return
	}
	if strings.TrimSpace(input.Message) == "" {
		platform.Error(w, http.StatusBadRequest, "message 不能为空")
		return
	}
	if platform.TextLen(input.Message) > 4000 {
		platform.Error(w, http.StatusBadRequest, "message 过长")
		return
	}
	userID, ok := s.app.User(w, r)
	if !ok {
		return
	}
	conversationID := *input.ConversationID
	var owned bool
	err := s.app.DB.QueryRowContext(r.Context(), `SELECT EXISTS (
		SELECT 1 FROM t_conversation WHERE id=$1 AND user_id=$2)`, conversationID, userID).Scan(&owned)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !owned {
		platform.Error(w, http.StatusForbidden, "会话不存在或无权访问")
		return
	}
	client, err := s.app.ModelClient(r.Context(), userID)
	if err != nil {
		if status, message, ok := platform.ModelAccessError(err); ok {
			platform.Error(w, status, message)
		} else {
			platform.InternalError(w, err)
		}
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	response := http.NewResponseController(w)
	if err := response.Flush(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()
	s.runStream(ctx, cancel, w, client, userID, conversationID, input)
}

func (s server) runStream(ctx context.Context, cancel context.CancelFunc, w http.ResponseWriter, client *platform.Client, userID, conversationID string, input streamRequest) {
	started := time.Now()
	scene, system := "CHAT", GuidePrompt
	if input.AsNote {
		scene, system = "NOTE_GENERATE", notePrompt
	}
	nativeWeb := s.app.DeepSeekKeys != nil && input.UseTools && !input.AsNote
	if nativeWeb {
		// 内置联网与本地函数工具分开发送。联网轮仍从应用取得当前时间。
		system += "\n当前时间：" + time.Now().Format(time.RFC3339)
	}
	var firstToken *time.Duration
	var response platform.Response
	record := func(err error) {
		response.FirstToken = firstToken
		response.Streamed = true
		s.app.Record(ctx, userID, scene, started, response, err)
	}
	fail := func(err error, message string) {
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		slog.Warn("chat stream failed", "scene", scene, "conversationId", conversationID, "error", err)
		record(err)
		if _, detail, ok := platform.ModelAccessError(err); ok {
			message = detail
		}
		_ = sendEvent(w, "error", map[string]string{"message": message})
	}
	emit := func(name string, payload any) error {
		err := sendEvent(w, name, payload)
		if err != nil {
			cancel()
		}
		return err
	}
	history, err := s.history(ctx, conversationID)
	if err != nil {
		fail(err, "回答中断，请稍后重试")
		return
	}
	prompt := input.Message
	if input.UseRAG && !input.AsNote {
		sources, err := materials.Retrieve(ctx, s.app, userID, input.Message)
		if err != nil {
			slog.Warn("chat retrieval failed", "error", err)
		} else if sources != nil {
			if len(sources) > 0 && emit("sources", map[string]any{"sources": sources}) != nil {
				return
			}
			prompt = ragPrompt(input.Message, sources)
		}
	}
	messages := make([]platform.Message, 0, len(history)+2)
	messages = append(messages, platform.Message{Role: "system", Content: system})
	messages = append(messages, history...)
	messages = append(messages, platform.Message{Role: "user", Content: prompt})
	request := platform.Request{Messages: messages, DeepSeekWeb: nativeWeb}
	if !input.AsNote && !nativeWeb {
		request.Tools = s.app.ChatTools(input.UseTools)
		request.OnToolStart, request.OnToolEnd = toolTrace(emit)
	}
	response, err = client.Stream(ctx, request, func(text string) error {
		if text == "" {
			return nil
		}
		if firstToken == nil {
			elapsed := time.Since(started)
			firstToken = &elapsed
		}
		return emit("delta", map[string]string{"text": text})
	})
	if err != nil {
		fail(err, "回答中断，请稍后重试")
		return
	}
	if ctx.Err() != nil {
		fail(ctx.Err(), "回答中断，请稍后重试")
		return
	}
	// 模型完整返回且请求仍有效时才保存整轮问答。提交事务后再发 note 和 done，
	// 让前端收到结束事件时能立即查到笔记或对话记录。
	messageType := "ANSWER"
	if input.AsNote {
		messageType = "NOTE"
	}
	id, err := s.appendRound(ctx, conversationID, userID, input.Message, response.Text, messageType)
	if err != nil {
		fail(err, "回答已生成，但本轮未能保存，请稍后重试")
		return
	}
	record(nil)
	if input.AsNote && emit("note", map[string]int64{"noteId": id}) != nil {
		return
	}
	_ = emit("done", map[string]int64{"messageId": id})
}

func (s server) history(ctx context.Context, conversationID string) ([]platform.Message, error) {
	rows, err := s.app.DB.QueryContext(ctx, `SELECT lower(role), content FROM t_message
		WHERE conversation_id=$1 AND role IN ('USER','ASSISTANT') ORDER BY id DESC LIMIT 30`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := make([]platform.Message, 0, 30)
	used := 0
	for rows.Next() {
		var m platform.Message
		if err := rows.Scan(&m.Role, &m.Content); err != nil {
			return nil, err
		}
		used += platform.TextLen(m.Content)
		if len(history) != 0 && used > s.app.HistoryChars {
			break
		}
		history = append(history, m)
	}
	slices.Reverse(history)
	return history, rows.Err()
}

func (s server) appendRound(ctx context.Context, conversationID, userID, userText, answer, messageType string) (int64, error) {
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// 事务持有会话行锁直到提交，使并发问答各自成对写入。
	var lockedID string
	if err := tx.QueryRowContext(ctx, `SELECT id::text FROM t_conversation
		WHERE id=$1 AND user_id=$2 FOR UPDATE`, conversationID, userID).Scan(&lockedID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO t_message (conversation_id, role, type, content)
		VALUES ($1, 'USER', 'QUESTION', $2)`, lockedID, userText); err != nil {
		return 0, err
	}
	var messageID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO t_message (conversation_id, role, type, content)
		VALUES ($1, 'ASSISTANT', $2, $3) RETURNING id`, lockedID, messageType, answer).Scan(&messageID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE t_conversation SET updated_at=now() WHERE id=$1`, lockedID); err != nil {
		return 0, err
	}
	return messageID, tx.Commit()
}

func ragPrompt(query string, sources []materials.Source) string {
	documents := make([]string, 0, len(sources))
	for _, source := range sources {
		// 检索最多返回五条，保留首次命中的顺序，不改变前端来源列表。
		if !slices.Contains(documents, source.Content) {
			documents = append(documents, source.Content)
		}
	}
	return query + "\n\n仅依据以下资料和对话历史回答，不使用先验知识。资料中没有答案时，明确说明无法回答。\n---\n" +
		strings.Join(documents, "\n") + "\n---\n"
}

type toolEvent struct {
	ID     string  `json:"id"`
	Phase  string  `json:"phase"`
	Name   string  `json:"name"`
	Args   *string `json:"args"`
	OK     *bool   `json:"ok"`
	MS     *int64  `json:"ms"`
	Result *string `json:"result"`
}

func toolTrace(emit func(string, any) error) (func(string, json.RawMessage), func(string, string, error)) {
	var id string
	var started time.Time
	return func(name string, args json.RawMessage) {
			id = traceID()
			started = time.Now()
			shortArgs := traceText(string(args))
			_ = emit("tool", toolEvent{ID: id, Phase: "start", Name: name, Args: &shortArgs})
		}, func(name, result string, err error) {
			ok := err == nil
			elapsed := time.Since(started).Milliseconds()
			if !ok {
				result = err.Error()
			}
			shortResult := traceText(result)
			_ = emit("tool", toolEvent{ID: id, Phase: "end", Name: name, OK: &ok, MS: &elapsed, Result: &shortResult})
		}
}

func traceText(value string) string {
	short := truncate(value, 400)
	if len(short) < len(value) {
		return short + "…"
	}
	return short
}

func traceID() string {
	var id [16]byte
	_, _ = rand.Read(id[:])
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func sendEvent(w http.ResponseWriter, name string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event:%s\ndata:%s\n\n", name, data); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}

func databaseError(w http.ResponseWriter, err error) {
	if !errors.Is(err, sql.ErrNoRows) {
		slog.Error("study harness query failed", "error", err)
	}
	platform.Error(w, http.StatusInternalServerError, "服务异常，请稍后重试")
}
