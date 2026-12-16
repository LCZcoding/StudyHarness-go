package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"maps"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const sessionCookie = "JSESSIONID"
const sessionIdle = 15 * 24 * time.Hour

type sessionContextKey struct{}

type session struct {
	userID string

	mu          sync.Mutex
	expires     time.Time
	deepSeekKey string
}

// SignIn 轮换登录令牌。旧会话关联的临时 Key 随旧会话一起清除。
func (a *App) SignIn(w http.ResponseWriter, r *http.Request, userID string) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.discardSession(cookie.Value)
	}
	var random [32]byte
	rand.Read(random[:])
	token := hex.EncodeToString(random[:])

	a.sessionMu.Lock()
	if a.sessions == nil {
		a.sessions = make(map[string]*session)
	}
	a.sessions[token] = &session{userID: userID, expires: time.Now().Add(sessionIdle)}
	a.sessionMu.Unlock()

	a.setSessionCookie(w, token, int(sessionIdle/time.Second))
}

func (a *App) setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/api",
		MaxAge: maxAge, HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}

// SignOut 清除当前会话及其临时 Key。浏览器长存副本由设置页单独管理。
func (a *App) SignOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.discardSession(cookie.Value)
	}
	a.setSessionCookie(w, "", -1)
}

// User 认证并续期，将本次通过认证的会话交给后续业务。同账号的多个会话各有独立的状态。
func (a *App) User(w http.ResponseWriter, r *http.Request) (string, bool) {
	if current, token := a.sessionUser(r); current != nil {
		ctx := context.WithValue(r.Context(), sessionContextKey{}, current)
		// 浏览器返回的模型文本由用户端提供。旧版服务器工具和代理入口使用原服务端模型通道。
		if id := r.Header.Get("X-Study-Browser-Model"); r.Method == http.MethodPost && a.IsHTTPS(r) && id != "" {
			ctx = context.WithValue(ctx, browserModelContextKey{}, &browserModelRequest{id: id, ctx: r.Context()})
		}
		*r = *r.WithContext(ctx)
		a.setSessionCookie(w, token, int(sessionIdle/time.Second))
		return current.userID, true
	}
	Error(w, http.StatusUnauthorized, "未登录")
	return "", false
}

// UserID 为旧版入口读取用户身份，每次命中会话时沿用现有的闲置续期规则。
func (a *App) UserID(r *http.Request) string {
	if current, _ := a.sessionUser(r); current != nil {
		return current.userID
	}
	return ""
}

func (a *App) sessionUser(r *http.Request) (*session, string) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil, ""
	}
	current := a.findSession(cookie.Value)
	if current == nil {
		return nil, ""
	}
	current.mu.Lock()
	defer current.mu.Unlock()
	now := time.Now()
	if !now.Before(current.expires) {
		a.removeLockedSession(cookie.Value, current)
		return nil, ""
	}
	current.expires = now.Add(sessionIdle)
	return current, cookie.Value
}

func (a *App) findSession(token string) *session {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	return a.sessions[token]
}

func (a *App) discardSession(token string) {
	current := a.findSession(token)
	if current == nil {
		return
	}
	current.mu.Lock()
	defer current.mu.Unlock()
	a.removeLockedSession(token, current)
}

// removeLockedSession 必须在持有该会话的锁时调用。清空过期时间会让已经取到引用的请求也拒绝使用。
func (a *App) removeLockedSession(token string, current *session) {
	current.expires = time.Time{}
	current.deepSeekKey = ""
	a.sessionMu.Lock()
	delete(a.sessions, token)
	a.sessionMu.Unlock()
}

// RunSessionCleanup 随服务生命周期运行，回收从此不再发请求的过期会话。
func (a *App) RunSessionCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case now := <-ticker.C:
			a.expireSessions(now)
		case <-ctx.Done():
			return
		}
	}
}

func (a *App) expireSessions(now time.Time) {
	a.sessionMu.Lock()
	snapshot := maps.Clone(a.sessions)
	a.sessionMu.Unlock()
	for token, current := range snapshot {
		if !current.mu.TryLock() {
			continue
		}
		if !now.Before(current.expires) {
			a.removeLockedSession(token, current)
		}
		current.mu.Unlock()
	}
}

// IsHTTPS 认可直接 TLS，或来自配置中的反代地址且由反代写入的单个 HTTPS 标记。
func (a *App) IsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	forwarded := r.Header.Values("X-Forwarded-Proto")
	return err == nil && a.HTTPSProxyIP.IsValid() && peer.Addr().Unmap() == a.HTTPSProxyIP.Unmap() &&
		len(forwarded) == 1 && strings.EqualFold(strings.TrimSpace(forwarded[0]), "https")
}

// RevokeUser clears every local login, including session-scoped model credentials.
func (a *App) RevokeUser(user string) {
	a.sessionMu.Lock()
	tokens := make([]string, 0)
	for token, current := range a.sessions {
		if current.userID == user {
			tokens = append(tokens, token)
		}
	}
	a.sessionMu.Unlock()
	for _, token := range tokens {
		a.discardSession(token)
	}
}
