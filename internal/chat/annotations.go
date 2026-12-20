package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

const (
	maxAnnotations      = 200
	maxAnnotationAnswer = 16000
	maxDepth            = 8
	annotationCols      = `id, user_id::text, target_type, target_id, parent_id,
		block_key, quote, question, answer, edited, created_at, selected_version, version_count, parent_version, source_text, EXISTS(SELECT 1 FROM t_annotation_review r WHERE r.annotation_id=t_annotation.id)`
)

type annotation struct {
	Selected      int    `json:"selectedVersion"`
	Count         int    `json:"versionCount"`
	ParentVersion *int   `json:"parentVersion,omitempty"`
	Source        string `json:"-"`
	Reviewed      bool   `json:"reviewed"`

	ID        int64     `json:"id"`
	UserID    string    `json:"-"`
	Type      string    `json:"-"`
	TargetID  string    `json:"-"`
	ParentID  *int64    `json:"parentId"`
	BlockKey  string    `json:"blockKey"`
	Quote     string    `json:"quote"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	Edited    bool      `json:"edited"`
	CreatedAt time.Time `json:"createdAt"`
}

type annotationRequest struct {
	Source        string `json:"-"`
	ParentVersion *int   `json:"parentVersion,omitempty"`
	Version       int    `json:"version,omitempty"`
	ReviewID      int64  `json:"reviewId,omitempty"`

	TargetType  string            `json:"targetType"`
	TargetID    string            `json:"targetId"`
	BlockKey    string            `json:"blockKey"`
	Quote       string            `json:"quote"`
	Question    string            `json:"question"`
	ParentID    *int64            `json:"parentId"`
	PageContext *selectionContext `json:"pageContext,omitempty"`
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type scanner interface {
	Scan(...any) error
}

func scanAnnotation(row scanner) (annotation, error) {
	var a annotation
	err := row.Scan(&a.ID, &a.UserID, &a.Type, &a.TargetID, &a.ParentID,
		&a.BlockKey, &a.Quote, &a.Question, &a.Answer, &a.Edited, &a.CreatedAt, &a.Selected, &a.Count, &a.ParentVersion, &a.Source, &a.Reviewed)
	return a, err
}

func findAnnotation(ctx context.Context, db rowQuerier, id int64) (annotation, error) {
	return scanAnnotation(db.QueryRowContext(ctx, `SELECT `+annotationCols+` FROM t_annotation WHERE id=$1`, id))
}

func (s server) listAnnotations(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.app.User(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	targetType, targetID := r.URL.Query().Get("targetType"), r.URL.Query().Get("targetId")
	if targetType == "DOCUMENT" || targetType == "SECTION" {
		targetID = strings.ToLower(targetID)
	}
	if _, ok := s.annotationTarget(w, ctx, userID, targetType, targetID); !ok {
		return
	}
	rows, err := s.app.DB.QueryContext(ctx, `SELECT `+annotationCols+` FROM t_annotation
		WHERE user_id=$1 AND target_type=$2 AND target_id=$3 ORDER BY created_at, id`,
		userID, targetType, targetID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	result := make([]annotation, 0)
	for rows.Next() {
		item, err := scanAnnotation(rows)
		if err != nil {
			databaseError(w, err)
			return
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, result)
}

func (s server) askAnnotation(w http.ResponseWriter, r *http.Request) {
	var input annotationRequest
	imageURL, ok := decodeAnnotation(w, r, &input)
	if !ok {
		return
	}
	if input.TargetType == "" {
		platform.Error(w, http.StatusBadRequest, "targetType 不能为空")
		return
	}
	if input.TargetType != "SECTION" && input.TargetType != "NOTE" && input.TargetType != "DOCUMENT" {
		platform.Error(w, http.StatusBadRequest, "请求体不合法")
		return
	}
	for _, field := range []struct {
		value   string
		limit   int
		message string
	}{
		{input.TargetID, 64, "targetId 不合法"},
		{input.BlockKey, 32, "blockKey 不合法"},
		{input.Quote, 300, "引用片段不合法"},
		{input.Question, 500, "问题不合法"},
	} {
		if !validText(field.value, field.limit) {
			platform.Error(w, http.StatusBadRequest, field.message)
			return
		}
	}
	userID, ok := s.app.User(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	document := input.TargetType == "DOCUMENT"
	if document || input.TargetType == "SECTION" {
		input.TargetID = strings.ToLower(input.TargetID)
	}
	text, ok := s.annotationTarget(w, ctx, userID, input.TargetType, input.TargetID)
	if !ok {
		return
	}
	if input.ParentID == nil && input.ParentVersion != nil {
		platform.Error(w, 400, "缺少父批注")
		return
	}
	chain, ok := s.annotationChain(w, ctx, userID, input)
	if !ok {
		return
	}
	if len(chain) > 0 {
		input.BlockKey = chain[0].BlockKey
		input.ParentVersion = &chain[0].Selected
	}
	if !canAddAnnotation(w, ctx, s.app.DB, userID, input.TargetType, input.TargetID) {
		return
	}
	messages, ok := annotationMessages(w, input, chain, text, imageURL, "", "", "")
	if !ok {
		return
	}
	scene := "ANNOTATION"
	if len(chain) > 0 {
		scene = "ANNOTATION_CHILD"
	} else if imageURL != "" {
		scene = "ANNOTATION_VISION"
	}
	answer, model, ok := s.runAnnotation(w, ctx, userID, scene, messages)
	if ok {
		s.insertAnnotation(w, ctx, userID, input, answer, model)
	}
}

func (s server) runAnnotation(w http.ResponseWriter, ctx context.Context, userID, scene string, messages []platform.Message) (string, string, bool) {
	answer, model, err := s.app.CompleteMessages(ctx, userID, scene, messages)
	if status, message, ok := platform.ModelAccessError(err); ok {
		platform.Error(w, status, message)
		return "", "", false
	}
	answer = strings.TrimSpace(answer)
	if errors.Is(err, platform.ErrIncompleteAnswer) || platform.TextLen(answer) > maxAnnotationAnswer {
		platform.Error(w, http.StatusUnprocessableEntity, "回答过长，未保存不完整的批注。请缩小提问范围后重试。")
		return "", "", false
	}
	if err != nil || answer == "" {
		platform.Error(w, http.StatusInternalServerError, "批注生成失败，请重试")
		return "", "", false
	}
	return answer, model, true
}

func (s server) annotationTarget(w http.ResponseWriter, ctx context.Context, userID, targetType, targetID string) (string, bool) {
	if targetType != "SECTION" && targetType != "NOTE" && targetType != "DOCUMENT" {
		platform.Error(w, http.StatusBadRequest, "targetType 不合法")
		return "", false
	}
	if !validText(targetID, 64) {
		platform.Error(w, http.StatusBadRequest, "targetId 不合法")
		return "", false
	}
	var result string
	var err error
	switch targetType {
	case "DOCUMENT":
		if !platform.ValidUUID(targetID) {
			platform.Error(w, http.StatusBadRequest, "targetId 不合法")
			return "", false
		}
		err = s.app.DB.QueryRowContext(ctx, `SELECT page_count::text FROM t_study_document WHERE user_id=$1 AND id=$2`,
			userID, targetID).Scan(&result)
	case "SECTION":
		if !platform.ValidUUID(targetID) {
			platform.Error(w, http.StatusBadRequest, "targetId 不合法")
			return "", false
		}
		err = s.app.DB.QueryRowContext(ctx, `SELECT content FROM t_knowledge_item WHERE user_id=$1 AND id=$2`,
			userID, targetID).Scan(&result)
	case "NOTE":
		id, parseErr := strconv.ParseInt(targetID, 10, 64)
		if parseErr != nil {
			platform.Error(w, http.StatusBadRequest, "targetId 不合法")
			return "", false
		}
		err = s.app.DB.QueryRowContext(ctx, `SELECT m.note_content FROM t_message m
			JOIN t_conversation c ON c.id=m.conversation_id
			WHERE c.user_id=$1 AND m.id=$2 AND m.note_saved`, userID, id).Scan(&result)
	}
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, http.StatusForbidden, "无权访问该正文")
		return "", false
	}
	if err != nil {
		databaseError(w, err)
		return "", false
	}
	return result, true
}

func (s server) annotationChain(w http.ResponseWriter, ctx context.Context, userID string, input annotationRequest) ([]annotation, bool) {
	chain := make([]annotation, 0, maxDepth-1)
	version := input.ParentVersion
	for id := input.ParentID; id != nil; {
		a, err := findAnnotation(ctx, s.app.DB, *id)
		if errors.Is(err, sql.ErrNoRows) {
			platform.Error(w, http.StatusBadRequest, "父批注不存在")
			return nil, false
		}
		if err != nil {
			databaseError(w, err)
			return nil, false
		}
		if a.UserID != userID {
			platform.Error(w, http.StatusForbidden, "无权引用该批注")
			return nil, false
		}
		if a.Type != input.TargetType || a.TargetID != input.TargetID {
			platform.Error(w, http.StatusBadRequest, "父批注与本次目标不一致")
			return nil, false
		}
		if version != nil && *version != a.Selected {
			if !s.loadAnswer(w, ctx, &a, *version) {
				return nil, false
			}
		}
		version = a.ParentVersion
		chain = append(chain, a)
		if len(chain) >= maxDepth {
			platform.Error(w, http.StatusBadRequest, "追问层级已达上限")
			return nil, false
		}
		id = a.ParentID
	}
	return chain, true
}

func canAddAnnotation(w http.ResponseWriter, ctx context.Context, db rowQuerier, userID, targetType, targetID string) bool {
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM t_annotation
		WHERE user_id=$1 AND target_type=$2 AND target_id=$3`, userID, targetType, targetID).Scan(&count); err != nil {
		databaseError(w, err)
		return false
	}
	if count >= maxAnnotations {
		platform.Error(w, http.StatusBadRequest, "该正文的批注数已达上限")
		return false
	}
	return true
}

func (s server) insertAnnotation(w http.ResponseWriter, ctx context.Context, userID string, input annotationRequest, answer, model string) {
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	if err := platform.LockAnnotationTarget(ctx, tx, userID, input.TargetType, input.TargetID); err != nil {
		databaseError(w, err)
		return
	}
	if input.TargetType == "DOCUMENT" || input.TargetType == "SECTION" {
		query := `SELECT EXISTS(SELECT 1 FROM t_study_document WHERE user_id=$1 AND id=$2)`
		if input.TargetType == "SECTION" {
			query = `SELECT EXISTS(SELECT 1 FROM t_knowledge_item WHERE user_id=$1 AND id=$2)`
		}
		// 模型返回后再检查目标，避免在用户已删除的资料下保存一条新批注。
		var exists bool
		err := tx.QueryRowContext(ctx, query, userID, input.TargetID).Scan(&exists)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !exists {
			platform.Error(w, http.StatusForbidden, "无权访问该正文")
			return
		}
	}
	// 生成期间释放数据库连接。模型返回后在写入事务内重新检查批注上限，
	// 处理同一目标在此期间新增批注的情况。
	if !canAddAnnotation(w, ctx, tx, userID, input.TargetType, input.TargetID) {
		return
	}
	if input.ParentID != nil {
		if _, err := findAnnotation(ctx, tx, *input.ParentID); errors.Is(err, sql.ErrNoRows) {
			platform.Error(w, http.StatusBadRequest, "父批注不存在")
			return
		} else if err != nil {
			databaseError(w, err)
			return
		}
	}
	source := ""
	if input.ParentID == nil && input.TargetType == "DOCUMENT" && input.PageContext != nil && input.PageContext.matches(input.BlockKey, input.Quote) {
		source = input.PageContext.Text
	}
	result, err := scanAnnotation(tx.QueryRowContext(ctx, `INSERT INTO t_annotation
		(user_id, target_type, target_id, parent_id, block_key, quote, question, answer,parent_version,source_text)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+annotationCols,
		userID, input.TargetType, input.TargetID, input.ParentID, input.BlockKey, input.Quote, input.Question, answer, input.ParentVersion, source))
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO t_annotation_version(annotation_id,version_no,answer,kind,model) VALUES($1,1,$2,'initial',$3)`, result.ID, answer, model)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, result)
}

func (s server) patchAnnotation(w http.ResponseWriter, r *http.Request) {
	id, ok := annotationPathID(w, r)
	if !ok {
		return
	}
	var body map[string]json.RawMessage
	if !platform.Decode(w, r, &body) {
		return
	}
	userID, ok := s.app.User(w, r)
	if !ok {
		return
	}
	var answer *string
	if len(body) != 1 || json.Unmarshal(body["answer"], &answer) != nil || answer == nil {
		platform.Error(w, http.StatusBadRequest, "只允许提交 answer 字段")
		return
	}
	ctx := r.Context()
	if !validText(*answer, maxAnnotationAnswer) {
		if _, ok := s.ownedAnnotation(w, ctx, userID, id, "无权修改该批注"); ok {
			platform.Error(w, http.StatusBadRequest, "答案不合法")
		}
		return
	}
	s.saveVersion(w, ctx, userID, id, "edit", *answer, "", 0)
}

func (s server) deleteAnnotation(w http.ResponseWriter, r *http.Request) {
	id, ok := annotationPathID(w, r)
	if !ok {
		return
	}
	userID, ok := s.app.User(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	target, ok := s.ownedAnnotation(w, ctx, userID, id, "无权删除该批注")
	if !ok {
		return
	}
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	if err := platform.LockAnnotationTarget(ctx, tx, userID, target.Type, target.TargetID); err != nil {
		databaseError(w, err)
		return
	}
	var count int
	err = tx.QueryRowContext(ctx, `WITH RECURSIVE tree AS (
		SELECT id FROM t_annotation WHERE id=$1 AND user_id=$2
		UNION
		SELECT a.id FROM t_annotation a JOIN tree t ON a.parent_id=t.id
	), removed AS (
		DELETE FROM t_annotation WHERE id=$1 AND user_id=$2 RETURNING id
	)
	SELECT count(*) FROM tree WHERE EXISTS(SELECT 1 FROM removed)`, id, userID).Scan(&count)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if count == 0 {
		platform.Error(w, http.StatusForbidden, "无权删除该批注")
		return
	}
	platform.JSON(w, http.StatusOK, map[string]any{"id": id, "deletedCount": count})
}

func annotationPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "id 不合法")
	}
	return id, err == nil
}

func (s server) ownedAnnotation(w http.ResponseWriter, ctx context.Context, userID string, id int64, denied string) (annotation, bool) {
	a, err := scanAnnotation(s.app.DB.QueryRowContext(ctx, `SELECT `+annotationCols+` FROM t_annotation
		WHERE id=$1 AND user_id=$2`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, http.StatusForbidden, denied)
		return a, false
	}
	if err != nil {
		databaseError(w, err)
		return a, false
	}
	return a, true
}

func validText(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && platform.TextLen(value) <= limit
}
