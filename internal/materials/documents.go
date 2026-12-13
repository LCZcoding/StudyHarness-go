package materials

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

type originalDocument struct {
	ID        string    `json:"id"`
	Filename  string    `json:"filename"`
	Format    string    `json:"format"`
	PageCount int       `json:"pageCount"`
	CreatedAt time.Time `json:"createdAt"`
	FolderID  string    `json:"folderId"`
	Size      int64     `json:"size"`
}

const originalColumns = `id, filename, format, page_count, created_at, coalesce(folder_id::text, ''), octet_length(file_bytes)`

func scanOriginal(row interface{ Scan(...any) error }, doc *originalDocument) error {
	return row.Scan(&doc.ID, &doc.Filename, &doc.Format, &doc.PageCount, &doc.CreatedAt, &doc.FolderID, &doc.Size)
}

func (c controller) listOriginals(w http.ResponseWriter, r *http.Request) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	rows, err := c.app.DB.QueryContext(r.Context(), `SELECT `+originalColumns+` FROM t_study_document
		WHERE user_id=$1 ORDER BY created_at DESC,id`, user)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	result := make([]originalDocument, 0)
	for rows.Next() {
		var doc originalDocument
		if err := scanOriginal(rows, &doc); err != nil {
			platform.InternalError(w, err)
			return
		}
		result = append(result, doc)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, result)
}

func (c controller) ownedOriginal(w http.ResponseWriter, r *http.Request) (originalDocument, string, bool) {
	var doc originalDocument
	user, ok := c.app.User(w, r)
	if !ok {
		return doc, "", false
	}
	id := r.PathValue("id")
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "资料标识不合法")
		return doc, "", false
	}
	err := scanOriginal(c.app.DB.QueryRowContext(r.Context(), `SELECT `+originalColumns+`
		FROM t_study_document WHERE user_id=$1 AND id=$2`, user, id), &doc)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		platform.Error(w, http.StatusNotFound, "资料不存在或无权访问")
	case err != nil:
		platform.InternalError(w, err)
	default:
		return doc, user, true
	}
	return doc, "", false
}

func (c controller) renameOriginal(w http.ResponseWriter, r *http.Request) {
	doc, user, ok := c.ownedOriginal(w, r)
	if !ok {
		return
	}
	var input struct {
		Filename string `json:"filename"`
	}
	if !platform.Decode(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Filename)
	ext := filepath.Ext(doc.Filename)
	if !strings.HasSuffix(name, ext) || strings.Trim(strings.TrimSuffix(name, ext), " .") == "" ||
		strings.ContainsAny(name, `/\:*?"<>|`) || strings.IndexFunc(name, unicode.IsControl) >= 0 || textLength(name) > 255 {
		platform.Error(w, http.StatusBadRequest, "文件名无效，请保留原扩展名，避免特殊字符，且不超过 255 字")
		return
	}
	err := scanOriginal(c.app.DB.QueryRowContext(r.Context(), `UPDATE t_study_document SET filename=$3
        WHERE user_id=$1 AND id=$2 RETURNING `+originalColumns, user, doc.ID, name), &doc)
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, http.StatusNotFound, "资料不存在或无权访问")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, doc)
}

func (c controller) uploadOriginal(w http.ResponseWriter, r *http.Request) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, originalLimit+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		platform.Error(w, http.StatusBadRequest, "请选择 50 MiB 以内的 PDF、PPT 或 PPTX")
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "请选择要上传的文件")
		return
	}
	defer file.Close()
	doc := originalDocument{
		Filename: filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/")),
		FolderID: r.FormValue("folderId"),
	}
	doc.Format = strings.ToUpper(strings.TrimPrefix(filepath.Ext(doc.Filename), "."))
	if textLength(doc.Filename) > 255 || header.Size <= 0 || header.Size > originalLimit ||
		(doc.Format != "PDF" && doc.Format != "PPT" && doc.Format != "PPTX") {
		platform.Error(w, http.StatusBadRequest, "请选择 50 MiB 以内的 PDF、PPT 或 PPTX")
		return
	}
	if !c.requireFolder(w, ctx, user, doc.FolderID) {
		return
	}
	if err := c.documents.acquire(ctx); err != nil {
		return
	}
	defer c.documents.release()
	raw, err := io.ReadAll(io.LimitReader(file, originalLimit+1))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if len(raw) == 0 || len(raw) > originalLimit {
		platform.Error(w, http.StatusBadRequest, "文件须为非空且不超过 50 MiB")
		return
	}
	preview := raw
	if doc.Format != "PDF" {
		preview, err = c.documents.convert(ctx, doc.Format, raw)
		if err != nil {
			switch {
			case errors.Is(err, errSlideTimeout):
				platform.Error(w, http.StatusGatewayTimeout, err.Error())
			case errors.Is(err, errOfficeMissing):
				platform.Error(w, http.StatusServiceUnavailable, err.Error())
			case errors.Is(err, errSlide), errors.Is(err, errPreviewSize):
				platform.Error(w, http.StatusBadRequest, err.Error())
			default:
				platform.InternalError(w, err)
			}
			return
		}
	}
	_, doc.PageCount, err = openPDF(bytes.NewReader(preview), int64(len(preview)))
	if err != nil {
		platform.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	err = scanOriginal(c.app.DB.QueryRowContext(ctx, `INSERT INTO t_study_document
		(user_id,filename,format,page_count,file_bytes,folder_id) VALUES ($1,$2,$3,$4,$5,nullif($6,'')::uuid)
		RETURNING `+originalColumns, user, doc.Filename, doc.Format, doc.PageCount, raw, doc.FolderID), &doc)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if doc.Format != "PDF" {
		c.documents.store(doc.ID, preview)
	}
	w.Header().Set("Location", "/api/study-documents/"+doc.ID)
	platform.JSON(w, http.StatusCreated, doc)
}

func (c controller) originalDetail(w http.ResponseWriter, r *http.Request) {
	if doc, _, ok := c.ownedOriginal(w, r); ok {
		w.Header().Set("Cache-Control", "private, no-store")
		platform.JSON(w, http.StatusOK, doc)
	}
}

type documentBytes struct {
	ctx  context.Context
	db   *sql.DB
	user string
	id   string

	start int64
	block []byte
}

func (d *documentBytes) ReadAt(out []byte, offset int64) (int, error) {
	const blockSize = 1 << 20
	copied := 0
	for len(out) > 0 {
		if offset < d.start || offset >= d.start+int64(len(d.block)) {
			d.start = offset
			// 按所需范围取原件，客户端翻页或续传时无需载入整个大文件。
			err := d.db.QueryRowContext(d.ctx, `SELECT substring(file_bytes FROM $3::int FOR $4::int)
				FROM t_study_document WHERE user_id=$1 AND id=$2`, d.user, d.id, offset+1, blockSize).Scan(&d.block)
			if err != nil {
				return copied, err
			}
			if len(d.block) == 0 {
				return copied, io.EOF
			}
		}
		count := copy(out, d.block[offset-d.start:])
		out = out[count:]
		offset += int64(count)
		copied += count
	}
	return copied, nil
}

func (c controller) streamOriginal(w http.ResponseWriter, r *http.Request, doc originalDocument, user string, attachment bool) {
	reader := &documentBytes{ctx: r.Context(), db: c.app.DB, user: user, id: doc.ID}
	mimeType := "application/pdf"
	if doc.Format == "PPT" {
		mimeType = "application/vnd.ms-powerpoint"
	} else if doc.Format == "PPTX" {
		mimeType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	}
	if attachment {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": doc.Filename}))
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, doc.Filename, doc.CreatedAt, io.NewSectionReader(reader, 0, doc.Size))
}

func (c controller) downloadOriginal(w http.ResponseWriter, r *http.Request) {
	if doc, user, ok := c.ownedOriginal(w, r); ok {
		c.streamOriginal(w, r, doc, user, true)
	}
}

func (c controller) previewOriginal(w http.ResponseWriter, r *http.Request) {
	doc, user, ok := c.ownedOriginal(w, r)
	if !ok {
		return
	}
	if doc.Format == "PDF" {
		c.streamOriginal(w, r, doc, user, false)
		return
	}
	file, err := os.Open(c.documents.path(doc.ID))
	if err == nil {
		defer file.Close()
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, "preview.pdf", doc.CreatedAt, file)
		return
	}
	// Java 版已有的课件只有原件，第一次打开时按需生成预览。
	preview, err := c.convertSavedOriginal(r.Context(), doc, user)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		platform.Error(w, http.StatusNotFound, "资料不存在或无权访问")
	case errors.Is(err, errSlideTimeout):
		platform.Error(w, http.StatusGatewayTimeout, err.Error())
	case errors.Is(err, errOfficeMissing):
		platform.Error(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, errSlide), errors.Is(err, errPreviewSize):
		platform.Error(w, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		platform.InternalError(w, err)
	default:
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, "preview.pdf", doc.CreatedAt, bytes.NewReader(preview))
	}
}

func (c controller) convertSavedOriginal(ctx context.Context, doc originalDocument, user string) ([]byte, error) {
	if err := c.documents.acquire(ctx); err != nil {
		return nil, err
	}
	defer c.documents.release()
	var raw []byte
	err := c.app.DB.QueryRowContext(ctx, `SELECT file_bytes FROM t_study_document WHERE user_id=$1 AND id=$2`, user, doc.ID).Scan(&raw)
	if err != nil {
		return nil, err
	}
	if saved, err := os.ReadFile(c.documents.path(doc.ID)); err == nil {
		return saved, nil
	}
	preview, err := c.documents.convert(ctx, doc.Format, raw)
	if err != nil {
		return nil, err
	}
	c.documents.store(doc.ID, preview)
	return preview, nil
}

func (c controller) originalPageText(w http.ResponseWriter, r *http.Request) {
	doc, user, ok := c.ownedOriginal(w, r)
	if !ok {
		return
	}
	page, err := strconv.Atoi(r.PathValue("page"))
	if err != nil || page < 1 || page > doc.PageCount {
		platform.Error(w, http.StatusBadRequest, "页码不合法")
		return
	}
	var data []byte
	if doc.Format == "PDF" {
		err = c.app.DB.QueryRowContext(r.Context(), `SELECT file_bytes FROM t_study_document WHERE user_id=$1 AND id=$2`, user, doc.ID).Scan(&data)
	} else {
		data, err = c.convertSavedOriginal(r.Context(), doc, user)
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	text, err := pdfPageText(data, page)
	if err != nil {
		platform.Error(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	platform.JSON(w, http.StatusOK, map[string]string{"text": text})
}

func (c controller) moveOriginal(w http.ResponseWriter, r *http.Request) {
	c.moveDocument(w, r, `UPDATE t_study_document SET folder_id=nullif($3, '')::uuid WHERE user_id=$1 AND id=$2 RETURNING id`)
}

func (c controller) deleteOriginal(w http.ResponseWriter, r *http.Request) {
	doc, user, ok := c.ownedOriginal(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := c.documents.acquire(ctx); err != nil {
		return
	}
	defer c.documents.release()
	tx, err := c.app.DB.BeginTx(ctx, nil)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer tx.Rollback()
	// 与写入原页批注共用事务锁，避免删除后仍写入此前生成的批注。
	err = platform.LockAnnotationTarget(ctx, tx, user, "DOCUMENT", doc.ID)
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM t_annotation WHERE user_id=$1 AND target_type='DOCUMENT' AND target_id=$2`, user, doc.ID)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM t_study_document WHERE user_id=$1 AND id=$2`, user, doc.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if doc.Format != "PDF" {
		if err := os.Remove(c.documents.path(doc.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("remove slide preview", "document_id", doc.ID, "error", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
