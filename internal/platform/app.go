package platform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const sessionCookie = "JSESSIONID"
const sessionIdle = 15 * 24 * time.Hour

type App struct {
	DB            *sql.DB
	AI            *Client
	DeepSeekKeys  *DeepSeekKeys
	HistoryChars  int
	VectorEnabled bool
	TavilyKey     string
	SecureCookies bool

	sessionMu   sync.Mutex
	sessions    map[string]session
	lastCleanup time.Time
}

type session struct {
	userID  string
	expires time.Time
}

// SignIn 轮换当前浏览器的会话令牌，并通过 HttpOnly Cookie 返回新令牌。
// 当前会话存放在进程内，浏览器提交令牌后由服务端检查用户身份和闲置期限。
func (a *App) SignIn(w http.ResponseWriter, r *http.Request, userID string) {
	token := hex.EncodeToString(randBytes(32))
	now := time.Now()
	a.sessionMu.Lock()
	if a.sessions == nil {
		a.sessions = make(map[string]session)
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		delete(a.sessions, cookie.Value)
	}
	if now.Sub(a.lastCleanup) >= time.Minute {
		for key, current := range a.sessions {
			if !now.Before(current.expires) {
				delete(a.sessions, key)
			}
		}
		a.lastCleanup = now
	}
	a.sessions[token] = session{userID: userID, expires: now.Add(sessionIdle)}
	a.sessionMu.Unlock()

	a.setSessionCookie(w, token, int(sessionIdle/time.Second))
}

func (a *App) setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/api",
		MaxAge: maxAge, HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}

func randBytes(size int) []byte {
	value := make([]byte, size)
	rand.Read(value)
	return value
}

// SignOut 移除服务端会话，同时清除浏览器保存的令牌，包括已经在服务器过期的令牌。
func (a *App) SignOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.sessionMu.Lock()
		delete(a.sessions, cookie.Value)
		a.sessionMu.Unlock()
	}
	a.setSessionCookie(w, "", -1)
}

// User 读取当前用户身份。会话无效时直接返回统一的 401 JSON 响应。
func (a *App) User(w http.ResponseWriter, r *http.Request) (string, bool) {
	if userID, token := a.sessionUser(r); userID != "" {
		a.setSessionCookie(w, token, int(sessionIdle/time.Second))
		return userID, true
	}
	Error(w, http.StatusUnauthorized, "未登录")
	return "", false
}

// UserID 只认服务端保存的会话。命中时延长服务端闲置期限，过期时移除会话。
// 读取、续期与登出共用互斥锁，使并发请求对同一个令牌的操作按顺序生效。
func (a *App) UserID(r *http.Request) string {
	userID, _ := a.sessionUser(r)
	return userID
}

func (a *App) sessionUser(r *http.Request) (string, string) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		now := time.Now()
		a.sessionMu.Lock()
		current, ok := a.sessions[cookie.Value]
		valid := ok && now.Before(current.expires)
		if valid {
			current.expires = now.Add(sessionIdle)
			a.sessions[cookie.Value] = current
		} else if ok {
			delete(a.sessions, cookie.Value)
		}
		a.sessionMu.Unlock()
		if valid {
			return current.userID, cookie.Value
		}
	}
	return "", ""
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
	start := time.Now()
	messages := []Message{{Role: "user", Content: prompt}}
	if system != "" {
		messages = append([]Message{{Role: "system", Content: system}}, messages...)
	}
	client, err := a.ModelClient(ctx, userID)
	if err != nil {
		return "", err
	}
	response, err := client.Complete(ctx, Request{Messages: messages})
	a.Record(ctx, userID, scene, start, response, err)
	return response.Text, err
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
