package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/go-pdf/fpdf"
)

func TestStudyDocumentsPostgres(t *testing.T) {
	db := accountTestDB(t)
	var images atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Messages []struct{ Content json.RawMessage }
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Messages) < 2 {
			t.Errorf("unexpected messages: %v", err)
			http.Error(w, "invalid message", http.StatusBadRequest)
			return
		}
		if bytes.Contains(input.Messages[1].Content, []byte("data:image/jpeg;base64,")) {
			images.Add(1)
		} else if !bytes.Contains(input.Messages[1].Content, []byte("Algorithm practice")) {
			t.Error("missing selection context in model request")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"示例：$x^2$"}}],"usage":{"prompt_tokens":12,"completion_tokens":4}}`)
	}))
	defer upstream.Close()
	app := &platform.App{DB: db, AI: &platform.Client{BaseURL: upstream.URL, Model: "deepseek-flash"}}
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	router := newRouter(app, t.TempDir(), t.TempDir(), "")
	call := func(method, path string, body io.Reader, kind string, cookie *http.Cookie, wanted int, headers ...string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api"+path, body)
		if cookie != nil {
			request.AddCookie(cookie)
		}
		if kind != "" {
			request.Header.Set("Content-Type", kind)
		}
		if len(headers) == 2 {
			request.Header.Set(headers[0], headers[1])
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != wanted {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, response.Code, wanted, response.Body.String())
		}
		return response
	}
	signIn := func(name string) *http.Cookie {
		t.Helper()
		createBYOKTestAccount(t, db, name)
		body := fmt.Sprintf(`{"username":%q,"password":"local-test-123"}`, name)
		return call("POST", "/auth/login", strings.NewReader(body), "application/json", nil, 200).Result().Cookies()[0]
	}
	alice := signIn("reader-alice")
	bob := signIn("reader-bob")
	folderResponse := call("POST", "/material-folders", strings.NewReader(`{"name":"算法"}`), "application/json", alice, 201)
	var folder struct{ ID string }
	if err := json.Unmarshal(folderResponse.Body.Bytes(), &folder); err != nil || folder.ID == "" {
		t.Fatalf("folder: %s", folderResponse.Body)
	}
	call("PATCH", "/material-folders/"+folder.ID, strings.NewReader(`{"name":"算法二"}`), "application/json", bob, 404)
	call("PATCH", "/material-folders/"+folder.ID, strings.NewReader(`{"name":"算法二"}`), "application/json", alice, 200)

	var original bytes.Buffer
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 16)
	pdf.Cell(0, 8, "Algorithm practice")
	if err := pdf.Output(&original); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("folderId", folder.ID); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("file", "algorithm.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(original.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	call("POST", "/study-documents", bytes.NewReader(body.Bytes()), form.FormDataContentType(), bob, 404)
	response := call("POST", "/study-documents", bytes.NewReader(body.Bytes()), form.FormDataContentType(), alice, 201)
	var doc struct {
		ID, FolderID string
		PageCount    int
	}
	if err := json.Unmarshal(response.Body.Bytes(), &doc); err != nil || doc.ID == "" || doc.FolderID != folder.ID || doc.PageCount != 1 {
		t.Fatalf("upload: %s", response.Body)
	}
	documentPath := "/study-documents/" + doc.ID
	rename := `{"filename":"算法笔记.pdf"}`
	call("PATCH", documentPath, strings.NewReader(rename), "application/json", bob, 404)
	for _, name := range []string{".pdf", "a.pptx", "../abc.pdf", strings.Repeat("a", 252) + ".pdf"} {
		call("PATCH", documentPath, strings.NewReader(fmt.Sprintf(`{"filename":%q}`, name)), "application/json", alice, 400)
	}
	call("PATCH", documentPath, strings.NewReader(rename), "application/json", alice, 200)
	detail := call("GET", documentPath, nil, "", alice, 200)
	if !strings.Contains(detail.Body.String(), "算法笔记.pdf") || !strings.Contains(detail.Body.String(), folder.ID) {
		t.Fatal(detail.Body)
	}
	preview := call("GET", documentPath+"/preview-pdf", nil, "", alice, 206, "Range", "bytes=0-7")
	if preview.Body.String() != string(original.Bytes()[:8]) || preview.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("PDF range: %v %q", preview.Header(), preview.Body)
	}
	call("GET", documentPath+"/preview-pdf", nil, "", bob, 404)
	text := call("GET", documentPath+"/pages/1/text", nil, "", alice, 200)
	if !strings.Contains(text.Body.String(), "Algorithm practice") {
		t.Fatalf("page text: %s", text.Body)
	}
	call("PATCH", documentPath+"/folder", strings.NewReader(`{"folderId":null}`), "application/json", alice, 204)

	annotation := fmt.Sprintf(`{"targetType":"DOCUMENT","targetId":%q,"blockKey":"p-1-t-0","quote":"Algorithm","question":"这里是什么意思？"}`, doc.ID)
	annotation = strings.Replace(annotation, `"question":`, `"pageContext":{"start":0,"text":"Algorithm practice"},"question":`, 1)
	call("POST", "/annotations/ask", strings.NewReader(annotation), "application/json", bob, 403)
	mismatch := strings.Replace(annotation, "p-1-t-0", "p-1-t-1", 1)
	call("POST", "/annotations/ask", strings.NewReader(mismatch), "application/json", alice, 400)
	call("POST", "/annotations/ask", strings.NewReader(annotation), "application/json", alice, 200)
	imageBody, imageContentType := imageAnnotationFixture(t, doc.ID)
	call("POST", "/annotations/ask", strings.NewReader(imageBody), imageContentType, alice, 200)
	if images.Load() != 1 {
		t.Fatalf("upstream received %d images, want one", images.Load())
	}
	var visionCalls int
	if err := db.QueryRow(`SELECT count(*) FROM t_ai_call WHERE scene='ANNOTATION_VISION' AND success`).Scan(&visionCalls); err != nil || visionCalls != 1 {
		t.Fatalf("vision usage = %d, error = %v", visionCalls, err)
	}
	call("DELETE", documentPath, nil, "", bob, 404)
	call("DELETE", documentPath, nil, "", alice, 204)
	call("GET", documentPath, nil, "", alice, 404)
	var remaining int
	if err := db.QueryRow(`SELECT count(*) FROM t_annotation WHERE target_type='DOCUMENT' AND target_id=$1`, doc.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("remaining annotations = %d, error = %v", remaining, err)
	}
}

func imageAnnotationFixture(t *testing.T, documentID string) (string, string) {
	t.Helper()
	var screenshot bytes.Buffer
	form := multipart.NewWriter(&screenshot)
	request, err := form.CreateFormFile("request", "question.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(request, `{"targetType":"DOCUMENT","targetId":%q,"blockKey":"p-1-v-10-20-100-100",
		"quote":"框选图像","question":"这里是什么意思？"}`, documentID); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("image", "selection.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(part, image.NewRGBA(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return screenshot.String(), form.FormDataContentType()
}

func TestSiteActivityPostgres(t *testing.T) {
	db := accountTestDB(t)
	app := &platform.App{DB: db, AnalyticsAdmin: "analytics-owner"}
	if err := initialize(context.Background(), app, true); err != nil {
		t.Fatal(err)
	}
	router := newRouter(app, t.TempDir(), t.TempDir(), "")
	serve := func(method, path, value string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api"+path, strings.NewReader(value))
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s = %d: %s", method, path, response.Code, response.Body)
		}
		return response
	}
	createBYOKTestAccount(t, db, "analytics-owner")
	createBYOKTestAccount(t, db, "analytics-guest")
	owner := serve("POST", "/auth/login", `{"username":"analytics-owner","password":"local-test-123"}`, nil, 200).Result().Cookies()[0]
	guest := serve("POST", "/auth/login", `{"username":"analytics-guest","password":"local-test-123"}`, nil, 200).Result().Cookies()[0]
	visitor := serve("POST", "/site/visit", "", nil, 204).Result().Cookies()[0]
	serve("POST", "/site/visit", "", visitor, 204)
	serve("POST", "/site/visit", "", nil, 204)
	if _, err := db.Exec(`INSERT INTO t_site_visit (visit_day,visitor_id,views)
		VALUES ((CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai')::date-1,$1,5)`, visitor.Value); err != nil {
		t.Fatal(err)
	}
	serve("GET", "/site/activity", "", guest, 404)
	serve("GET", "/site/activity", "", nil, 404)
	summary := serve("GET", "/site/activity?days=7", "", owner, 200)
	var activity struct {
		UV, PV int
		Daily  []struct{ UV, PV int }
	}
	if err := json.Unmarshal(summary.Body.Bytes(), &activity); err != nil ||
		activity.UV != 2 || activity.PV != 8 || len(activity.Daily) != 7 || activity.Daily[6].PV != 3 {
		t.Fatalf("activity: %s", summary.Body)
	}
}
