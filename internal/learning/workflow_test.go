package learning

import (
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

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

func TestQuizReadRoutes(t *testing.T) {
	mux := gin.New()
	Register(mux.Group("/api"), &platform.App{})
	for path, want := range map[string]int{
		"/api/quiz/1/help": 401,
		"/api/quiz/conversations/242df698-1f86-4685-8c9a-257344097bc6": 401,
		"/api/quiz/conversations/help":                                 400,
		"/api/quiz/1/unknown":                                          404,
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("GET %s = %d, want %d", path, w.Code, want)
		}
	}
}

func TestPostgresLearningWorkflow(t *testing.T) {
	db := learningTestDB(t)
	owner := seedUser(t, db, "owner")
	other := seedUser(t, db, "other")
	item := seedMaterial(t, db, owner, "第一份资料")
	seedMaterial(t, db, owner, "第二份资料")

	app := &platform.App{DB: db, AI: &platform.Client{
		BaseURL: "http://model.test/v1", Model: "stub",
		HTTP: &http.Client{Transport: modelTransport{}},
	}}
	mux := gin.New()
	Register(mux.Group("/api"), app)
	ownerCookie, otherCookie := signIn(app, owner), signIn(app, other)
	generate := func() quizResponse[question] {
		return decodeResponse[quizResponse[question]](t, callLearning(t, mux, ownerCookie, "POST", "/api/quiz/generate",
			map[string]string{"knowledgeItemId": item}, 200))
	}

	quiz := generate()
	if len(quiz.Questions) != 3 || generate().ConversationID != quiz.ConversationID {
		t.Fatalf("unexpected or non-idempotent quiz: %+v", quiz)
	}
	q1, q2, q3 := quiz.Questions[0], quiz.Questions[1], quiz.Questions[2]
	callLearning(t, mux, otherCookie, "GET", questionPath(q1.ID, "help"), nil, 403)
	callLearning(t, mux, ownerCookie, "POST", questionPath(q1.ID, "help"), map[string]string{"question": "卡在哪里？"}, 200)
	turns := decodeResponse[[]helpTurn](t, callLearning(t, mux, ownerCookie, "GET", questionPath(q1.ID, "help"), nil, 200))
	if len(turns) != 2 || turns[0] != (helpTurn{Role: "USER", Content: "卡在哪里？"}) || turns[1].Role != "ASSISTANT" {
		t.Fatalf("unexpected help history: %+v", turns)
	}

	attempt := func(id int64, answer string) attemptResult {
		return decodeResponse[attemptResult](t, callLearning(t, mux, ownerCookie, "POST", questionPath(id, "attempt"),
			map[string]string{"answer": answer}, 200))
	}
	partial := attempt(q1.ID, "遗漏了过程")
	if partial.Verdict != "PARTIAL" || partial.Stage != 1 || partial.NextDueAt == nil || !partial.RetryAllowed || partial.AttemptNo != 1 {
		t.Fatalf("unexpected partial assessment: %+v", partial)
	}
	todos := decodeResponse[struct{ Items []todoItem }](t, callLearning(t, mux, ownerCookie, "GET", "/api/todos", nil, 200))
	if len(todos.Items) != 2 || todos.Items[0].Type != "RETRY" || todos.Items[1].Type != "UNTESTED" {
		t.Fatalf("unexpected todo order: %+v", todos)
	}
	callLearning(t, mux, ownerCookie, "POST", questionPath(q2.ID, "skip"), nil, 200)
	callLearning(t, mux, ownerCookie, "POST", questionPath(q2.ID, "skip"), nil, 400)
	if got := attempt(q3.ID, "完整作答"); got.Verdict != "PASS" || got.Stage != 1 || got.RetryAllowed {
		t.Fatalf("unexpected first pass: %+v", got)
	}
	states := decodeResponse[quizResponse[questionState]](t, callLearning(t, mux, ownerCookie, "GET", "/api/quiz/conversations/"+quiz.ConversationID, nil, 200))
	if len(states.Questions) != 3 || states.Questions[1].ID != q2.ID ||
		states.Questions[1].Verdict == nil || *states.Questions[1].Verdict != "SKIPPED" {
		t.Fatalf("unexpected quiz history: %+v", states)
	}
	retry := generate()
	if retry.ConversationID == quiz.ConversationID || len(retry.Questions) != 3 ||
		retry.Questions[0].ID == q1.ID || retry.Questions[0].Target != q1.Target {
		t.Fatalf("unexpected retry quiz: %+v", retry)
	}
	if got := attempt(retry.Questions[0].ID, "第一次完整作答"); got.AttemptNo != 1 {
		t.Fatalf("unexpected retry attempt: %+v", got)
	}
	if got := attempt(retry.Questions[0].ID, "第二次完整作答"); got.AttemptNo != 2 {
		t.Fatalf("unexpected final retry attempt: %+v", got)
	}
	callLearning(t, mux, ownerCookie, "POST", questionPath(retry.Questions[0].ID, "attempt"), map[string]string{"answer": "第三次"}, 400)

	lastID := q3.ID
	for _, stage := range []int{3, 7, 7} {
		if _, err := db.Exec(`update t_review_schedule set due_at=now()-interval '1 hour' where question_id=$1`, lastID); err != nil {
			t.Fatal(err)
		}
		review := decodeResponse[quizResponse[question]](t, callLearning(t, mux, ownerCookie, "POST", "/api/review/start", nil, 200))
		if len(review.Questions) != 2 || review.Questions[0].ID == lastID || review.Questions[0].Target != q3.Target {
			t.Fatalf("unexpected due/interleaved review: %+v", review)
		}
		lastID = review.Questions[0].ID
		graded := attempt(lastID, "完整作答")
		if graded.Stage != stage {
			t.Fatalf("review stage is %d, want %d", graded.Stage, stage)
		}
		remainder := decodeResponse[quizResponse[question]](t, callLearning(t, mux, ownerCookie, "POST", "/api/review/start", nil, 200))
		if remainder.ConversationID != review.ConversationID || len(remainder.Questions) != 1 ||
			remainder.Questions[0].ID != review.Questions[1].ID {
			t.Fatalf("unexpected review remainder: %+v", remainder)
		}
		callLearning(t, mux, ownerCookie, "POST", questionPath(remainder.Questions[0].ID, "skip"), nil, 200)
	}
	var status string
	if err := db.QueryRow("select status from t_review_schedule where question_id=$1", lastID).Scan(&status); err != nil || status != "DONE" {
		t.Fatalf("completed schedule has status %q: %v", status, err)
	}
	callLearning(t, mux, ownerCookie, "POST", "/api/review/start", nil, 400)

	guide := decodeResponse[practiceGuide](t, callLearning(t, mux, ownerCookie, "POST", "/api/practice/guide",
		map[string]string{"knowledgeItemId": item, "goal": "先做练习"}, 200))
	var historyCount int
	if err := db.QueryRow(`select count(*) from t_message m join t_conversation c on c.id=m.conversation_id
		where c.id=$1 and c.mode='PRACTICE'`, guide.ConversationID).Scan(&historyCount); err != nil || historyCount != 2 || guide.Content == "" {
		t.Fatalf("practice did not save both chat messages: %d, %v", historyCount, err)
	}
	progress := decodeResponse[progressView](t, callLearning(t, mux, ownerCookie, "GET", "/api/progress", nil, 200))
	if progress.TotalItems != 2 || progress.StreakDays != 1 || len(progress.Weeks) != 8 || progress.Weeks[7].Attempts != 7 {
		t.Fatalf("unexpected progress: %+v", progress)
	}
}

func learningTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("STUDYHARNESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set STUDYHARNESS_TEST_DATABASE_URL to run PostgreSQL workflow verification")
	}
	connection, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("study_learning_%d", time.Now().UnixNano())
	quoted := pq.QuoteIdentifier(schema)
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec("create schema " + quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("drop schema " + quoted + " cascade"); err != nil {
			t.Errorf("cleaning temporary schema: %v", err)
		}
	})
	params := connection.Query()
	params.Set("search_path", schema)
	connection.RawQuery = params.Encode()
	db, err := sql.Open("postgres", connection.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	schemaSQL, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(schemaSQL)); err != nil {
		t.Fatal(err)
	}
	return db
}

func seedUser(t *testing.T, db *sql.DB, username string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`insert into t_user (username, password_hash) values ($1, 'fixture') returning id`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func seedMaterial(t *testing.T, db *sql.DB, userID, title string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`insert into t_knowledge_item (user_id, title, content)
		values ($1, $2, '一份课程讲义') returning id`, userID, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func signIn(app *platform.App, userID string) *http.Cookie {
	w := httptest.NewRecorder()
	app.SignIn(w, httptest.NewRequest("POST", "/api/auth/login", nil), userID)
	return w.Result().Cookies()[0]
}

func questionPath(id int64, action string) string {
	return fmt.Sprintf("/api/quiz/%d/%s", id, action)
}

func callLearning(t *testing.T, handler http.Handler, cookie *http.Cookie, method, path string, body any, status int) []byte {
	t.Helper()
	var requestBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		requestBody = strings.NewReader(string(data))
	}
	r := httptest.NewRequest(method, path, requestBody)
	r.AddCookie(cookie)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	return w.Body.Bytes()
}

func decodeResponse[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return result
}

type modelTransport struct{}

func (modelTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var request struct{ Messages []platform.Message }
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		return nil, err
	}
	if len(request.Messages) != 2 {
		return nil, fmt.Errorf("unexpected model messages: %d", len(request.Messages))
	}
	prompt := request.Messages[1].Content
	var content string
	switch request.Messages[0].Content {
	case quizPrompt:
		count := 3
		if strings.Contains(prompt, "请出 1 个任务") {
			count = 1
		} else if strings.Contains(prompt, "请出 2 个任务") {
			count = 2
		}
		tasks := []taskDraft{{"EXPLAIN", "概念 A", "给初学者讲解 A"}, {"FACT", "概念 B", "说明 B"}, {"FACT", "概念 C", "说明 C"}}
		draft, err := json.Marshal(map[string]any{"tasks": tasks[:count]})
		if err != nil {
			return nil, err
		}
		content = string(draft)
	case gradingPrompt:
		content = `{"verdict":"PASS","feedback":"讲清楚了","gaps":[]}`
		if strings.Contains(prompt, "遗漏了过程") {
			content = `{"verdict":"PARTIAL","feedback":"还差一步","gaps":["补齐因果"]}`
		}
	case helpPrompt:
		content = "想一想哪一步改变了状态。回到题目，用你自己的话接着讲。"
	case practicePrompt:
		content = "## 任务\n口头解释概念 A。"
	default:
		return nil, fmt.Errorf("unexpected learning system prompt")
	}
	payload, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": content}}},
	})
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
}
