package core

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

type noteFields struct {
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
	rows, err := h.app.DB.QueryContext(r.Context(), `
		select m.id, m.conversation_id, m.content, m.created_at, m.updated_at, count(a.id)
		from t_message m
		join t_conversation c on c.id=m.conversation_id
		left join t_annotation a on a.target_type='NOTE' and a.target_id=m.id::text
		where m.type='NOTE' and c.user_id=$1
		group by m.id
		order by m.updated_at desc, m.id desc
		limit $2`, user, max(1, min(limit, 50)))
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
		if err := rows.Scan(&row.ID, &row.ConversationID, &row.Content, &row.CreatedAt, &row.UpdatedAt, &row.AnnotationCount); err != nil {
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
		select m.id,m.conversation_id,m.content,m.created_at,m.updated_at,m.type
		from t_message m join t_conversation c on c.id=m.conversation_id
		where m.id=$1 and m.type='NOTE' and c.user_id=$2`, id, user).
		Scan(&view.ID, &view.ConversationID, &view.Content, &view.CreatedAt, &view.UpdatedAt, &view.Type)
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
		update t_message m set content=$3, updated_at=now()
		from t_conversation c
		where m.conversation_id=c.id and m.id=$1 and m.type='NOTE' and c.user_id=$2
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
