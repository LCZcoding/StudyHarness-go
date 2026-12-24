package materials

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

const (
	maxPasteChars = 200000
	maxFileBytes  = 5 << 20
	maxFormBytes  = 6 << 20
	summaryPrompt = "用不超过 200 字概括这份学习材料的主题与覆盖范围，只输出摘要本身，不要加标题。"
)

var errDuplicateTitle = errors.New("已存在同名文档，请改名后重新上传")

type controller struct {
	app       *platform.App
	documents *documentPreviews
}

type sectionView struct {
	KnowledgeItemID string  `json:"knowledgeItemId"`
	SectionNo       int     `json:"sectionNo"`
	Title           string  `json:"title"`
	Chars           int     `json:"chars"`
	Summary         *string `json:"summary"`
}

type sectionItem struct {
	sectionView
	Status string `json:"status"`
}

type createResponse struct {
	DocumentID string        `json:"documentId"`
	DocTitle   string        `json:"docTitle"`
	Sections   []sectionView `json:"sections"`
}

type documentView struct {
	DocumentID   string        `json:"documentId,omitempty"`
	FolderID     string        `json:"folderId"`
	CreatedAt    time.Time     `json:"createdAt"`
	DocTitle     string        `json:"docTitle"`
	SectionCount int           `json:"sectionCount"`
	PassedCount  int           `json:"passedCount"`
	Sections     []sectionItem `json:"sections"`
}

type sectionDetail struct {
	KnowledgeItemID string `json:"knowledgeItemId"`
	DocumentID      string `json:"documentId,omitempty"`
	DocTitle        string `json:"docTitle"`
	SectionNo       int    `json:"sectionNo"`
	Title           string `json:"title"`
	Chars           int    `json:"chars"`
	Content         string `json:"content"`
}

// Register 注册资料接口。文本粘贴与文件上传共用切章、保存和检索索引逻辑。
func Register(api *gin.RouterGroup, app *platform.App, dataDir string) {
	c := controller{app: app, documents: newDocumentPreviews(dataDir, app.OfficeCommand)}
	c.registerStudy(api)
	platform.GET(api, "/search", c.search)
	api.POST("/search/index", platform.HTTP(c.indexNext))
	items := api.Group("/knowledge-items")
	items.POST("", platform.HTTP(c.create))
	items.POST("/upload", platform.HTTP(c.upload))
	platform.GET(items, "", c.list)
	platform.GET(items, "/:knowledgeItemId", c.detail)
	items.PATCH("/documents/:id/folder", platform.HTTP(c.moveKnowledgeDocument))
	items.DELETE("/documents/:id", platform.HTTP(c.deleteKnowledgeDocument))
	folders := api.Group("/material-folders")
	platform.GET(folders, "", c.listFolders)
	folders.POST("", platform.HTTP(c.createFolder))
	folders.PATCH("/:id", platform.HTTP(c.renameFolder))
	documents := api.Group("/study-documents")
	platform.GET(documents, "", c.listOriginals)
	documents.POST("", platform.HTTP(c.uploadOriginal))
	platform.GET(documents, "/:id", c.originalDetail)
	platform.GET(documents, "/:id/file", c.downloadOriginal)
	platform.GET(documents, "/:id/preview-pdf", c.previewOriginal)
	platform.GET(documents, "/:id/pages/:page/text", c.originalPageText)
	documents.PATCH("/:id", platform.HTTP(c.renameOriginal))
	documents.PATCH("/:id/folder", platform.HTTP(c.moveOriginal))
	documents.DELETE("/:id", platform.HTTP(c.deleteOriginal))
}

func (c controller) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title          string  `json:"title"`
		Content        string  `json:"content"`
		FolderID       string  `json:"folderId"`
		SourceFilename *string `json:"sourceFilename"`
	}
	if !platform.Decode(w, r, &body) {
		return
	}
	switch {
	case strings.TrimSpace(body.Title) == "":
		platform.Error(w, http.StatusBadRequest, "title 不能为空")
		return
	case textLength(body.Title) > maxTitleChars:
		platform.Error(w, http.StatusBadRequest, "文档名过长")
		return
	case strings.TrimSpace(body.Content) == "":
		platform.Error(w, http.StatusBadRequest, "content 不能为空")
		return
	case textLength(body.Content) > maxPasteChars:
		platform.Error(w, http.StatusBadRequest, "正文最多 20 万字")
		return
	case body.SourceFilename != nil && textLength(*body.SourceFilename) > 500:
		platform.Error(w, http.StatusBadRequest, "文件名过长")
		return
	}
	if userID, ok := c.app.User(w, r); ok {
		c.saveDocument(w, r.Context(), userID, body.Title, body.Content, body.SourceFilename, body.FolderID)
	}
}

func (c controller) upload(w http.ResponseWriter, r *http.Request) {
	const tooLarge = "文件太大，请控制在 5MB 以内"
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseMultipartForm(maxFormBytes); err != nil {
		var overflow *http.MaxBytesError
		if errors.As(err, &overflow) || errors.Is(err, multipart.ErrMessageTooLarge) {
			platform.Error(w, http.StatusBadRequest, tooLarge)
		} else {
			platform.Error(w, http.StatusBadRequest, "上传请求格式不正确，请用 multipart/form-data 提交文件")
		}
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "请选择要上传的文件")
		return
	}
	defer file.Close()
	if header.Size > maxFileBytes {
		platform.Error(w, http.StatusBadRequest, tooLarge)
		return
	}
	userID, ok := c.app.User(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if len(data) > maxFileBytes {
		platform.Error(w, http.StatusBadRequest, tooLarge)
		return
	}
	text, err := extractDocument(r.Context(), header.Filename, data)
	if err != nil {
		platform.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	title := r.FormValue("title")
	if strings.TrimSpace(title) == "" {
		title = defaultTitle(header.Filename)
	}
	if textLength(title) > maxTitleChars {
		platform.Error(w, http.StatusBadRequest, "文档名过长")
		return
	}
	c.saveDocument(w, r.Context(), userID, title, text, &header.Filename, r.FormValue("folderId"))
}

func defaultTitle(filename string) string {
	if slash := strings.LastIndexAny(filename, "/\\"); slash >= 0 {
		filename = filename[slash+1:]
	}
	if dot := strings.LastIndexByte(filename, '.'); dot > 0 {
		filename = filename[:dot]
	}
	if strings.TrimSpace(filename) == "" {
		return "未命名资料"
	}
	return truncate(filename, maxTitleChars)
}

const duplicateTitleQuery = `select exists (
	select 1 from t_knowledge_document where user_id = $1 and title = $2
	union all
	select 1 from t_knowledge_item where user_id = $1 and coalesce(doc_title, title) = $2
)`

func (c controller) saveDocument(w http.ResponseWriter, ctx context.Context, userID, title, text string, source *string, folderID string) {
	if !c.requireFolder(w, ctx, userID, folderID) {
		return
	}
	var exists bool
	if err := c.app.DB.QueryRowContext(ctx, duplicateTitleQuery, userID, title).Scan(&exists); err != nil {
		platform.InternalError(w, err)
		return
	}
	if exists {
		platform.Error(w, http.StatusBadRequest, errDuplicateTitle.Error())
		return
	}
	sections, err := splitDocument(title, text)
	if err != nil {
		platform.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	views := make([]sectionView, len(sections))
	for i, section := range sections {
		summary := c.summarize(ctx, userID, section.content)
		views[i] = sectionView{SectionNo: i + 1, Title: section.title, Chars: textLength(section.content), Summary: summary}
		if ctx.Err() != nil {
			return
		}
	}
	documentID, err := c.insertDocument(ctx, userID, title, source, sections, views, folderID)
	if err != nil {
		if errors.Is(err, errDuplicateTitle) {
			platform.Error(w, http.StatusBadRequest, err.Error())
		} else {
			platform.InternalError(w, err)
		}
		return
	}
	if c.app.VectorEnabled {
		for i, section := range sections {
			id := views[i].KnowledgeItemID
			if err := indexSection(ctx, c.app, id, userID, section.title, section.content); err != nil {
				slog.Warn("index material section", "section_id", id, "error", err)
			}
		}
	}
	w.Header().Set("Location", "/knowledge-items/"+views[0].KnowledgeItemID)
	platform.JSON(w, http.StatusCreated, createResponse{DocumentID: documentID, DocTitle: title, Sections: views})
}

func (c controller) summarize(ctx context.Context, userID, text string) *string {
	modelText, err := c.app.Complete(ctx, userID, "SUMMARY", summaryPrompt, text)
	if err != nil {
		slog.Warn("summarize material section", "error", err)
		return nil
	}
	summary := truncate(strings.TrimSpace(modelText), 300)
	if summary == "" {
		return nil
	}
	return &summary
}

func (c controller) insertDocument(ctx context.Context, userID, title string, source *string, sections []section, views []sectionView, folderID string) (string, error) {
	tx, err := c.app.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// 同一个用户并发导入同名资料时，事务锁让查重与写入按顺序执行。
	// 章节在同一个事务内全部提交，避免保存失败后留下半份资料。
	if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "material:"+userID+":"+title); err != nil {
		return "", err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, duplicateTitleQuery, userID, title).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return "", errDuplicateTitle
	}
	var documentID string
	err = tx.QueryRowContext(ctx, `
		insert into t_knowledge_document (user_id, title, folder_id) values ($1, $2, nullif($3, '')::uuid)
		on conflict (user_id, title) do nothing returning id::text`, userID, title, folderID).Scan(&documentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errDuplicateTitle
	}
	if err != nil {
		return "", err
	}
	for i, section := range sections {
		view := &views[i]
		if err := tx.QueryRowContext(ctx, `
			insert into t_knowledge_item (user_id, doc_title, section_no, title, source_url, content, summary, document_id)
			values ($1,$2,$3,$4,$5,$6,$7,$8) returning id::text`,
			userID, title, view.SectionNo, section.title, source, section.content, view.Summary, documentID,
		).Scan(&view.KnowledgeItemID); err != nil {
			return "", err
		}
	}
	return documentID, tx.Commit()
}

func (c controller) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := c.app.User(w, r)
	if !ok {
		return
	}
	rows, err := c.app.DB.QueryContext(r.Context(), `
		with quiz as (
			select q.id as question_id, q.knowledge_item_id
			  from t_question q
			  join t_message m on m.id = q.message_id
			  join t_conversation c on c.id = m.conversation_id
			 where c.mode = 'SELF_TEST' and c.user_id = $1
		), latest as (
			select distinct on (tr.question_id) tr.question_id, tr.verdict
			  from t_test_record tr join quiz q on q.question_id = tr.question_id
			 order by tr.question_id, tr.id desc
		)
		select ki.id::text, coalesce(ki.document_id::text, ''), coalesce(d.folder_id::text, ''), coalesce(ki.doc_title, ki.title) as doc_title,
		       coalesce(ki.section_no, 1) as section_no, ki.title, ki.summary,
		       length(ki.content), count(qz.question_id), count(l.question_id),
		       coalesce(bool_and(l.verdict = 'PASS'), false),
		       max(ki.created_at) over (partition by ki.document_id, coalesce(ki.doc_title, ki.title)) as document_created_at
		  from t_knowledge_item ki
		  left join t_knowledge_document d on d.id = ki.document_id and d.user_id = ki.user_id
		  left join quiz qz on qz.knowledge_item_id = ki.id
		  left join latest l on l.question_id = qz.question_id
		 where ki.user_id = $1
		 group by ki.id, d.id
		 order by document_created_at desc, doc_title, ki.document_id, section_no`, userID)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	documents := make([]documentView, 0)
	for rows.Next() {
		var item sectionItem
		var title, documentID, folderID string
		var createdAt time.Time
		var quizCount, answered int64
		var passed bool
		if err := rows.Scan(&item.KnowledgeItemID, &documentID, &folderID, &title, &item.SectionNo, &item.Title, &item.Summary, &item.Chars, &quizCount, &answered, &passed, &createdAt); err != nil {
			platform.InternalError(w, err)
			return
		}
		if len(documents) == 0 || documents[len(documents)-1].DocumentID != documentID || documents[len(documents)-1].DocTitle != title {
			documents = append(documents, documentView{DocumentID: documentID, DocTitle: title, FolderID: folderID, CreatedAt: createdAt})
		}
		document := &documents[len(documents)-1]
		switch {
		case quizCount == 0:
			item.Status = "NOT_STARTED"
		case quizCount == answered && passed:
			item.Status = "PASSED"
			document.PassedCount++
		default:
			item.Status = "IN_PROGRESS"
		}
		document.Sections = append(document.Sections, item)
		document.SectionCount++
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, documents)
}

func (c controller) detail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("knowledgeItemId")
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "knowledgeItemId 不合法")
		return
	}
	userID, ok := c.app.User(w, r)
	if !ok {
		return
	}
	var item sectionDetail
	err := c.app.DB.QueryRowContext(r.Context(), `
		select id::text, coalesce(document_id::text, ''), coalesce(doc_title, title), coalesce(section_no, 1), title, content
		from t_knowledge_item where id = $1 and user_id = $2`, id, userID,
	).Scan(&item.KnowledgeItemID, &item.DocumentID, &item.DocTitle, &item.SectionNo, &item.Title, &item.Content)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		platform.Error(w, http.StatusForbidden, "资料不存在或无权访问")
	case err != nil:
		platform.InternalError(w, err)
	default:
		item.Chars = textLength(item.Content)
		platform.JSON(w, http.StatusOK, item)
	}
}
