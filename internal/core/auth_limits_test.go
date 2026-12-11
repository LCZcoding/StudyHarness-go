package core

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func TestAuthThrottleRecovers(t *testing.T) {
	limit := newAuthLimits().loginAccount
	now := time.Now()
	for attempt := 0; attempt < 5; attempt++ {
		if ok, _ := limit.allow("learner", now); !ok {
			t.Fatal("expected the initial allowance")
		}
	}
	if ok, retry := limit.allow("learner", now); ok || retry != 30*time.Second {
		t.Fatalf("allow = %v, retry = %v", ok, retry)
	}
	if ok, _ := limit.allow("learner", now.Add(30*time.Second)); !ok {
		t.Fatal("expected a new attempt after the retry interval")
	}
	if ok, _ := limit.allow("another-learner", now); !ok {
		t.Fatal("expected a separate account bucket")
	}
	limit.allow("new-learner", now.Add(authBucketTTL+time.Minute))
	if _, ok := limit.buckets["learner"]; ok {
		t.Fatal("expired bucket was retained")
	}
}

func TestAuthClientIPOnlyTrustsConfiguredProxy(t *testing.T) {
	h := handlers{app: &platform.App{HTTPSProxyIP: netip.MustParseAddr("127.0.0.1")}}
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("X-Real-IP", "2001:db8:7:8::dead")
	if ip := h.clientIP(r); ip != "192.0.2.10" {
		t.Fatalf("untrusted client was identified as %s", ip)
	}
	r.RemoteAddr = "127.0.0.1:1234"
	if ip := h.clientIP(r); ip != "2001:db8:7:8::/64" {
		t.Fatalf("forwarded address was identified as %s", ip)
	}
	r.Header.Add("X-Real-IP", "192.0.2.11")
	if ip := h.clientIP(r); ip != "127.0.0.1" {
		t.Fatalf("ambiguous forwarded address was identified as %s", ip)
	}
}

func TestAuthRoutesLimitMalformedRequestsAndCloseRegistration(t *testing.T) {
	app := &platform.App{}
	router := gin.New()
	Register(router.Group("/api"), app)
	for _, test := range []struct {
		path  string
		burst int
	}{
		{"/api/auth/login", 10},
		{"/api/auth/register", 3},
	} {
		for attempt := 0; attempt <= test.burst; attempt++ {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, test.path, strings.NewReader("{}")))
			if attempt == test.burst {
				if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
					t.Fatalf("%s got %d without useful throttling headers", test.path, rec.Code)
				}
			} else if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s attempt %d got %d", test.path, attempt, rec.Code)
			}
		}
	}

	app.RegistrationClosed = true
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader("{}")))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("closed registration got %d", rec.Code)
	}
}

func TestMissingUserHashUsesNormalBcryptCost(t *testing.T) {
	cost, err := bcrypt.Cost([]byte(missingUserHash))
	if err != nil || cost != bcrypt.DefaultCost {
		t.Fatalf("cost = %d, error = %v", cost, err)
	}
}
