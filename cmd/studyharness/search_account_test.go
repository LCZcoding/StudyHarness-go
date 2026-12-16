package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestSearchAndAccountChanges(t *testing.T) {
	db := accountTestDB(t)
	app := &platform.App{DB: db, SMTPUser: "test", SMTPPassword: "unused"}
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	createBYOKTestAccount(t, db, "reader")
	createBYOKTestAccount(t, db, "other")
	_, err := db.Exec(`UPDATE t_user SET email='reader@example.com' WHERE username='reader';
 INSERT INTO t_study_document(user_id,filename,format,page_count,file_bytes)
 SELECT id,username||'.pdf','PDF',1,'' FROM t_user;
 INSERT INTO t_study_page_text SELECT id,1,'hello%' FROM t_study_document`)
	if err != nil {
		t.Fatal(err)
	}
	router := newRouter(app, t.TempDir(), t.TempDir(), "")
	var cookie *http.Cookie
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://study.test/api/"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w
	}
	login := call("POST", "auth/login", `{"username":"READER@example.com","password":"local-test-123"}`, 200)
	cookie = login.Result().Cookies()[0]
	result := call("GET", "search?q=Hello%25&kind=document", "", 200).Body.String()
	if !strings.Contains(result, "reader.pdf") || strings.Contains(result, "other.pdf") {
		t.Fatal(result)
	}
	call("PUT", "auth/account", `{"purpose":"username","username":"other","password":"local-test-123"}`, 409)
	call("PUT", "auth/account", `{"purpose":"username","username":"updated","password":"local-test-123"}`, 204)
	call("PUT", "auth/account", `{"purpose":"password","password":"local-test-123","newPassword":"updated-password"}`, 204)
	call("GET", "auth/session", "", 401)
}
