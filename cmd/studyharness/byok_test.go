package main

import (
	"context"
	"database/sql"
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
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/net/websocket"
)

func TestDeepSeekSettingsAndChatWithPostgres(t *testing.T) {
	db := accountTestDB(t)
	transport := &deepSeekTestTransport{t: t}
	keys := platform.NewDeepSeekKeys(transport)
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
	signIn := func(username string) *http.Cookie {
		t.Helper()
		createBYOKTestAccount(t, db, username)
		res := call("POST", "/api/auth/login", fmt.Sprintf(`{"username":%q,"password":"local-test-123"}`, username), nil, 200)
		cookie := res.Result().Cookies()[0]
		if !cookie.HttpOnly || cookie.MaxAge != 15*24*60*60 {
			t.Fatalf("login did not return a persistent HttpOnly cookie")
		}
		return cookie
	}
	alice, bob := signIn("test-alice"), signIn("test-bob")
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
	call("PUT", "/api/settings/ai/key", `{"key":"test-alice-key"}`, alice, 204)
	call("PUT", "/api/settings/ai/key", `{"key":"invalid-key"}`, alice, 422)
	configuration := call("GET", "/api/settings/ai", "", alice, 200).Body.String()
	if !strings.Contains(configuration, `"storageMode":"session"`) || strings.Contains(configuration, "test-alice-key") {
		t.Fatal("account settings must expose status only")
	}
	call("POST", "/api/ai/chat/stream", bobChat, bob, 428)
	call("PUT", "/api/settings/ai/key", `{"key":"test-bob-key"}`, bob, 204)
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
	var keyTableExists bool
	if err := db.QueryRow(`SELECT to_regclass('t_user_deepseek_key') IS NOT NULL`).Scan(&keyTableExists); err != nil || keyTableExists {
		t.Fatalf("startup must not create a Key table, query error %v", err)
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

func TestDeepSeekSessionDoesNotUseLegacyTableWithPostgres(t *testing.T) {
	db := accountTestDB(t)
	makeApp := func() *platform.App {
		keys := platform.NewDeepSeekKeys(&deepSeekTestTransport{t: t})
		return &platform.App{DB: db, DeepSeekKeys: keys, HistoryChars: 8000}
	}
	app := makeApp()
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	legacySchema, err := os.ReadFile("../../db/account-schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(legacySchema)); err != nil {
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
	signIn := func(username string) *http.Cookie {
		t.Helper()
		body := fmt.Sprintf(`{"username":%q,"password":"local-test-123"}`, username)
		return call("POST", "/api/auth/login", body, nil, 200).Result().Cookies()[0]
	}
	assertMode := func(cookie *http.Cookie, mode platform.KeyStorageMode) {
		t.Helper()
		res := call("GET", settings, "", cookie, 200)
		var got struct {
			platform.DeepSeekKeyStatus
			Configured bool
		}
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil ||
			got.StorageMode != mode || got.Configured != (mode != "") {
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
	createBYOKTestAccount(t, db, "test-alice")
	alice := signIn("test-alice")
	otherAlice := signIn("test-alice")
	if _, err := db.Exec(`INSERT INTO t_user_deepseek_key (user_id, ciphertext)
		SELECT id, decode('DEADBEEF', 'hex') FROM t_user WHERE username='test-alice'`); err != nil {
		t.Fatal(err)
	}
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
	countRemembered(1)
	assertMode(alice, platform.KeySession)
	assertMode(otherAlice, "")
	call("POST", "/api/ai/chat/stream", chat, otherAlice, 428)
	assertChat(alice, "来自账号甲")
	summary := call("POST", "/api/knowledge-items", `{"title":"队列笔记","content":"# 排队\n队列中的任务依次执行。"}`, alice, 201)
	if !strings.Contains(summary.Body.String(), `"summary":"来自账号甲"`) {
		t.Fatal("the non-streaming summary did not use the active session Key")
	}
	call("PUT", settingKey, `{"key":"test-bob-key","storageMode":"remembered"}`, alice, 400)
	call("PUT", settingKey, `{"key":"test-bob-key","storageMode":"browser"}`, alice, 400)
	call("PUT", settingKey, `{"key":"invalid-key"}`, alice, 422)
	assertMode(alice, platform.KeySession)
	assertChat(alice, "来自账号甲")
	call("PUT", settingKey, `{"key":"test-bob-key","storageMode":"session"}`, otherAlice, 204)
	assertChat(otherAlice, "来自账号乙")
	call("DELETE", settingKey, "", alice, 204)
	assertMode(alice, "")
	assertChat(otherAlice, "来自账号乙")
	call("POST", "/api/auth/logout", "", otherAlice, 204)
	call("GET", settings, "", otherAlice, 401)
	otherAlice = signIn("test-alice")
	assertMode(otherAlice, "")
	call("PUT", settingKey, `{"key":"test-alice-key"}`, otherAlice, 204)
	assertChat(otherAlice, "来自账号甲")

	restarted := makeApp()
	router = newRouter(restarted, t.TempDir(), t.TempDir(), "")
	call("GET", settings, "", otherAlice, 401)
	assertMode(signIn("test-alice"), "")
	countRemembered(1)
	var ciphertext string
	if err := db.QueryRow(`SELECT encode(ciphertext,'hex') FROM t_user_deepseek_key`).Scan(&ciphertext); err != nil || ciphertext != "deadbeef" {
		t.Fatalf("legacy data was modified, error %v", err)
	}
}

func TestDeepSeekBrowserModelWithPostgres(t *testing.T) {
	db := accountTestDB(t)
	app := &platform.App{DB: db, DeepSeekKeys: platform.NewDeepSeekKeys(&deepSeekTestTransport{t: t}), HistoryChars: 8000}
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(newRouter(app, t.TempDir(), t.TempDir(), ""))
	t.Cleanup(server.Close)
	client := server.Client()
	call := func(method, path, body string, cookie *http.Cookie, relay string, want int, contentType ...string) ([]byte, []*http.Cookie) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if relay != "" {
			req.Header.Set("X-Study-Browser-Model", relay)
		}
		if len(contentType) != 0 {
			req.Header.Set("Content-Type", contentType[0])
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		payload, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s: status %d, want %d, response %s, error %v", method, path, res.StatusCode, want, payload, err)
		}
		return payload, res.Cookies()
	}
	credentials := `{"username":"browser-account","password":"local-test-123"}`
	createBYOKTestAccount(t, db, "browser-account")
	_, firstSession := call("POST", "/api/auth/login", credentials, nil, "", 200)
	_, secondSession := call("POST", "/api/auth/login", credentials, nil, "", 200)
	cookie := firstSession[0]
	body, _ := call("POST", "/api/conversations", `{"mode":"FREE_CHAT"}`, cookie, "", 201)
	var conversation struct{ ConversationID string }
	if err := json.Unmarshal(body, &conversation); err != nil || conversation.ConversationID == "" {
		t.Fatal("missing conversation ID")
	}
	connect := func(origin string) (*websocket.Conn, error) {
		t.Helper()
		config, err := websocket.NewConfig("wss"+strings.TrimPrefix(server.URL, "https")+"/api/ai/browser-model", origin)
		if err != nil {
			t.Fatal(err)
		}
		config.TlsConfig = client.Transport.(*http.Transport).TLSClientConfig
		config.Header.Set("Cookie", cookie.Name+"="+cookie.Value)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return config.DialContext(ctx)
	}
	if socket, err := connect("https://other.test"); err == nil {
		socket.Close()
		t.Fatal("cross-origin browser model connection accepted")
	}
	var documentID string
	if err := db.QueryRow(`INSERT INTO t_study_document (user_id,filename,format,page_count,file_bytes)
		SELECT id,'browser-model.pdf','PDF',1,'\x25' FROM t_user WHERE username='browser-account' RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	imageBody, imageType := imageAnnotationFixture(t, documentID)
	chat := fmt.Sprintf(`{"conversationId":%q,"message":"浏览器模型"}`, conversation.ConversationID)
	for _, exercise := range []struct {
		path, body, contentType string
		status                  int
		stream, image           bool
	}{
		{"/api/knowledge-items", `{"title":"浏览器笔记","content":"浏览器模型生成摘要。"}`, "application/json", 201, false, false},
		{"/api/ai/chat/stream", chat, "application/json", 200, true, false},
		{"/api/annotations/ask", imageBody, imageType, 200, false, true},
	} {
		socket, err := connect(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { socket.Close() })
		_ = socket.SetDeadline(time.Now().Add(5 * time.Second))
		var session struct{ ID string }
		if err := websocket.JSON.Receive(socket, &session); err != nil || session.ID == "" {
			t.Fatalf("missing relay ID: %v", err)
		}
		call("POST", "/api/ai/chat/stream", chat, secondSession[0], session.ID, 502)
		mockResult := make(chan error, 1)
		go func() {
			var command struct {
				Body json.RawMessage
			}
			if err := websocket.JSON.Receive(socket, &command); err != nil {
				mockResult <- err
				return
			}
			if !strings.Contains(string(command.Body), `"model":"deepseek-flash"`) ||
				!strings.Contains(string(command.Body), fmt.Sprintf(`"stream":%t`, exercise.stream)) ||
				strings.Contains(string(command.Body), "data:image/jpeg;base64,") != exercise.image {
				mockResult <- fmt.Errorf("unexpected upstream request: %s", command.Body)
				return
			}
			response := `{"choices":[{"message":{"role":"assistant","content":"浏览器直连"}}]}`
			if exercise.stream {
				response = "data: {\"choices\":[{\"delta\":{\"content\":\"浏览器直连\"}}]}\n\ndata: [DONE]\n\n"
			}
			if err := websocket.JSON.Send(socket, map[string]int{"status": 200}); err != nil {
				mockResult <- err
				return
			}
			if err := websocket.Message.Send(socket, []byte(response)); err != nil {
				mockResult <- err
				return
			}
			mockResult <- websocket.Message.Send(socket, []byte{})
		}()
		result, _ := call("POST", exercise.path, exercise.body, cookie, session.ID, exercise.status, exercise.contentType)
		if err := <-mockResult; err != nil || !strings.Contains(string(result), "浏览器直连") {
			t.Fatalf("browser model result: %s, error %v", result, err)
		}
		call("POST", "/api/ai/chat/stream", chat, cookie, session.ID, 502)
	}
	configuration, _ := call("GET", "/api/settings/ai", "", cookie, "", 200)
	if !strings.Contains(string(configuration), `"configured":false`) {
		t.Fatalf("browser requests must not save server Key: %s", configuration)
	}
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

func createBYOKTestAccount(t *testing.T, db *sql.DB, username string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("local-test-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO t_user (username, password_hash) VALUES ($1, $2)`, username, string(hash)); err != nil {
		t.Fatal(err)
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
