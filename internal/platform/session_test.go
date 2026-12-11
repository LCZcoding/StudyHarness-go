package platform

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestExpiredSessionResourcesAreCleared(t *testing.T) {
	app := &App{DeepSeekKeys: &DeepSeekKeys{}}
	login := httptest.NewRecorder()
	app.SignIn(login, httptest.NewRequest("POST", "/api/auth/login", nil), "account")
	cookie := login.Result().Cookies()[0]
	req := httptest.NewRequest("GET", "/api/settings/ai", nil)
	req.AddCookie(cookie)
	if _, ok := app.User(httptest.NewRecorder(), req); !ok {
		t.Fatal("expected valid session")
	}
	current := app.findSession(cookie.Value)
	current.mu.Lock()
	current.deepSeekKey = "local-test-key"
	current.expires = time.Now().Add(-time.Second)
	current.mu.Unlock()

	app.expireSessions(time.Now())
	if app.findSession(cookie.Value) != nil || current.deepSeekKey != "" {
		t.Fatal("expired session or its temporary Key remains in memory")
	}
	_, err := app.ModelClient(req.Context(), "account")
	if status, _, ok := ModelAccessError(err); !ok || status != http.StatusUnauthorized {
		t.Fatal("a previous request context can still use the expired session")
	}
	if _, ok := app.User(httptest.NewRecorder(), req); ok {
		t.Fatal("expired cookie authenticated")
	}
}

func TestIsHTTPSOnlyTrustsConfiguredProxy(t *testing.T) {
	app := &App{HTTPSProxyIP: netip.MustParseAddr("127.0.0.1")}
	for _, test := range []struct {
		url     string
		peer    string
		headers []string
		want    bool
	}{
		{"https://study.test/api", "192.0.2.4:1234", nil, true},
		{"http://study.test/api", "127.0.0.1:1234", []string{"https"}, true},
		{"http://study.test/api", "192.0.2.4:1234", []string{"https"}, false},
		{"http://study.test/api", "127.0.0.1:1234", []string{"http", "https"}, false},
		{"http://study.test/api", "127.0.0.1:1234", []string{"https, http"}, false},
		{"http://study.test/api", "127.0.0.1:1234", nil, false},
	} {
		req := httptest.NewRequest("PUT", test.url, nil)
		req.RemoteAddr = test.peer
		req.Header["X-Forwarded-Proto"] = test.headers
		if got := app.IsHTTPS(req); got != test.want {
			t.Errorf("%s from %s with %v: IsHTTPS = %v, want %v", test.url, test.peer, test.headers, got, test.want)
		}
	}
}
