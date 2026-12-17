package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestChatRouteAccess(t *testing.T) {
	for mode, keys := range map[string]*platform.DeepSeekKeys{"server": nil, "byok": platform.NewDeepSeekKeys(nil)} {
		t.Run(mode, func(t *testing.T) {
			router := newRouter(&platform.App{DeepSeekKeys: keys}, t.TempDir(), t.TempDir(), "")
			for _, path := range []string{"/api/ai/love_app/chat/sync", "/api/ai/love_app/chat/sse", "/api/ai/manus/chat"} {
				for _, method := range []string{http.MethodGet, http.MethodHead} {
					w := httptest.NewRecorder()
					router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
					if w.Code != http.StatusNotFound {
						t.Errorf("%s %s: got %d, want 404", method, path, w.Code)
					}
				}
			}
			body := strings.NewReader(`{"conversationId":"c81901c3-d4da-4848-8a37-57c178dfd73a","message":"hello"}`)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/ai/chat/stream", body))
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("anonymous chat: got %d, want 401", w.Code)
			}
		})
	}
}

func TestGinRoutesMatchOpenAPI(t *testing.T) {
	router := newRouter(&platform.App{}, t.TempDir(), t.TempDir(), "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/api-docs", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d, want 200", response.Code)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(response.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Paths) == 0 {
		t.Fatal("OpenAPI contains no paths")
	}
	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for path, operations := range doc.Paths {
		segments := strings.Split(path, "/")
		for i, segment := range segments {
			if strings.HasPrefix(segment, "{") {
				segments[i] = ":" + strings.Trim(segment, "{}")
			}
		}
		route := "/api" + strings.Join(segments, "/")
		for method := range operations {
			if !registered[strings.ToUpper(method)+" "+route] {
				t.Errorf("OpenAPI route %s %s is not registered", method, path)
			}
			if method == "get" && !registered[http.MethodHead+" "+route] {
				t.Errorf("GET %s has no HEAD route", path)
			}
		}
	}
}

func TestGinHTTPFallbackAndCORS(t *testing.T) {
	frontendDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(frontendDir, "index.html"), []byte("frontend"), 0600); err != nil {
		t.Fatal(err)
	}
	const origin = "http://localhost:5173"
	handler := cors(newRouter(&platform.App{}, frontendDir, t.TempDir(), ""), origin)
	for _, tc := range []struct {
		method, path, allow, body string
		status                    int
	}{
		{http.MethodGet, "/api/health", "", "ok", 200},
		{http.MethodHead, "/api/health", "", "", 200},
		{http.MethodGet, "/materials", "", "frontend", 200},
		{http.MethodGet, "/api/unknown", "", "接口不存在", 404},
		{http.MethodGet, "/api/auth/login", "", "接口不存在", 404},
		{http.MethodPut, "/api/auth/logout", "GET, HEAD, POST", "Method Not Allowed", 405},
		{http.MethodPost, "/api/auth/logout", "", "", 204},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, nil)
			request.Header.Set("Origin", origin)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.status || !strings.Contains(response.Body.String(), tc.body) {
				t.Errorf("got %d %q, want %d containing %q", response.Code, response.Body.String(), tc.status, tc.body)
			}
			if allow := response.Header().Get("Allow"); allow != tc.allow {
				t.Errorf("Allow = %q, want %q", allow, tc.allow)
			}
			if got := response.Header().Get("Access-Control-Allow-Origin"); got != origin {
				t.Errorf("CORS origin = %q, want %q", got, origin)
			}
		})
	}
}
