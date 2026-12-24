package materials

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

func TestMaterialsEndpointsPostgres(t *testing.T) {
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STUDYHARNESS_TEST_DATABASE_URL is unset")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	schema := fmt.Sprintf("materials_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.ExecContext(ctx, "drop schema "+schema+" cascade"); err != nil {
			t.Error(err)
		}
	}()
	connection, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := connection.Query()
	query.Set("search_path", schema+",public")
	connection.RawQuery = query.Encode()
	db, err := sql.Open("postgres", connection.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, dbschema.Schema); err != nil {
		t.Fatal(err)
	}
	var owner, other string
	for username, id := range map[string]*string{"owner": &owner, "other": &other} {
		if err := db.QueryRowContext(ctx, `insert into t_user(username,password_hash) values ($1,'unused') returning id::text`, username).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	app := &platform.App{DB: db}
	mux := gin.New()
	Register(mux.Group("/api"), app, t.TempDir())
	session := func(user string) *http.Cookie {
		w := httptest.NewRecorder()
		app.SignIn(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil), user)
		return w.Result().Cookies()[0]
	}
	call := func(method, path, contentType string, body io.Reader, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/knowledge-items"+path, body)
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s returned %d, expected %d. Body %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	ownerSession := session(owner)
	create := func(want int) *httptest.ResponseRecorder {
		t.Helper()
		body := strings.NewReader(`{"title":"调度笔记","content":"# 排队\n队列中的任务依次执行 🙂。"}`)
		return call(http.MethodPost, "", "application/json", body, ownerSession, want)
	}
	call(http.MethodGet, "", "", nil, nil, http.StatusUnauthorized)
	created := create(http.StatusCreated)
	var document createResponse
	if err := json.Unmarshal(created.Body.Bytes(), &document); err != nil || len(document.Sections) != 1 || document.Sections[0].Summary != nil {
		t.Fatalf("material was not saved with null summary: %s (%v)", created.Body.String(), err)
	}
	id := document.Sections[0].KnowledgeItemID
	if created.Header().Get("Location") != "/knowledge-items/"+id {
		t.Fatal("created material is missing its location")
	}
	create(http.StatusBadRequest)
	call(http.MethodGet, "/"+id, "", nil, session(other), http.StatusForbidden)
	detail := call(http.MethodGet, "/"+id, "", nil, ownerSession, http.StatusOK)
	if !strings.Contains(detail.Body.String(), "队列中的任务依次执行") {
		t.Fatal("reading detail did not return the material content")
	}
	var upload bytes.Buffer
	w := multipart.NewWriter(&upload)
	file, err := w.CreateFormFile("file", "练习.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, strings.Repeat("复习任务按到期时间排序。", 20)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, "/upload", w.FormDataContentType(), &upload, ownerSession, http.StatusCreated)
	listed := call(http.MethodGet, "", "", nil, ownerSession, http.StatusOK)
	var documents []documentView
	if err := json.Unmarshal(listed.Body.Bytes(), &documents); err != nil || len(documents) != 2 || documents[0].DocTitle != "练习" ||
		documents[1].CreatedAt.IsZero() || !documents[0].CreatedAt.After(documents[1].CreatedAt) ||
		len(documents[1].Sections) != 1 || documents[1].Sections[0].Status != "NOT_STARTED" || documents[1].Sections[0].KnowledgeItemID != id {
		t.Fatalf("wrong document list: %s (%v)", listed.Body.String(), err)
	}
}
