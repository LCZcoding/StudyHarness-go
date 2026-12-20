package platform

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

type App struct {
	DB                     *sql.DB
	AI                     *Client
	DeepSeekKeys           *DeepSeekKeys
	HistoryChars           int
	VectorEnabled          bool
	SMTPUser, SMTPPassword string
	TavilyKey              string
	PDFFont                string
	OfficeCommand          string
	SecureCookies          bool
	HTTPSProxyIP           netip.Addr
	RegistrationClosed     bool
	AnalyticsAdmin         string
	FriendName             string
	FriendURL              string

	sessionMu sync.Mutex
	sessions  map[string]*session
}

func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(body); err != nil {
		slog.Debug("write JSON response", "error", err)
	}
}

func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"message": message})
}

func InternalError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	Error(w, http.StatusInternalServerError, "服务异常")
}

func Decode(w http.ResponseWriter, r *http.Request, target any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 6<<20))
	if err == nil && !strings.EqualFold(strings.TrimSpace(string(body)), "null") {
		err = json.Unmarshal(body, target)
		if err == nil {
			return true
		}
	}
	Error(w, http.StatusBadRequest, "请求体不合法")
	return false
}

func ValidUUID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	part := strings.ReplaceAll(s, "-", "")
	if len(part) != 32 {
		return false
	}
	_, err := hex.DecodeString(part)
	return err == nil
}

func TextLen(s string) int {
	size := 0
	for _, r := range s {
		size += utf16.RuneLen(r)
	}
	return size
}

func (a *App) Complete(ctx context.Context, userID, scene, system, prompt string) (string, error) {
	return a.completeMessage(ctx, userID, scene, system, Message{Role: "user", Content: prompt})
}

// ExplainImage 沿用当前账号的模型连接，浏览器 Key 仍由浏览器直连 DeepSeek。
func (a *App) ExplainImage(ctx context.Context, userID, system, prompt, dataURL string) (string, error) {
	return a.completeMessage(ctx, userID, "ANNOTATION_VISION", system, Message{Role: "user", Content: prompt, ImageURL: dataURL})
}

var ErrIncompleteAnswer = errors.New("model reached its output limit")

func (a *App) completeMessage(ctx context.Context, userID, scene, system string, input Message) (string, error) {
	messages := []Message{input}
	if system != "" {
		messages = append([]Message{{Role: "system", Content: system}}, messages...)
	}
	answer, _, err := a.CompleteMessages(ctx, userID, scene, messages)
	return answer, err
}

// CompleteMessages retains role boundaries and the model used for each saved answer.
func (a *App) CompleteMessages(ctx context.Context, userID, scene string, messages []Message) (string, string, error) {
	start := time.Now()
	client, err := a.ModelClient(ctx, userID)
	if err != nil {
		return "", "", err
	}
	response, err := client.Complete(ctx, Request{Messages: messages})
	if err == nil && response.LengthLimited && strings.HasPrefix(scene, "ANNOTATION") {
		err = ErrIncompleteAnswer
	}
	a.Record(ctx, userID, scene, start, response, err)
	model := ""
	if client != nil {
		model = client.Model
	}
	return response.Text, model, err
}

func (a *App) Record(ctx context.Context, userID, scene string, started time.Time, result Response, callErr error) {
	if userID == "" || a.DB == nil {
		return
	}
	var firstToken, errorCode any
	var providerError *ProviderError
	switch {
	case errors.Is(callErr, context.Canceled):
		errorCode = "CANCELED"
	case errors.Is(callErr, context.DeadlineExceeded):
		errorCode = "TIMEOUT"
	case errors.As(callErr, &providerError):
		errorCode = "PROVIDER_ERROR"
	case callErr != nil:
		errorCode = "MODEL_ERROR"
	}
	prompt, completion := result.PromptTokens, result.CompletionTokens
	if result.Streamed || callErr != nil {
		prompt, completion = nil, nil
	}
	if result.FirstToken != nil {
		firstToken = result.FirstToken.Milliseconds()
	}
	metricCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_, err := a.DB.ExecContext(metricCtx, `
		insert into t_ai_call (user_id, scene, latency_ms, first_token_ms,
			prompt_tokens, completion_tokens, success, error_code)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`,
		userID, scene, time.Since(started).Milliseconds(), firstToken, prompt, completion, callErr == nil, errorCode)
	if err != nil {
		slog.Warn("record model metrics", "scene", scene, "error", err)
	}
}
