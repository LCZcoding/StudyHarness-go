package learning

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

type service struct{ app *platform.App }

// Register 注册测验、复习、进度、待办和演练接口。
func Register(api *gin.RouterGroup, app *platform.App) {
	s := service{app: app}
	quiz := api.Group("/quiz")
	quiz.POST("/generate", platform.HTTP(s.generateHTTP))
	quiz.POST("/:questionId/attempt", platform.HTTP(s.attemptHTTP))
	quiz.POST("/:questionId/help", platform.HTTP(s.helpHTTP))
	quiz.POST("/:questionId/skip", platform.HTTP(s.skipHTTP))
	platform.GET(quiz, "/conversations/:conversationId", s.conversationHTTP)
	platform.GET(quiz, "/:questionId/help", s.helpHistoryHTTP)

	platform.GET(api, "/todos", s.todosHTTP)
	api.POST("/review/start", platform.HTTP(s.reviewHTTP))
	api.POST("/practice/guide", platform.HTTP(s.practiceHTTP))
	platform.GET(api, "/progress", s.progressHTTP)
}

type requestError struct {
	status  int
	message string
}

func (e requestError) Error() string { return e.message }

func badRequest(message string) error { return requestError{http.StatusBadRequest, message} }

func forbidden(message string) error { return requestError{http.StatusForbidden, message} }

func respond(w http.ResponseWriter, result any, err error) {
	if err == nil {
		platform.JSON(w, http.StatusOK, result)
		return
	}
	var clientErr requestError
	if errors.As(err, &clientErr) {
		platform.Error(w, clientErr.status, clientErr.message)
		return
	}
	if status, message, ok := platform.ModelAccessError(err); ok {
		platform.Error(w, status, message)
		return
	}
	platform.InternalError(w, err)
}

func validItemID(w http.ResponseWriter, id *string) bool {
	if id == nil {
		platform.Error(w, http.StatusBadRequest, "knowledgeItemId 不能为空")
		return false
	}
	if !platform.ValidUUID(*id) {
		platform.Error(w, http.StatusBadRequest, "请求体不合法")
		return false
	}
	return true
}

func validText(w http.ResponseWriter, text string, maxLen int, blank, oversized string) bool {
	if blank != "" && strings.TrimSpace(text) == "" {
		platform.Error(w, http.StatusBadRequest, blank)
		return false
	}
	if platform.TextLen(text) > maxLen {
		platform.Error(w, http.StatusBadRequest, oversized)
		return false
	}
	return true
}

func pathQuestionID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("questionId"), 10, 64)
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "questionId 不合法")
		return 0, false
	}
	return id, true
}

func (s service) generateHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		KnowledgeItemID *string `json:"knowledgeItemId"`
	}
	if !platform.Decode(w, r, &body) || !validItemID(w, body.KnowledgeItemID) {
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		quiz, err := s.generate(r.Context(), userID, *body.KnowledgeItemID)
		respond(w, quiz, err)
	}
}

func (s service) attemptHTTP(w http.ResponseWriter, r *http.Request) {
	questionID, ok := pathQuestionID(w, r)
	if !ok {
		return
	}
	var body struct {
		Answer string `json:"answer"`
	}
	if !platform.Decode(w, r, &body) || !validText(w, body.Answer, 5000, "answer 不能为空", "作答最多 5000 字") {
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		result, err := s.attempt(r.Context(), userID, questionID, body.Answer)
		respond(w, result, err)
	}
}

func (s service) helpHTTP(w http.ResponseWriter, r *http.Request) {
	questionID, ok := pathQuestionID(w, r)
	if !ok {
		return
	}
	var body struct {
		Question string `json:"question"`
	}
	if !platform.Decode(w, r, &body) || !validText(w, body.Question, 500, "question 不能为空", "问题最多 500 字") {
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		answer, err := s.help(r.Context(), userID, questionID, body.Question)
		respond(w, map[string]string{"answer": answer}, err)
	}
}

func (s service) helpHistoryHTTP(w http.ResponseWriter, r *http.Request) {
	questionID, ok := pathQuestionID(w, r)
	if !ok {
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		turns, err := s.helpHistory(r.Context(), userID, questionID)
		respond(w, turns, err)
	}
}

func (s service) skipHTTP(w http.ResponseWriter, r *http.Request) {
	questionID, ok := pathQuestionID(w, r)
	if !ok {
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		nextDueAt, err := s.skip(r.Context(), userID, questionID)
		respond(w, map[string]any{"nextDueAt": nextDueAt}, err)
	}
}

func (s service) conversationHTTP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("conversationId")
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "conversationId 不合法")
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		quiz, err := s.conversation(r.Context(), userID, id)
		respond(w, quiz, err)
	}
}

func (s service) todosHTTP(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.app.User(w, r); ok {
		items, err := s.todos(r.Context(), userID)
		respond(w, map[string]any{"items": items}, err)
	}
}

func (s service) reviewHTTP(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.app.User(w, r); ok {
		quiz, err := s.startReview(r.Context(), userID)
		respond(w, quiz, err)
	}
}

func (s service) practiceHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		KnowledgeItemID *string `json:"knowledgeItemId"`
		Goal            string  `json:"goal"`
	}
	if !platform.Decode(w, r, &body) || !validItemID(w, body.KnowledgeItemID) ||
		!validText(w, body.Goal, 500, "", "目标最多 500 字") {
		return
	}
	if userID, ok := s.app.User(w, r); ok {
		guide, err := s.practice(r.Context(), userID, *body.KnowledgeItemID, body.Goal)
		respond(w, guide, err)
	}
}

func (s service) progressHTTP(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.app.User(w, r); ok {
		progress, err := s.progress(r.Context(), userID)
		respond(w, progress, err)
	}
}

type dbQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 同一用户的复习、重试、跳过和判分共用事务锁，使它们读到上一笔已经提交的状态。
// 锁跟随数据库事务释放。模型调用在事务之外执行，避免等待模型时占住连接和锁。
func (s service) beginQuizWrite(ctx context.Context, userID string) (*sql.Tx, error) {
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, userID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

type material struct{ id, title, content string }

func ownedMaterial(ctx context.Context, db dbQueryer, userID, itemID string) (material, error) {
	var item material
	err := db.QueryRowContext(ctx, `select id::text, title, content from t_knowledge_item where id=$1 and user_id=$2`, itemID, userID).
		Scan(&item.id, &item.title, &item.content)
	if errors.Is(err, sql.ErrNoRows) {
		err = forbidden("资料不存在或无权访问")
	}
	return item, err
}

func createConversation(ctx context.Context, tx *sql.Tx, userID, mode, userMessage string) (string, error) {
	var id string
	if err := tx.QueryRowContext(ctx, `insert into t_conversation (user_id, mode) values ($1, $2) returning id::text`, userID, mode).Scan(&id); err != nil {
		return "", err
	}
	_, err := tx.ExecContext(ctx, `insert into t_message (conversation_id, role, type, content) values ($1, 'USER', 'CHAT', $2)`, id, userMessage)
	return id, err
}

func touchConversation(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `update t_conversation set updated_at=now() where id=$1`, id)
	return err
}
