package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

type keyTransport func(*http.Request) (*http.Response, error)

func (f keyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKeyConnection(t *testing.T) {
	var calls []string
	app := &platform.App{DeepSeekKeys: platform.NewDeepSeekKeys(keyTransport(func(r *http.Request) (*http.Response, error) {
		status, body := 200, `{"data":[{"id":"deepseek-flash"}]}`
		if r.URL.Path != "/models" {
			if r.Method != "POST" || r.URL.String() != "https://api.deepseek.com/chat/completions" {
				t.Fatalf("unexpected upstream: %s", r.URL)
			}
			key := r.Header.Get("Authorization")
			calls = append(calls, key)
			body = `{"choices":[{"message":{"content":"OK"}}]}`
			switch key {
			case "Bearer invalid":
				status, body = 401, "private-upstream-error"
			case "Bearer empty":
				body = "{}"
			case "Bearer unpaid":
				status = 402
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))}
	h := handlers{app: app}
	login := httptest.NewRecorder()
	app.SignIn(login, httptest.NewRequest("POST", "https://study.test/api/auth/login", nil), "alice")
	call := func(body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "https://study.test/api/settings/ai/key/test", strings.NewReader(body))
		r.AddCookie(login.Result().Cookies()[0])
		w := httptest.NewRecorder()
		if want == 0 {
			h.saveDeepSeekKey(w, r)
			want = 204
		} else {
			h.testDeepSeekKey(w, r)
		}
		if w.Code != want || strings.Contains(w.Body.String(), "private-upstream-error") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("got %d %s, want %d", w.Code, w.Body.String(), want)
		}
	}
	call(`{"target":"session"}`, 428)
	call(`{"key":"original"}`, 0)
	call(`{"target":"draft","key":"  "}`, 400)
	call(`{"target":"session","key":"new"}`, 400)
	call(`{"target":"draft","key":"invalid"}`, 422)
	call(`{"target":"draft","key":"unpaid"}`, 402)
	call(`{"target":"draft","key":"empty"}`, 502)
	call(`{"target":"draft","key":"new"}`, 204)
	call(`{"target":"session"}`, 204)
	if strings.Join(calls, ",") != "Bearer invalid,Bearer unpaid,Bearer empty,Bearer new,Bearer original" {
		t.Fatalf("wrong test key sequence: %v", calls)
	}
}
