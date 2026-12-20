package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/core"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

func TestSelectionContext(t *testing.T) {
	c := selectionContext{Start: 50, Text: "PCA📚PCA降维"}
	if !c.matches("p-1-t-55", "PCA") || c.matches("p-1-t-54", "PCA") || c.matches("p-1-t-49", "PCA") {
		t.Fatal("expected exact UTF-16 selection offset")
	}
	c.Text = "PCA" + strings.Repeat("字", 301)
	if c.matches("p-1-t-50", "PCA") {
		t.Fatal("accepted oversized context")
	}
}

func TestChatValidationPrecedesAuthentication(t *testing.T) {
	mux := gin.New()
	Register(mux.Group("/api"), &platform.App{})
	for _, tc := range []struct {
		body, message string
		status        int
	}{
		{`{"message":"问题"}`, "conversationId 不能为空", 400},
		{`{"conversationId":"","message":"问题"}`, "请求体不合法", 400},
		{`{"conversationId":"1e2a520e-d0b1-4dba-9a92-c799f9eb1ced","message":"   "}`, "message 不能为空", 400},
		{`{"conversationId":"1e2a520e-d0b1-4dba-9a92-c799f9eb1ced","message":"` + strings.Repeat("😀", 2001) + `"}`, "message 过长", 400},
		{`{"conversationId":"1e2a520e-d0b1-4dba-9a92-c799f9eb1ced","message":"问题"}`, "未登录", 401},
	} {
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, httptest.NewRequest("POST", "/api/ai/chat/stream", strings.NewReader(tc.body)))
		var response map[string]string
		if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || result.Code != tc.status || response["message"] != tc.message {
			t.Errorf("want status %d and message %q, got status %d with %s", tc.status, tc.message, result.Code, result.Body)
		}
	}
}

func TestChatAndAnnotationContractsWithPostgres(t *testing.T) {
	db := openContractDB(t)
	if err := dbschema.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	model := mockStudyModel(t)
	defer model.Close()
	app := &platform.App{DB: db, HistoryChars: 8000,
		AI: &platform.Client{BaseURL: model.URL, Model: "test-model", HTTP: model.Client()}}
	mux := gin.New()
	Register(mux.Group("/api"), app)
	core.Register(mux.Group("/api"), app)
	owner := createTestUser(t, db, "owner")
	other := createTestUser(t, db, "other")
	var conversationID string
	if err := db.QueryRow(`INSERT INTO t_conversation (user_id, mode) VALUES ($1,'FREE_CHAT') RETURNING id`, owner).Scan(&conversationID); err != nil {
		t.Fatal(err)
	}
	ownerCookie := contractCookie(t, app, owner)
	otherCookie := contractCookie(t, app, other)
	chatBody := map[string]any{"conversationId": conversationID, "message": "第一次提问"}
	doContractRequest(t, mux, otherCookie, "POST", "/api/ai/chat/stream", chatBody, 403)
	result := doContractRequest(t, mux, ownerCookie, "POST", "/api/ai/chat/stream", chatBody, 200)
	frames := expectFrames(t, result, "delta", "tool", "tool", "delta", "delta", "done")
	var done struct{ MessageID int64 }
	if err := json.Unmarshal(frames[len(frames)-1], &done); err != nil || done.MessageID == 0 {
		t.Fatal("done 缺少消息编号")
	}
	answerURL := fmt.Sprint("/api/notes/", done.MessageID)
	doContractRequest(t, mux, ownerCookie, "POST", answerURL, map[string]any{"title": "普通回复"}, 200)
	doContractRequest(t, mux, ownerCookie, "PUT", answerURL, map[string]any{"content": "单独编辑"}, 200)
	doContractRequest(t, mux, ownerCookie, "PATCH", answerURL, map[string]any{"title": "另一个标题"}, 200)
	result = doContractRequest(t, mux, ownerCookie, "GET", answerURL, nil, 200)
	if !strings.Contains(result.Body.String(), "单独编辑") || !strings.Contains(result.Body.String(), "另一个标题") {
		t.Fatal(result.Body)
	}
	doContractRequest(t, mux, ownerCookie, "DELETE", answerURL, nil, 200)
	frames = frames[1:] // 首轮工具调用前的正文也必须保存到历史。
	var start, end toolEvent
	if err := json.Unmarshal(frames[0], &start); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(frames[1], &end); err != nil {
		t.Fatal(err)
	}
	if !platform.ValidUUID(start.ID) || start.ID != end.ID || start.Phase != "start" || end.Phase != "end" ||
		start.Name != "getCurrentTime" || end.Name != start.Name || start.Args == nil || *start.Args != "{}" ||
		start.OK != nil || start.MS != nil || start.Result != nil || end.Args != nil || end.OK == nil || !*end.OK || end.MS == nil || end.Result == nil {
		t.Fatalf("unexpected tool frames %s and %s", frames[0], frames[1])
	}
	checkMessages(t, db, conversationID, [][3]string{{"USER", "QUESTION", "第一次提问"}, {"ASSISTANT", "ANSWER", "前言答\n案"}})

	chatBody["message"] = "写成笔记"
	chatBody["asNote"], chatBody["useRag"], chatBody["useTools"] = true, true, true
	result = doContractRequest(t, mux, ownerCookie, "POST", "/api/ai/chat/stream", chatBody, 200)
	frames = expectFrames(t, result, "delta", "note", "done")
	var note map[string]int64
	if err := json.Unmarshal(frames[1], &note); err != nil || note["noteId"] <= 0 {
		t.Fatalf("invalid note frame %s, error %v", frames[1], err)
	}
	targetID := fmt.Sprint(note["noteId"])
	checkMessages(t, db, conversationID, [][3]string{{"USER", "QUESTION", "第一次提问"}, {"ASSISTANT", "ANSWER", "前言答\n案"},
		{"USER", "QUESTION", "写成笔记"}, {"ASSISTANT", "NOTE", "## 笔记\n一个知识点"}})

	chatBody = map[string]any{"conversationId": conversationID, "message": "模拟模型失败"}
	result = doContractRequest(t, mux, ownerCookie, "POST", "/api/ai/chat/stream", chatBody, 200)
	expectFrames(t, result, "error")
	var calls, successes, streamMetrics int
	if err := db.QueryRow(`SELECT count(*), count(*) FILTER (WHERE success),
		count(*) FILTER (WHERE first_token_ms IS NOT NULL AND prompt_tokens IS NULL AND completion_tokens IS NULL)
		FROM t_ai_call WHERE user_id=$1`, owner).Scan(&calls, &successes, &streamMetrics); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || successes != 2 || streamMetrics != 2 {
		t.Fatalf("unexpected stream metrics calls=%d successes=%d first_tokens=%d", calls, successes, streamMetrics)
	}
	checkMessages(t, db, conversationID, [][3]string{{"USER", "QUESTION", "第一次提问"}, {"ASSISTANT", "ANSWER", "前言答\n案"},
		{"USER", "QUESTION", "写成笔记"}, {"ASSISTANT", "NOTE", "## 笔记\n一个知识点"}})

	noteURL := "/api/notes/" + targetID
	doContractRequest(t, mux, ownerCookie, "GET", noteURL, nil, 403)
	folderURL := "/api/notes/folders"
	result = doContractRequest(t, mux, ownerCookie, "POST", folderURL, map[string]any{"name": "课程"}, 200)
	var folder struct{ ID int64 }
	if err := json.Unmarshal(result.Body.Bytes(), &folder); err != nil || folder.ID == 0 {
		t.Fatal(result.Body)
	}
	metadata := map[string]any{"title": "我的笔记", "folderId": folder.ID}
	doContractRequest(t, mux, otherCookie, "POST", noteURL, metadata, 403)
	doContractRequest(t, mux, ownerCookie, "POST", noteURL, metadata, 200)
	doContractRequest(t, mux, ownerCookie, "POST", noteURL, metadata, 403)
	doContractRequest(t, mux, ownerCookie, "DELETE", fmt.Sprint(folderURL, "/", folder.ID), nil, 200)
	result = doContractRequest(t, mux, ownerCookie, "GET", "/api/notes", nil, 200)
	if !strings.Contains(result.Body.String(), `"folderId":null`) {
		t.Fatal(result.Body)
	}
	doContractRequest(t, mux, ownerCookie, "DELETE", noteURL, nil, 200)
	doContractRequest(t, mux, ownerCookie, "GET", noteURL, nil, 403)
	delete(metadata, "folderId")
	doContractRequest(t, mux, ownerCookie, "POST", noteURL, metadata, 200)
	listURL := "/api/annotations?targetType=NOTE&targetId=" + targetID
	annotationBody := map[string]any{"targetType": "NOTE", "targetId": targetID, "blockKey": "p-1", "quote": "知识点", "question": "是什么？"}
	doContractRequest(t, mux, otherCookie, "GET", listURL, nil, 403)
	result = doContractRequest(t, mux, ownerCookie, "POST", "/api/annotations/ask", annotationBody, 200)
	var root annotation
	if err := json.Unmarshal(result.Body.Bytes(), &root); err != nil || root.ID <= 0 || root.ParentID != nil || root.BlockKey != "p-1" || root.Answer != "上下文里的解释。" {
		t.Fatalf("unexpected annotation %s, error %v", result.Body, err)
	}
	annotationBody["parentId"], annotationBody["blockKey"], annotationBody["quote"] = root.ID, "p-wrong", "解释"
	result = doContractRequest(t, mux, ownerCookie, "POST", "/api/annotations/ask", annotationBody, 200)
	var child annotation
	if err := json.Unmarshal(result.Body.Bytes(), &child); err != nil || child.ParentID == nil || *child.ParentID != root.ID || child.BlockKey != root.BlockKey {
		t.Fatalf("unexpected child annotation %s, error %v", result.Body, err)
	}
	rootURL := fmt.Sprintf("/api/annotations/%d", root.ID)
	doContractRequest(t, mux, ownerCookie, "PATCH", rootURL, map[string]string{"answer": "改过", "quote": "不能改"}, 400)
	result = doContractRequest(t, mux, ownerCookie, "PATCH", rootURL, map[string]string{"answer": "改过"}, 200)
	var edited annotation
	if err := json.Unmarshal(result.Body.Bytes(), &edited); err != nil || !edited.Edited || edited.Answer != "改过" || edited.Quote != root.Quote {
		t.Fatalf("unexpected edited annotation %s, error %v", result.Body, err)
	}
	v1 := map[string]int{"version": 1}
	doContractRequest(t, mux, otherCookie, "GET", rootURL+"/versions", nil, 403)
	doContractRequest(t, mux, ownerCookie, "POST", rootURL+"/regenerate", v1, 200)
	doContractRequest(t, mux, ownerCookie, "POST", rootURL+"/reviews", v1, 200)
	result = doContractRequest(t, mux, ownerCookie, "GET", rootURL+"/versions", nil, 200)
	var history struct {
		Selected int
		Versions []struct {
			Answer  string
			Reviews []struct {
				ID      int64
				Verdict string
			}
		}
	}
	if err := json.Unmarshal(result.Body.Bytes(), &history); err != nil || history.Selected != 2 || len(history.Versions) != 3 || history.Versions[2].Answer != "新答案" || len(history.Versions[0].Reviews) != 1 || history.Versions[0].Reviews[0].Verdict != "发现错误" {
		t.Fatal(result.Body.String(), err)
	}
	fix := map[string]int64{"version": 2, "reviewId": history.Versions[0].Reviews[0].ID}
	doContractRequest(t, mux, ownerCookie, "POST", rootURL+"/correct", fix, 400)
	fix["version"] = 1
	doContractRequest(t, mux, ownerCookie, "POST", rootURL+"/correct", fix, 200)
	result = doContractRequest(t, mux, ownerCookie, "PUT", rootURL+"/selected-version", v1, 200)
	if err := json.Unmarshal(result.Body.Bytes(), &edited); err != nil || edited.Answer != root.Answer || edited.Edited || edited.Count != 4 || child.ParentVersion == nil || *child.ParentVersion != 1 {
		t.Fatal(result.Body.String(), err)
	}
	doContractRequest(t, mux, otherCookie, "DELETE", rootURL, nil, 403)
	result = doContractRequest(t, mux, ownerCookie, "DELETE", rootURL, nil, 200)
	var removed map[string]int64
	if err := json.Unmarshal(result.Body.Bytes(), &removed); err != nil || removed["id"] != root.ID || removed["deletedCount"] != 2 {
		t.Fatalf("unexpected annotation deletion %s, error %v", result.Body, err)
	}
	result = doContractRequest(t, mux, ownerCookie, "GET", listURL, nil, 200)
	if strings.TrimSpace(result.Body.String()) != "[]" {
		t.Fatalf("expected no annotations after cascading deletion, got %s", result.Body)
	}

	delete(annotationBody, "parentId")
	annotationBody["blockKey"], annotationBody["quote"] = "p-1", "知识点"
	annotationBody["question"] = "演示输出上限"
	doContractRequest(t, mux, ownerCookie, "POST", "/api/annotations/ask", annotationBody, 422)
	annotationBody["question"] = "演示长公式"
	doContractRequest(t, mux, ownerCookie, "POST", "/api/annotations/ask", annotationBody, 200)
	var saved []annotation
	result = doContractRequest(t, mux, ownerCookie, "GET", listURL, nil, 200)
	if err := json.Unmarshal(result.Body.Bytes(), &saved); err != nil || len(saved) != 1 || saved[0].Answer != longFormulaAnswer() {
		t.Fatalf("expected a single complete formula, got %s", result.Body)
	}
	doContractRequest(t, mux, ownerCookie, "PATCH", fmt.Sprint("/api/annotations/", saved[0].ID), map[string]string{"answer": longFormulaAnswer()}, 200)
}

func longFormulaAnswer() string {
	return strings.Repeat("甲", 1984) + "\n$$\n(wx_i+b-y_i)^2\n$$"
}

func openContractDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set STUDYHARNESS_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	schema := "chat_test_" + strings.ReplaceAll(traceID(), "-", "")
	if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	if _, err := db.Exec(`SET search_path TO ` + schema); err != nil {
		t.Fatal(err)
	}
	ddl, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	return db
}

func createTestUser(t *testing.T, db *sql.DB, username string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`INSERT INTO t_user (username, password_hash) VALUES ($1,'unused') RETURNING id`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func contractCookie(t *testing.T, app *platform.App, userID string) *http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	app.SignIn(w, httptest.NewRequest("POST", "/api/auth/login", nil), userID)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one cookie, got %v", cookies)
	}
	return cookies[0]
}

func doContractRequest(t *testing.T, mux http.Handler, cookie *http.Cookie, method, path string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(data)))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: wanted %d, got %d with %s", method, path, status, w.Code, w.Body)
	}
	return w
}

func expectFrames(t *testing.T, result *httptest.ResponseRecorder, names ...string) [][]byte {
	t.Helper()
	frames := strings.Split(strings.TrimSuffix(result.Body.String(), "\n\n"), "\n\n")
	if result.Header().Get("Content-Type") != "text/event-stream" || len(frames) != len(names) {
		t.Fatalf("expected SSE frames %v, got %s", names, result.Body)
	}
	payloads := make([][]byte, 0, len(names))
	for i, name := range names {
		lines := strings.Split(frames[i], "\n")
		if len(lines) != 2 || lines[0] != "event:"+name || !strings.HasPrefix(lines[1], "data:") || !json.Valid([]byte(lines[1][5:])) {
			t.Fatalf("expected single-line JSON %s frame, got %q", name, frames[i])
		}
		payloads = append(payloads, []byte(lines[1][5:]))
	}
	return payloads
}

func checkMessages(t *testing.T, db *sql.DB, conversationID string, expected [][3]string) {
	t.Helper()
	rows, err := db.Query(`SELECT role, type, content FROM t_message WHERE conversation_id=$1 ORDER BY id`, conversationID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var actual [][3]string
	for rows.Next() {
		var item [3]string
		if err := rows.Scan(&item[0], &item[1], &item[2]); err != nil {
			t.Fatal(err)
		}
		actual = append(actual, item)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("expected messages %q, got %q", expected, actual)
	}
}

func mockStudyModel(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []platform.Message `json:"messages"`
			Tools    []json.RawMessage  `json:"tools"`
			Stream   bool               `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) < 2 {
			t.Errorf("bad model request: %v", err)
			w.WriteHeader(400)
			return
		}
		first, last := request.Messages[0], request.Messages[len(request.Messages)-1]
		switch first.Content {
		case GuidePrompt:
			switch {
			case last.Content == "模拟模型失败":
				w.WriteHeader(502)
			case last.Role == "tool":
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"答\\n\"}}]}\n\n")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"案\"},\"finish_reason\":\"stop\"}]}\n\n")
				fmt.Fprint(w, "data: [DONE]\n\n")
			default:
				if !request.Stream || len(request.Tools) != 1 || !strings.Contains(string(request.Tools[0]), "getCurrentTime") {
					t.Errorf("expected streaming guide request with only the clock, got %+v", request)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"前言","tool_calls":[{"index":0,"id":"call_clock","type":"function","function":{"name":"getCurrentTime","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
			}
		case notePrompt:
			if !request.Stream || len(request.Tools) != 0 || len(request.Messages) != 4 || request.Messages[2].Content != "前言答\n案" || last.Content != "写成笔记" {
				t.Errorf("note request did not retain chat history or ignore tool and RAG flags: %+v", request)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"## 笔记\\n一个知识点\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		case reviewPrompt:
			fmt.Fprint(w, `{"choices":[{"message":{"content":"发现错误\n请核对数值。"}}]}`)
		case annotationPrompt + "独立解答最后一个问题。", childAnnotationPrompt + "请独立核实审查意见，给出可直接替换的完整修正版。":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"新答案"}}]}`)
		case annotationPrompt, annotationPrompt + widgetPrompt, childAnnotationPrompt:
			if request.Stream || !strings.Contains(request.Messages[1].Content, "知识点") ||
				(first.Content == childAnnotationPrompt && (len(request.Messages) != 4 || request.Messages[2].Role != "assistant" || request.Messages[2].Content != "上下文里的解释。")) {
				t.Errorf("bad annotation model fields: %+v", request)
			}
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(last.Content, "演示输出上限") {
				fmt.Fprint(w, "{\"choices\":[{\"message\":{\"content\":\"$$x^\"},\"finish_reason\":\"length\"}]}")
				return
			}
			if strings.HasSuffix(last.Content, "演示长公式") {
				fmt.Fprintf(w, "{\"choices\":[{\"message\":{\"content\":%q}}]}", longFormulaAnswer())
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"  上下文里的解释。  "}}],"usage":{"prompt_tokens":15,"completion_tokens":9}}`)
		default:
			t.Errorf("unknown prompt %q", first.Content)
			w.WriteHeader(400)
		}
	}))
}

func TestStreamTextAcrossToolTurns(t *testing.T) {
	model := mockStudyModel(t)
	defer model.Close()
	client := platform.Client{BaseURL: model.URL, Model: "test-model", HTTP: model.Client()}
	app := platform.App{}
	req := platform.Request{
		Messages: []platform.Message{{Role: "system", Content: GuidePrompt}, {Role: "user", Content: "现在几点？"}},
		Tools:    app.ChatTools(false),
	}
	var emitted strings.Builder
	response, err := client.Stream(t.Context(), req, func(text string) error {
		emitted.WriteString(text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Text != "前言答\n案" || response.Text != emitted.String() {
		t.Fatalf("combined reply %q differs from expected stream, emitted %q", response.Text, emitted.String())
	}
}

func TestNoteLibraryUpgradeWithPostgres(t *testing.T) {
	db := openContractDB(t)
	var err error
	// 仅在测试专用空 schema 中模拟旧版消息表。
	if _, err = db.Exec(`alter table t_message drop column note_saved, drop column note_title,
 drop column note_content, drop column note_folder_id`); err != nil {
		t.Fatal(err)
	}
	owner := createTestUser(t, db, "upgrade")
	if _, err = db.Exec(`with c as (insert into t_conversation(user_id,mode) values($1,'FREE_CHAT') returning id)
 insert into t_message(conversation_id,role,type,content) select id,'ASSISTANT','NOTE','历史正文' from c`, owner); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []bool{true, false} {
		if err = dbschema.Migrate(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		var saved bool
		var body string
		if err = db.QueryRow("select note_saved,note_content from t_message").Scan(&saved, &body); err != nil || saved != expected || body != "历史正文" {
			t.Fatalf("saved=%v body=%q err=%v", saved, body, err)
		}
		if _, err = db.Exec("update t_message set note_saved=false"); err != nil {
			t.Fatal(err)
		}
	}
}
