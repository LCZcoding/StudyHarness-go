package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestDeleteChapterDocumentPostgres(t *testing.T) {
	db := accountTestDB(t)
	app := &platform.App{DB: db}
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	router := newRouter(app, t.TempDir(), t.TempDir(), "")
	call := func(method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}
	login := func(name string) (string, *http.Cookie) {
		t.Helper()
		createBYOKTestAccount(t, db, name)
		body := fmt.Sprintf(`{"username":%q,"password":"local-test-123"}`, name)
		response := call("POST", "/auth/login", body, nil, 200)
		var account struct{ UserID string }
		if err := json.Unmarshal(response.Body.Bytes(), &account); err != nil || account.UserID == "" {
			t.Fatal("missing user ID")
		}
		return account.UserID, response.Result().Cookies()[0]
	}
	aliceID, alice := login("chapter-alice")
	_, bob := login("chapter-bob")
	create := func(name string, cookie *http.Cookie) (docID, chapterID string) {
		t.Helper()
		body := fmt.Sprintf(`{"title":%q,"content":"# 示例资料\n内联公式 $x^2$。","sourceFilename":"note.md"}`, name)
		response := call("POST", "/knowledge-items", body, cookie, 201)
		var document struct {
			DocumentID string
			Sections   []struct{ KnowledgeItemID string }
		}
		if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil || len(document.Sections) != 1 {
			t.Fatalf("invalid document: %s", response.Body)
		}
		return document.DocumentID, document.Sections[0].KnowledgeItemID
	}
	doc, section := create("练习课件", alice)
	_, otherSection := create("练习课件", bob)
	_, neighbor := create("保留的资料", alice)
	seedID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := db.QueryRow(query, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	has := func(want bool, query string, args ...any) {
		t.Helper()
		var got bool
		if err := db.QueryRow("SELECT EXISTS("+query+")", args...).Scan(&got); err != nil || got != want {
			t.Fatalf("query %s exists=%t, want %t: %v", query, got, want, err)
		}
	}
	second := seedID(`INSERT INTO t_knowledge_item(user_id,document_id,doc_title,title,content,section_no)
		VALUES($1,$2,'练习课件','第二章','第二章正文',2) RETURNING id`, aliceID, doc)
	parent := seedID(`INSERT INTO t_annotation(user_id,target_type,target_id,block_key,quote,question,answer)
		VALUES($1,'SECTION',$2,'p-0','原文','问题','回答') RETURNING id`, aliceID, second)
	child := seedID(`INSERT INTO t_annotation(user_id,target_type,target_id,parent_id,block_key,quote,question,answer)
		VALUES($1,'SECTION',$2,$3,'p-0','回答','追问','回答') RETURNING id`, aliceID, second, parent)
	conversation := seedID(`INSERT INTO t_conversation(user_id,mode) VALUES($1,'REVIEW') RETURNING id`, aliceID)
	seedQuestion := func(chapter string) (string, string) {
		message := seedID(`INSERT INTO t_message(conversation_id,role,type,content)
			VALUES($1,'ASSISTANT','QUESTION','示例题') RETURNING id`, conversation)
		question := seedID(`INSERT INTO t_question(message_id,knowledge_item_id,kind,target)
			VALUES($1,$2,'FACT','示例') RETURNING id`, message, chapter)
		exec(`INSERT INTO t_test_record(user_id,question_id,answer,feedback,verdict)
			VALUES($1,$2,'答','反馈','PASS')`, aliceID, question)
		exec(`INSERT INTO t_review_schedule(user_id,question_id,stage,due_at,status)
			VALUES($1,$2,1,now(),'PENDING')`, aliceID, question)
		exec(`INSERT INTO t_help_turn(question_id,role,content) VALUES($1,'USER','如何作答')`, question)
		return question, message
	}
	question, message := seedQuestion(section)
	keepQuestion, keepMessage := seedQuestion(neighbor)
	path := "/knowledge-items/documents/" + doc
	call("DELETE", path, "", nil, 401)
	call("DELETE", path, "", bob, 404)
	call("DELETE", "/knowledge-items/documents/bad-id", "", alice, 400)

	// 最后一条删除失败时，章节、批注及学习记录必须随事务一起回滚。
	exec(`CREATE TABLE test_document_guard (id UUID REFERENCES t_knowledge_document(id))`)
	exec(`INSERT INTO test_document_guard(id) VALUES($1)`, doc)
	call("DELETE", path, "", alice, 500)
	has(true, `SELECT 1 FROM t_annotation WHERE id=$1`, child)
	has(true, `SELECT 1 FROM t_test_record WHERE question_id=$1`, question)
	has(true, `SELECT 1 FROM t_knowledge_item WHERE id=$1`, second)
	exec(`DELETE FROM test_document_guard WHERE id=$1`, doc)

	call("DELETE", path, "", alice, 204)
	call("DELETE", path, "", alice, 404)
	call("GET", "/knowledge-items/"+section, "", alice, 403)
	call("GET", "/knowledge-items/"+second, "", alice, 403)
	call("GET", "/knowledge-items/"+otherSection, "", bob, 200)
	call("GET", "/knowledge-items/"+neighbor, "", alice, 200)
	has(false, `SELECT 1 FROM t_annotation WHERE id=$1 OR id=$2`, parent, child)
	for _, table := range []string{"t_help_turn", "t_review_schedule", "t_test_record"} {
		has(false, `SELECT 1 FROM `+table+` WHERE question_id=$1`, question)
		has(true, `SELECT 1 FROM `+table+` WHERE question_id=$1`, keepQuestion)
	}
	has(false, `SELECT 1 FROM t_question WHERE id=$1`, question)
	has(false, `SELECT 1 FROM t_message WHERE id=$1`, message)
	has(true, `SELECT 1 FROM t_message WHERE id=$1`, keepMessage)
	has(true, `SELECT 1 FROM t_conversation WHERE id=$1`, conversation)
	create("练习课件", alice)

	legacy := func(chapter int) string {
		return seedID(`INSERT INTO t_knowledge_item(user_id,doc_title,title,content,section_no)
			VALUES($1,'旧资料','章节','正文',$2) RETURNING id`, aliceID, chapter)
	}
	oldFirst, oldSecond := legacy(1), legacy(2)
	call("DELETE", "/knowledge-items/documents/"+oldFirst, "", bob, 404)
	call("DELETE", "/knowledge-items/documents/"+oldFirst, "", alice, 204)
	call("GET", "/knowledge-items/"+oldSecond, "", alice, 403)
}
