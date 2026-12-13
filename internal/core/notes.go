package core

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

type noteFields struct {
	Title          string    `json:"title"`
	FolderID       *int64    `json:"folderId"`
	ID             int64     `json:"messageId"`
	ConversationID string    `json:"conversationId"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func (h handlers) listNotes(w http.ResponseWriter, r *http.Request) {
	limit, ok := optionalInt(w, r, "limit", 50)
	if !ok {
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	offset, ok := optionalInt(w, r, "offset", 0)
	if !ok {
		return
	}
	rows, err := h.app.DB.QueryContext(r.Context(), `
		select m.id, m.conversation_id, m.note_title,m.note_folder_id,m.note_content, m.created_at, m.updated_at, count(a.id)
		from t_message m
		join t_conversation c on c.id=m.conversation_id
		left join t_annotation a on a.target_type='NOTE' and a.target_id=m.id::text
		where m.note_saved and c.user_id=$1
		group by m.id
		order by m.updated_at desc, m.id desc
		limit $2 offset $3`, user, max(1, min(limit, 50)), max(0, offset))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	type noteListItem struct {
		noteFields
		AnnotationCount int64 `json:"annotationCount"`
	}
	items := make([]noteListItem, 0)
	for rows.Next() {
		var row noteListItem
		if err := rows.Scan(&row.ID, &row.ConversationID, &row.Title, &row.FolderID, &row.Content, &row.CreatedAt, &row.UpdatedAt, &row.AnnotationCount); err != nil {
			platform.InternalError(w, err)
			return
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, items)
}

func noteID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("messageId"), 10, 64)
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "messageId 不合法")
		return 0, false
	}
	return id, true
}

func (h handlers) getNote(w http.ResponseWriter, r *http.Request) {
	id, ok := noteID(w, r)
	if !ok {
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var view struct {
		noteFields
		Type string `json:"type"`
	}
	err := h.app.DB.QueryRowContext(r.Context(), `
		select m.id,m.conversation_id,m.note_title,m.note_folder_id,m.note_content,m.created_at,m.updated_at,'NOTE'
		from t_message m join t_conversation c on c.id=m.conversation_id
		where m.id=$1 and m.note_saved and c.user_id=$2`, id, user).
		Scan(&view.ID, &view.ConversationID, &view.Title, &view.FolderID, &view.Content, &view.CreatedAt, &view.UpdatedAt, &view.Type)
	if noteError(w, err) {
		return
	}
	platform.JSON(w, http.StatusOK, view)
}

func (h handlers) updateNote(w http.ResponseWriter, r *http.Request) {
	id, ok := noteID(w, r)
	if !ok {
		return
	}
	var input struct{ Content *string }
	if !platform.Decode(w, r, &input) {
		return
	}
	if input.Content == nil {
		platform.Error(w, http.StatusBadRequest, "content 不能为空")
		return
	}
	if platform.TextLen(*input.Content) > 20000 {
		platform.Error(w, http.StatusBadRequest, "笔记正文最多 20000 字")
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var updated time.Time
	err := h.app.DB.QueryRowContext(r.Context(), `
		update t_message m set note_content=$3, updated_at=now()
		from t_conversation c
		where m.conversation_id=c.id and m.id=$1 and m.note_saved and c.user_id=$2
		returning m.updated_at`, id, user, *input.Content).Scan(&updated)
	if noteError(w, err) {
		return
	}
	platform.JSON(w, http.StatusOK, map[string]any{"messageId": id, "updatedAt": updated})
}

func noteError(w http.ResponseWriter, err error) bool {
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, http.StatusForbidden, "笔记不存在或无权访问")
	} else if err != nil {
		platform.InternalError(w, err)
	}
	return err != nil
}

type noteFolder struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (h handlers) noteFolders(w http.ResponseWriter, r *http.Request) {
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	rows, err := h.app.DB.QueryContext(r.Context(), "select id,name from t_note_folder where user_id=$1 order by name", user)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	items := []noteFolder{}
	for rows.Next() {
		var f noteFolder
		if err := rows.Scan(&f.ID, &f.Name); err != nil {
			platform.InternalError(w, err)
			return
		}
		items = append(items, f)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, items)
}

func (h handlers) changeFolder(w http.ResponseWriter, r *http.Request) {
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var f noteFolder
	if r.Method != http.MethodDelete {
		var input struct{ Name string }
		if !platform.Decode(w, r, &input) {
			return
		}
		f.Name = strings.TrimSpace(input.Name)
		if f.Name == "" || platform.TextLen(f.Name) > 80 {
			platform.Error(w, 400, "文件夹名称需为 1 到 80 字")
			return
		}
	}
	ctx := r.Context()
	var err error
	if r.Method == http.MethodPost {
		err = h.app.DB.QueryRowContext(ctx, "insert into t_note_folder(user_id,name) values($1,$2) returning id", user, f.Name).Scan(&f.ID)
	} else {
		f.ID, err = strconv.ParseInt(r.PathValue("folderId"), 10, 64)
		if err != nil {
			platform.Error(w, 400, "文件夹编号无效")
			return
		}
		if r.Method == http.MethodDelete {
			err = h.app.DB.QueryRowContext(ctx, "delete from t_note_folder where user_id=$1 and id=$2 returning name", user, f.ID).Scan(&f.Name)
		} else {
			err = h.app.DB.QueryRowContext(ctx, "update t_note_folder set name=$3 where user_id=$1 and id=$2 returning name", user, f.ID, f.Name).Scan(&f.Name)
		}
	}
	var dbErr interface{ SQLState() string }
	if errors.As(err, &dbErr) && dbErr.SQLState() == "23505" {
		platform.Error(w, 409, "已有同名文件夹")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, 404, "文件夹不存在")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, f)
}

// 同一消息只有一个笔记副本。移除后保留编辑和批注，重新收藏时恢复。
func (h handlers) fileNote(w http.ResponseWriter, r *http.Request) {
	id, ok := noteID(w, r)
	if !ok {
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var input struct {
		Title    string
		FolderID *int64
	}
	remove := r.Method == http.MethodDelete
	if !remove {
		if !platform.Decode(w, r, &input) {
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		if input.Title == "" || platform.TextLen(input.Title) > 120 {
			platform.Error(w, 400, "笔记名称需为 1 到 120 字")
			return
		}
	}
	err := h.app.DB.QueryRowContext(r.Context(), `
 update t_message m set note_saved=$3, note_folder_id=$4,
 note_title=case when $3 then $5 else m.note_title end,
 note_content=coalesce(m.note_content,m.content), updated_at=now()
 from t_conversation c
 where c.id=m.conversation_id and c.user_id=$2 and m.id=$1
 and m.role='ASSISTANT' and m.type in ('NOTE','ANSWER')
 and m.note_saved=$6
 and ($4::bigint is null or exists (select from t_note_folder where id=$4 and user_id=$2))
 returning m.id`, id, user, !remove, input.FolderID, input.Title, r.Method != http.MethodPost).Scan(&id)
	if noteError(w, err) {
		return
	}
	platform.JSON(w, 200, map[string]any{"messageId": id, "noteSaved": !remove})
}
