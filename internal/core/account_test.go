package core

import (
	"database/sql"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"golang.org/x/crypto/bcrypt"
)

func TestEmailRegistrationAndLoginWithPostgres(t *testing.T) {
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STUDYHARNESS_TEST_DATABASE_URL is unset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// Match the real varchar columns. Using text hides PostgreSQL parameter inference errors.
	if _, err := db.Exec(`CREATE TEMP TABLE t_user (
		id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
		username varchar(50) NOT NULL UNIQUE,
		password_hash varchar(100) NOT NULL,
		email varchar(254) UNIQUE
	)`); err != nil {
		t.Fatal(err)
	}
	app := &platform.App{DB: db, SMTPUser: "test", SMTPPassword: "unused"}
	h := handlers{app: app, email: newEmailService(app), limits: newAuthLimits()}
	register := func(name string, status int) {
		t.Helper()
		h.email.codes["register:reader@example.com"] = emailChallenge{"123456", time.Now().Add(time.Minute), 5}
		body := fmt.Sprintf(`{"username":%q,"email":"Reader@example.com","password":"local-test","code":"123456"}`, name)
		w := httptest.NewRecorder()
		h.register(w, httptest.NewRequest("POST", "/api/auth/register", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("register: got %d, want %d: %s", w.Code, status, w.Body)
		}
	}
	register("reader", 201)
	register("other", 409)
	for _, name := range []string{"reader", "READER@example.com"} {
		body := fmt.Sprintf(`{"username":%q,"password":"local-test"}`, name)
		w := httptest.NewRecorder()
		h.login(w, httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body)))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"username":"reader"`) {
			t.Fatalf("login as %s: %d %s", name, w.Code, w.Body)
		}
	}
}

func TestEmailResetWithPostgres(t *testing.T) {
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STUDYHARNESS_TEST_DATABASE_URL is unset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TEMP TABLE t_user(id text, email text, password_hash text);
		INSERT INTO t_user VALUES ('reader', 'reader@example.com', 'old')`); err != nil {
		t.Fatal(err)
	}
	app := &platform.App{DB: db, SMTPUser: "test", SMTPPassword: "unused"}
	h := handlers{app: app, email: newEmailService(app), limits: newAuthLimits()}
	h.email.codes["reset:reader@example.com:reader"] = emailChallenge{"123456", time.Now().Add(time.Minute), 5}
	login := httptest.NewRecorder()
	app.SignIn(login, httptest.NewRequest("POST", "/api/auth/login", nil), "reader")
	session := httptest.NewRequest("GET", "/api/auth/session", nil)
	session.AddCookie(login.Result().Cookies()[0])
	reset := func(password string, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"email":"reader@example.com","purpose":"reset","code":"123456","newPassword":%q}`, password)
		w := httptest.NewRecorder()
		h.updateAccount(w, httptest.NewRequest("POST", "/api/auth/reset", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("got %d, want %d: %s", w.Code, status, w.Body)
		}
	}
	reset("short", 400)
	if app.UserID(session) != "reader" {
		t.Fatal("invalid password revoked the session")
	}
	reset("valid-password", 204)
	reset("other-password", 400)
	var hash string
	if err := db.QueryRow("SELECT password_hash FROM t_user WHERE id='reader'").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("valid-password")) != nil || app.UserID(session) != "" {
		t.Fatal("password reset or session invalidation failed")
	}
}

func TestEmailChallengeScopeAndExpiry(t *testing.T) {
	s := newEmailService(&platform.App{})
	const email = "reader@example.com"
	if normalizedEmail(" Reader@EXAMPLE.com ") != email || normalizedEmail("reader@example.com\r\nBcc: test@example.com") != "" {
		t.Fatal("address normalization")
	}
	key := "register:" + email
	good := emailChallenge{"123456", time.Now().Add(time.Minute), 5}
	verify := func(key, code string) bool { return s.verify(httptest.NewRecorder(), key, code) }
	s.codes[key] = good
	if verify("reset:"+email, "123456") || !verify(key, "123456") || verify(key, "123456") {
		t.Fatal("wrong scope or replay")
	}
	s.codes[key] = good
	for range 5 {
		if verify(key, "654321") {
			t.Fatal("wrong code")
		}
	}
	if verify(key, "123456") {
		t.Fatal("retry limit")
	}
	s.codes[key] = emailChallenge{"123456", time.Now().Add(-time.Minute), 5}
	if verify(key, "123456") {
		t.Fatal("expired code")
	}
}
