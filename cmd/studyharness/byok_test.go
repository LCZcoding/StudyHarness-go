package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestDeepSeekSettingsAndChatWithPostgres(t *testing.T) {
	db := accountTestDB(t)
	transport := &deepSeekTestTransport{t: t}
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	keys, err := platform.NewDeepSeekKeys(db, secret, transport)
	if err != nil {
		t.Fatal(err)
	}
	app := &platform.App{DB: db, DeepSeekKeys: keys, HistoryChars: 8000}
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	router := newRouter(app, t.TempDir(), t.TempDir(), "")
	call := func(method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://study.test"+path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: status %d, want %d, response %s", method, path, w.Code, status, w.Body)
		}
		return w
	}
	register := func(username string) *http.Cookie {
		t.Helper()
		res := call("POST", "/api/auth/register", fmt.Sprintf(`{"username":%q,"password":"local-test-123"}`, username), nil, 201)
		cookie := res.Result().Cookies()[0]
		if !cookie.HttpOnly || cookie.MaxAge != 15*24*60*60 {
			t.Fatalf("registration did not return a persistent HttpOnly cookie")
		}
		return cookie
	}
	alice, bob := register("test-alice"), register("test-bob")
	restored := call("GET", "/api/auth/session", "", alice, 200)
	if !strings.Contains(restored.Body.String(), "test-alice") || restored.Result().Cookies()[0].MaxAge != alice.MaxAge {
		t.Fatal("session restoration did not renew the authenticated account")
	}
	newConversation := func(cookie *http.Cookie) string {
		t.Helper()
		res := call("POST", "/api/conversations", `{"mode":"FREE_CHAT"}`, cookie, 201)
		var conversation struct{ ConversationID string }
		if err := json.Unmarshal(res.Body.Bytes(), &conversation); err != nil || conversation.ConversationID == "" {
			t.Fatalf("missing conversation ID: %v, %s", err, res.Body)
		}
		return fmt.Sprintf(`{"conversationId":%q,"message":"第一题","useTools":true}`, conversation.ConversationID)
	}
	aliceChat, bobChat := newConversation(alice), newConversation(bob)
	call("GET", "/api/settings/ai", "", nil, 401)
	call("POST", "/api/ai/chat/stream", aliceChat, alice, 428)
	call("PUT", "/api/settings/ai/key", `{"key":"test-alice-key","storageMode":"remembered"}`, alice, 204)
	call("PUT", "/api/settings/ai/key", `{"key":"invalid-key","storageMode":"remembered"}`, alice, 422)
	configuration := call("GET", "/api/settings/ai", "", alice, 200).Body.String()
	if !strings.Contains(configuration, `"storageMode":"remembered"`) || strings.Contains(configuration, "test-alice-key") {
		t.Fatal("account settings must expose status only")
	}
	call("POST", "/api/ai/chat/stream", bobChat, bob, 428)
	call("PUT", "/api/settings/ai/key", `{"key":"test-bob-key","storageMode":"remembered"}`, bob, 204)
	call("POST", "/api/ai/chat/stream", aliceChat, bob, 403)
	for _, test := range []struct {
		cookie     *http.Cookie
		body, want string
	}{
		{alice, aliceChat, "来自账号甲"},
		{bob, bobChat, "来自账号乙"},
	} {
		response := call("POST", "/api/ai/chat/stream", test.body, test.cookie, 200)
		if !strings.Contains(response.Body.String(), test.want) || !strings.Contains(response.Body.String(), "event:done") {
			t.Fatalf("unexpected stream %s", response.Body)
		}
	}
	var cleartext bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM t_user_deepseek_key
		WHERE ciphertext IN (convert_to('test-alice-key','UTF8'), convert_to('test-bob-key','UTF8')))`).Scan(&cleartext); err != nil || cleartext {
		t.Fatalf("saved API Keys must be encrypted, query error %v", err)
	}
	call("DELETE", "/api/settings/ai/key", "", alice, 204)
	call("POST", "/api/ai/chat/stream", aliceChat, alice, 428)
	call("POST", "/api/ai/chat/stream", bobChat, bob, 200)
	logout := call("POST", "/api/auth/logout", "", alice, 204)
	if logout.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("logout did not clear the browser cookie")
	}
	call("GET", "/api/auth/session", "", alice, 401)
}

func TestDeepSeekStorageModesWithPostgres(t *testing.T) {
	db := accountTestDB(t)
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	makeApp := func() *platform.App {
		t.Helper()
		keys, err := platform.NewDeepSeekKeys(db, secret, &deepSeekTestTransport{t: t})
		if err != nil {
			t.Fatal(err)
		}
		return &platform.App{DB: db, DeepSeekKeys: keys, HistoryChars: 8000}
	}
	app := makeApp()
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	router := newRouter(app, t.TempDir(), t.TempDir(), "")
	const settings, settingKey = "/api/settings/ai", "/api/settings/ai/key"
	call := func(method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://study.test"+path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: status %d, want %d, response %s", method, path, res.Code, status, res.Body)
		}
		for _, key := range []string{"test-alice-key", "test-bob-key", "invalid-key"} {
			if strings.Contains(res.Body.String(), key) || strings.Contains(fmt.Sprint(res.Header()), key) {
				t.Fatalf("%s %s leaked a Key", method, path)
			}
		}
		return res
	}
	auth := func(action, username string, status int) *http.Cookie {
		t.Helper()
		body := fmt.Sprintf(`{"username":%q,"password":"local-test-123"}`, username)
		return call("POST", "/api/auth/"+action, body, nil, status).Result().Cookies()[0]
	}
	assertMode := func(cookie *http.Cookie, mode platform.KeyStorageMode, remembered bool) {
		t.Helper()
		res := call("GET", settings, "", cookie, 200)
		var got struct {
			platform.DeepSeekKeyStatus
			Configured bool
		}
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil ||
			got.StorageMode != mode || got.HasRememberedKey != remembered || got.Configured != (mode != "") {
			t.Fatalf("unexpected settings for mode %q: %s", mode, res.Body)
		}
	}
	countRemembered := func(want int) {
		t.Helper()
		var got int
		if err := db.QueryRow("SELECT count(*) FROM t_user_deepseek_key").Scan(&got); err != nil || got != want {
			t.Fatalf("remembered rows = %d, want %d, error %v", got, want, err)
		}
	}
	alice := auth("register", "test-alice", 201)
	otherAlice := auth("login", "test-alice", 200)
	bob := auth("register", "test-bob", 201)
	conversation := call("POST", "/api/conversations", `{"mode":"FREE_CHAT"}`, alice, 201)
	var info struct{ ConversationID string }
	if err := json.Unmarshal(conversation.Body.Bytes(), &info); err != nil || info.ConversationID == "" {
		t.Fatal("missing conversation ID")
	}
	chat := fmt.Sprintf(`{"conversationId":%q,"message":"第一题","useTools":true}`, info.ConversationID)
	assertChat := func(cookie *http.Cookie, want string) {
		t.Helper()
		response := call("POST", "/api/ai/chat/stream", chat, cookie, 200).Body.String()
		if !strings.Contains(response, want) || !strings.Contains(response, "event:done") {
			t.Fatalf("unexpected stream %s", response)
		}
	}

	// 明文 HTTP 及非受信任来源伪造的转发头都不能提交 Key。
	plain := httptest.NewRequest("PUT", settingKey, strings.NewReader(`{"key":"test-alice-key"}`))
	plain.AddCookie(alice)
	plain.Header.Set("X-Forwarded-Proto", "https")
	rejected := httptest.NewRecorder()
	router.ServeHTTP(rejected, plain)
	if rejected.Code != 403 {
		t.Fatalf("HTTP key submission returned %d, want 403", rejected.Code)
	}

	call("PUT", settingKey, `{"key":"test-alice-key"}`, alice, 204)
	countRemembered(0)
	assertMode(alice, platform.KeySession, false)
	assertMode(otherAlice, "", false)
	call("POST", "/api/ai/chat/stream", chat, otherAlice, 428)
	assertChat(alice, "来自账号甲")
	summary := call("POST", "/api/knowledge-items", `{"title":"队列笔记","content":"# 排队\n队列中的任务依次执行。"}`, alice, 201)
	if !strings.Contains(summary.Body.String(), `"summary":"来自账号甲"`) {
		t.Fatal("the non-streaming summary did not use the active session Key")
	}
	call("PUT", settingKey, `{"key":"invalid-key","storageMode":"remembered"}`, alice, 422)
	assertMode(alice, platform.KeySession, false)
	assertChat(alice, "来自账号甲")
	call("PUT", settingKey, `{"key":"test-bob-key","storageMode":"session"}`, otherAlice, 204)
	assertChat(otherAlice, "来自账号乙")
	call("DELETE", settingKey, "", alice, 204)
	assertMode(alice, "", false)
	assertChat(otherAlice, "来自账号乙")
	call("POST", "/api/auth/logout", "", otherAlice, 204)
	call("GET", settings, "", otherAlice, 401)
	otherAlice = auth("login", "test-alice", 200)
	assertMode(otherAlice, "", false)

	call("PUT", settingKey, `{"key":"test-bob-key","storageMode":"remembered"}`, alice, 204)
	countRemembered(1)
	assertMode(otherAlice, platform.KeyRemembered, true)
	call("PUT", settingKey, `{"key":"test-alice-key"}`, otherAlice, 409)
	call("PUT", settingKey, `{"key":"invalid-key","storageMode":"session","forgetRemembered":true}`, otherAlice, 422)
	countRemembered(1)
	assertChat(alice, "来自账号乙")
	call("PUT", settingKey, `{"key":"test-alice-key","storageMode":"session","forgetRemembered":true}`, otherAlice, 204)
	countRemembered(0)
	assertMode(alice, "", false)
	assertChat(otherAlice, "来自账号甲")

	call("PUT", settingKey, `{"key":"test-bob-key","storageMode":"remembered"}`, bob, 204)
	restarted := makeApp()
	router = newRouter(restarted, t.TempDir(), t.TempDir(), "")
	call("GET", settings, "", otherAlice, 401)
	assertMode(auth("login", "test-alice", 200), "", false)
	assertMode(auth("login", "test-bob", 200), platform.KeyRemembered, true)
	countRemembered(1)
}

type deepSeekTestTransport struct{ t *testing.T }

func (m *deepSeekTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "api.deepseek.com" {
		m.t.Fatalf("unexpected upstream %s", r.URL)
	}
	key := r.Header.Get("Authorization")
	answer := map[string]string{"Bearer test-alice-key": "来自账号甲", "Bearer test-bob-key": "来自账号乙"}[key]
	status, body := http.StatusOK, ""
	switch {
	case answer == "":
		status = http.StatusUnauthorized
	case r.Method == "GET" && r.URL.Path == "/models":
		body = `{"data":[{"id":"deepseek-flash"}]}`
	case r.Method == "POST" && r.URL.Path == "/chat/completions":
		var payload struct {
			Model  string
			Stream bool
			Tools  []struct{ Type string }
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			m.t.Fatal(err)
		}
		if payload.Model != "deepseek-flash" {
			m.t.Error("wrong DeepSeek model")
		}
		if payload.Stream {
			if len(payload.Tools) != 2 || payload.Tools[0].Type != "deepseek_web_search" {
				m.t.Error("wrong DeepSeek web tools")
			}
			body = fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", answer)
		} else {
			body = fmt.Sprintf(`{"choices":[{"message":{"role":"assistant","content":%q}}]}`, answer)
		}
	default:
		m.t.Errorf("unexpected provider route %s %s", r.Method, r.URL.Path)
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}

func TestUpgradeV2BackfillsStableDocumentID(t *testing.T) {
	db := accountTestDB(t)
	// 在临时 schema 中模拟已有 V2 章节，保留原章节 ID 以验证迁移只回填关联。
	if _, err := db.Exec(dbschema.Schema + `
		ALTER TABLE t_knowledge_item DROP COLUMN document_id;
		DROP TABLE t_knowledge_document, t_study_document, t_material_folder;
	`); err != nil {
		t.Fatal(err)
	}
	var userID, sectionID string
	if err := db.QueryRow(`INSERT INTO t_user (username,password_hash) VALUES ('v2-test','unused') RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO t_knowledge_item (user_id,title,doc_title,section_no,content)
		VALUES ($1,'第 1 章','原资料',1,'原正文') RETURNING id::text`, userID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if err := initialize(context.Background(), &platform.App{DB: db}, true); err != nil {
		t.Fatal(err)
	}
	var documentID, content string
	if err := db.QueryRow(`SELECT document_id::text,content FROM t_knowledge_item WHERE id=$1`, sectionID).Scan(&documentID, &content); err != nil {
		t.Fatal(err)
	}
	if !platform.ValidUUID(documentID) || content != "原正文" {
		t.Fatal("migration did not preserve the section and backfill its document ID")
	}
	if _, err := db.Exec(dbschema.MigrationV4); err != nil {
		t.Fatal(err)
	}
	var repeatedID string
	if err := db.QueryRow(`SELECT document_id::text FROM t_knowledge_item WHERE id=$1`, sectionID).Scan(&repeatedID); err != nil || repeatedID != documentID {
		t.Fatalf("repeating V4 changed the document ID, error %v", err)
	}
}

func accountTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STUDYHARNESS_TEST_DATABASE_URL is unset")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("account_test_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA IF EXISTS " + name + " CASCADE"); err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	if _, err := admin.Exec("CREATE SCHEMA " + name); err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	params := target.Query()
	params.Set("search_path", name)
	target.RawQuery = params.Encode()
	db, err := sql.Open("postgres", target.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
