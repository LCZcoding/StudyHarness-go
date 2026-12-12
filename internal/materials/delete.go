package materials

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/lib/pq"
)

func (c controller) deleteKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "资料标识不合法")
		return
	}
	ctx := r.Context()
	tx, err := c.app.DB.BeginTx(ctx, nil)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer tx.Rollback()

	err = deleteKnowledgeDocument(ctx, tx, user, id)
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, http.StatusNotFound, "资料不存在或无权访问")
		return
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func deleteKnowledgeDocument(ctx context.Context, tx *sql.Tx, user, id string) error {
	if err := platform.LockLearningWrites(ctx, tx, user); err != nil {
		return err
	}
	var documentID string
	err := tx.QueryRowContext(ctx, `SELECT id::text FROM t_knowledge_document WHERE user_id=$1 AND id=$2 FOR UPDATE`,
		user, id).Scan(&documentID)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		// 兼容没有文档 ID 的旧资料。用该组中的章节 ID 找回当前账号下的资料。
		var legacyTitle string
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(doc_title, title) FROM t_knowledge_item
			WHERE user_id=$1 AND id=$2 AND document_id IS NULL`, user, id).Scan(&legacyTitle); err != nil {
			return err
		}
		return deleteKnowledgeSections(ctx, tx, user, `document_id IS NULL AND coalesce(doc_title, title)=$2`, legacyTitle)
	default:
		return err
	}
	if err := deleteKnowledgeSections(ctx, tx, user, `document_id=$2`, documentID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM t_knowledge_document WHERE user_id=$1 AND id=$2`, user, documentID)
	return err
}

func deleteKnowledgeSections(ctx context.Context, tx *sql.Tx, user, predicate, value string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id::text FROM t_knowledge_item WHERE user_id=$1 AND `+predicate+
		` ORDER BY id FOR UPDATE`, user, value)
	if err != nil {
		return err
	}
	defer rows.Close()
	sections := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		sections = append(sections, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(sections) == 0 {
		return sql.ErrNoRows
	}
	for _, id := range sections {
		if err := platform.LockAnnotationTarget(ctx, tx, user, "SECTION", id); err != nil {
			return err
		}
	}
	ids := pq.Array(sections)
	if _, err := tx.ExecContext(ctx, `DELETE FROM t_annotation WHERE user_id=$1
		AND target_type='SECTION' AND lower(target_id)=ANY($2::text[])`, user, ids); err != nil {
		return err
	}
	if err := deleteSectionVectors(ctx, tx, user, ids); err != nil {
		return err
	}
	// 外键要求先删除学习记录。混合复习中的其他资料题目和会话仍可继续使用。
	for _, statement := range []string{
		`DELETE FROM t_help_turn WHERE question_id IN (SELECT id FROM t_question WHERE knowledge_item_id=ANY($1::uuid[]))`,
		`DELETE FROM t_review_schedule WHERE question_id IN (SELECT id FROM t_question WHERE knowledge_item_id=ANY($1::uuid[]))`,
		`DELETE FROM t_test_record WHERE question_id IN (SELECT id FROM t_question WHERE knowledge_item_id=ANY($1::uuid[]))`,
		`WITH removed AS (DELETE FROM t_question WHERE knowledge_item_id=ANY($1::uuid[]) RETURNING message_id)
		 DELETE FROM t_message WHERE id IN (SELECT message_id FROM removed)`,
		`DELETE FROM t_knowledge_item WHERE id=ANY($1::uuid[])`,
	} {
		if _, err := tx.ExecContext(ctx, statement, ids); err != nil {
			return err
		}
	}
	return nil
}
