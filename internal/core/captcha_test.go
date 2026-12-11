package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"golang.org/x/time/rate"
)

func TestCaptchaIsBoundAndCanOnlyBeSubmittedOnce(t *testing.T) {
	store := newCaptchaChallenges()
	now := time.Now()
	id := strings.Repeat("a", 32)
	challenge := captchaChallenge{
		purpose: captchaRegister, source: "192.0.2.1",
		answer: sha256.Sum256([]byte("01234")), expires: now.Add(captchaTTL),
	}
	store.add(id, challenge, now)
	if store.verify(id, "01234", captchaRegister, "192.0.2.2", now) ||
		store.verify(id, "01234", captchaLogin, challenge.source, now) {
		t.Fatal("a different source or purpose verified the challenge")
	}
	if !store.verify(id, "01234", captchaRegister, challenge.source, now) ||
		store.verify(id, "01234", captchaRegister, challenge.source, now) {
		t.Fatal("the correct answer should verify exactly once")
	}
	store.add(id, challenge, now)
	if store.verify(id, "99999", captchaRegister, challenge.source, now) ||
		store.verify(id, "01234", captchaRegister, challenge.source, now) {
		t.Fatal("an incorrect attempt must invalidate the challenge")
	}
	store.add(id, challenge, now)
	if store.verify(id, "01234", captchaRegister, challenge.source, challenge.expires) {
		t.Fatal("an expired challenge verified")
	}
}

func TestCaptchaRouteServesPrivatePNGAndRequiresProofToRegister(t *testing.T) {
	router := gin.New()
	Register(router.Group("/api"), &platform.App{})
	call := func(method, path, body, address string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = address
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
		return rec
	}
	issued := call(http.MethodPost, "/api/auth/captcha", `{"purpose":"register"}`, "192.0.2.1:1234")
	var challenge struct{ ID, ImageURL string }
	if err := json.Unmarshal(issued.Body.Bytes(), &challenge); err != nil ||
		issued.Code != http.StatusOK || len(challenge.ID) != 32 || !strings.HasSuffix(challenge.ImageURL, challenge.ID) {
		t.Fatalf("invalid challenge response: %d %s", issued.Code, issued.Body)
	}
	if strings.Contains(issued.Body.String(), "answer") || issued.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("challenge response exposed private or cacheable data")
	}
	image := call(http.MethodGet, challenge.ImageURL, "", "192.0.2.1:8765")
	decoded, err := png.Decode(image.Body)
	if image.Code != http.StatusOK || image.Header().Get("Content-Type") != "image/png" ||
		image.Header().Get("Cache-Control") != "no-store" || err != nil || decoded.Bounds().Dx() != 176 {
		t.Fatalf("expected an uncached captcha PNG, status %d, error %v", image.Code, err)
	}
	if rec := call(http.MethodGet, challenge.ImageURL, "", "192.0.2.2:1234"); rec.Code != http.StatusNotFound {
		t.Fatal("a different source received the image")
	}
	if rec := call(http.MethodHead, challenge.ImageURL, "", "192.0.2.1:1234"); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatal("HEAD must return the image metadata without writing a body")
	}
	result := call(http.MethodPost, "/api/auth/register", `{"username":"learner","password":"test-password"}`, "192.0.2.1:1234")
	if result.Code != http.StatusForbidden || !strings.Contains(result.Body.String(), "captcha_required") {
		t.Fatalf("registration without proof returned %d %s", result.Code, result.Body)
	}
}

func TestCaptchaRegistrationAndLoginWithPostgres(t *testing.T) {
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STUDYHARNESS_TEST_DATABASE_URL is unset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(`CREATE TEMP TABLE t_user (
		id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
		username text NOT NULL UNIQUE, password_hash text NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	h := handlers{app: &platform.App{DB: db}, limits: newAuthLimits(), captcha: newCaptchaChallenges()}
	h.limits.work = rate.NewLimiter(rate.Inf, 1)
	call := func(handler http.HandlerFunc, address, password, purpose string, withCaptcha bool) *httptest.ResponseRecorder {
		t.Helper()
		input := credentials{Username: "learner", Password: password}
		if withCaptcha {
			now := time.Now()
			input.CaptchaID = strings.Repeat("b", 32)
			input.CaptchaAnswer = "54321"
			h.captcha.add(input.CaptchaID, captchaChallenge{
				purpose: purpose, source: strings.Split(address, ":")[0],
				answer: sha256.Sum256([]byte(input.CaptchaAnswer)), expires: now.Add(captchaTTL),
			}, now)
		}
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/"+purpose, strings.NewReader(string(body)))
		req.RemoteAddr = address
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}
	result := call(h.register, "192.0.2.1:1234", "correct-password", captchaRegister, true)
	if result.Code != http.StatusCreated || len(result.Result().Cookies()) == 0 {
		t.Fatalf("registration with proof failed: %d %s", result.Code, result.Body)
	}
	for attempt := 1; attempt <= loginCaptchaAfter; attempt++ {
		src := fmt.Sprintf("192.0.2.%d:1234", attempt+1)
		result = call(h.login, src, "incorrect-password", captchaLogin, false)
		if result.Code != http.StatusUnauthorized ||
			strings.Contains(result.Body.String(), "captcha_required") != (attempt == loginCaptchaAfter) {
			t.Fatalf("failed login %d returned %d %s", attempt, result.Code, result.Body)
		}
	}
	result = call(h.login, "192.0.2.10:1234", "correct-password", captchaLogin, false)
	if result.Code != http.StatusForbidden || !strings.Contains(result.Body.String(), "captcha_required") {
		t.Fatal("a different source bypassed the account challenge")
	}
	result = call(h.login, "192.0.2.10:1234", "correct-password", captchaLogin, true)
	if result.Code != http.StatusOK || len(result.Result().Cookies()) == 0 {
		t.Fatalf("login with proof failed: %d %s", result.Code, result.Body)
	}
	result = call(h.login, "192.0.2.11:1234", "correct-password", captchaLogin, false)
	if result.Code != http.StatusOK {
		t.Fatalf("successful login should clear the account challenge, got %d %s", result.Code, result.Body)
	}
}
