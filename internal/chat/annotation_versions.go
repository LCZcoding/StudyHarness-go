package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

// Only load historical answers when a user opens history or follows an old branch.
func (s server) versions(w http.ResponseWriter, r *http.Request) {
	a, ok := s.requestAnnotation(w, r)
	if !ok {
		return
	}
	var data json.RawMessage
	err := s.app.DB.QueryRowContext(r.Context(), `SELECT json_build_object(
 'selected',selected_version,
 'versions',(SELECT json_agg(json_build_object('version',v.version_no,'answer',v.answer,
 'kind',v.kind,'model',v.model,'createdAt',v.created_at,
 'reviews',COALESCE((SELECT json_agg(json_build_object('id',r.id,'verdict',r.verdict,
 'report',r.report,'model',r.model,'createdAt',r.created_at) ORDER BY r.id DESC)
 FROM t_annotation_review r WHERE r.annotation_id=v.annotation_id AND r.version_no=v.version_no),'[]'))
 ORDER BY v.version_no) FROM t_annotation_version v WHERE v.annotation_id=a.id))
 FROM t_annotation a WHERE a.id=$1 AND user_id=$2`, a.ID, a.UserID).Scan(&data)
	if err != nil {
		databaseError(w, err)
		return
	}
	platform.JSON(w, 200, data)
}

func (s server) requestAnnotation(w http.ResponseWriter, r *http.Request) (annotation, bool) {
	id, ok := annotationPathID(w, r)
	if !ok {
		return annotation{}, false
	}
	user, ok := s.app.User(w, r)
	if !ok {
		return annotation{}, false
	}
	return s.ownedAnnotation(w, r.Context(), user, id, "无权访问该批注")
}

func (s server) loadAnswer(w http.ResponseWriter, ctx context.Context, a *annotation, n int) bool {
	err := s.app.DB.QueryRowContext(ctx, `SELECT answer FROM t_annotation_version WHERE annotation_id=$1 AND version_no=$2`, a.ID, n).Scan(&a.Answer)
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, 400, "答案版本不存在")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	a.Selected = n
	return true
}

func (s server) selectVersion(w http.ResponseWriter, r *http.Request) {
	a, ok := s.requestAnnotation(w, r)
	if !ok {
		return
	}
	var in struct {
		Version int `json:"version"`
	}
	if !platform.Decode(w, r, &in) {
		return
	}
	if in.Version < 1 || in.Version > a.Count {
		platform.Error(w, 400, "答案版本不存在")
		return
	}
	s.saveVersion(w, r.Context(), a.UserID, a.ID, "select", "", "", in.Version)
}

// The legacy answer column mirrors the adopted version. Incrementing under a row lock
// serializes competing writers without holding any connection during inference.
func (s server) saveVersion(w http.ResponseWriter, ctx context.Context, user string, id int64, kind, answer, model string, n int) {
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	if kind != "select" {
		err = tx.QueryRowContext(ctx, `UPDATE t_annotation SET version_count=version_count+1 WHERE id=$1 AND user_id=$2 RETURNING version_count`, id, user).Scan(&n)
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO t_annotation_version(annotation_id,version_no,answer,kind,model) VALUES($1,$2,$3,$4,$5)`, id, n, answer, kind, model)
		}
	}
	var result annotation
	if err == nil && (kind == "edit" || kind == "select") {
		result, err = scanAnnotation(tx.QueryRowContext(ctx, `UPDATE t_annotation SET
 (selected_version,answer,edited)=(SELECT version_no,answer,kind='edit' FROM t_annotation_version WHERE annotation_id=$1 AND version_no=$3)
 WHERE id=$1 AND user_id=$2 RETURNING `+annotationCols, id, user, n))
	}
	if err == nil {
		err = tx.Commit()
	}
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, 403, "无权修改该批注")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if result.ID != 0 {
		platform.JSON(w, 200, result)
		return
	}
	platform.JSON(w, 200, map[string]int{"version": n})
}

var pendingAnnotations sync.Map

func (s server) versionAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.requestAnnotation(w, r)
		if !ok {
			return
		}
		var body annotationRequest
		image, ok := decodeAnnotation(w, r, &body)
		if !ok {
			return
		}
		ctx := r.Context()
		if !s.loadAnswer(w, ctx, &a, body.Version) {
			return
		}
		text, ok := s.annotationTarget(w, ctx, a.UserID, a.Type, a.TargetID)
		if !ok {
			return
		}
		in := annotationRequest{TargetType: a.Type, TargetID: a.TargetID, ParentID: a.ParentID, ParentVersion: a.ParentVersion, BlockKey: a.BlockKey, Quote: a.Quote, Question: a.Question, Source: a.Source}
		chain, ok := s.annotationChain(w, ctx, a.UserID, in)
		if !ok {
			return
		}
		var report string
		if action == "correct" {
			err := s.app.DB.QueryRowContext(ctx, `SELECT report FROM t_annotation_review WHERE id=$1 AND annotation_id=$2 AND version_no=$3`, body.ReviewID, a.ID, body.Version).Scan(&report)
			if errors.Is(err, sql.ErrNoRows) {
				platform.Error(w, 400, "审查记录与答案版本不匹配")
				return
			}
			if err != nil {
				databaseError(w, err)
				return
			}
		}
		messages, ok := annotationMessages(w, in, chain, text, image, action, a.Answer, report)
		if !ok {
			return
		}
		key := struct {
			user string
			id   int64
		}{a.UserID, a.ID}
		if _, busy := pendingAnnotations.LoadOrStore(key, true); busy {
			platform.Error(w, 409, "本条批注正在处理中")
			return
		}
		defer pendingAnnotations.Delete(key)
		reply, model, ok := s.runAnnotation(w, ctx, a.UserID, "ANNOTATION", messages)
		if !ok {
			return
		}
		if action != "review" {
			s.saveVersion(w, ctx, a.UserID, a.ID, action, reply, model, 0)
			return
		}
		verdict, detail, _ := strings.Cut(reply, "\n")
		verdict = strings.Trim(verdict, " \r#*：:")
		switch verdict {
		case "未发现明显错误", "存在疑点", "发现错误", "无法判断":
			if strings.TrimSpace(detail) == "" {
				verdict = "无法判断"
				detail = reply
			}
		default:
			verdict = "无法判断"
			detail = reply
		}
		var id int64
		err := s.app.DB.QueryRowContext(ctx, `INSERT INTO t_annotation_review(annotation_id,version_no,model,verdict,report)
 VALUES($1,$2,$3,$4,$5) RETURNING id`, a.ID, body.Version, model, verdict, strings.TrimSpace(detail)).Scan(&id)
		if err != nil {
			databaseError(w, err)
			return
		}
		platform.JSON(w, 200, map[string]int64{"reviewId": id})
	}
}
