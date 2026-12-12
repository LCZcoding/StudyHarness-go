package learning

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type questionContext struct {
	question
	conversationID string
	pointID        *string
	material       string
}

func ownedQuestion(ctx context.Context, db dbQueryer, userID string, questionID int64) (questionContext, error) {
	q := questionContext{question: question{ID: questionID}}
	err := db.QueryRowContext(ctx, `
		select m.content, q.kind, q.target, m.conversation_id::text,
			q.knowledge_point_id::text, ki.content
		from t_question q
		join t_message m on m.id=q.message_id
		join t_conversation c on c.id=m.conversation_id
		join t_knowledge_item ki on ki.id=q.knowledge_item_id
		where q.id=$1 and c.user_id=$2`, questionID, userID).
		Scan(&q.Text, &q.Kind, &q.Target, &q.conversationID, &q.pointID, &q.material)
	if errors.Is(err, sql.ErrNoRows) {
		err = forbidden("题目不存在或无权访问")
	}
	return q, err
}

type attemptResult struct {
	grading
	RetryAllowed bool       `json:"retryAllowed"`
	Stage        int        `json:"stage"`
	NextDueAt    *time.Time `json:"nextDueAt"`
	AttemptNo    int        `json:"attemptNo"`
}

func (s service) attempt(ctx context.Context, userID string, questionID int64, answer string) (attemptResult, error) {
	question, err := ownedQuestion(ctx, s.app.DB, userID, questionID)
	if err != nil {
		return attemptResult{}, err
	}
	assessment, err := s.grade(ctx, userID, question, answer)
	if err != nil {
		return attemptResult{}, err
	}
	tx, err := s.beginQuizWrite(ctx, userID)
	if err != nil {
		return attemptResult{}, err
	}
	defer tx.Rollback()

	result := attemptResult{grading: assessment}
	err = tx.QueryRowContext(ctx, `select count(r.id)+1 from t_question q
		left join t_test_record r on r.question_id=q.id where q.id=$1 group by q.id`, questionID).Scan(&result.AttemptNo)
	if errors.Is(err, sql.ErrNoRows) {
		return attemptResult{}, forbidden("题目不存在或无权访问")
	}
	if err != nil {
		return attemptResult{}, err
	}
	if result.AttemptNo > 2 {
		return attemptResult{}, badRequest("这道题已经补讲过了，等下次复习再讲")
	}
	_, err = tx.ExecContext(ctx, `
		insert into t_test_record (user_id, question_id, answer, feedback, verdict, attempt_no)
		values ($1, $2, $3, $4, $5, $6)`, userID, questionID, answer, assessment.Feedback, assessment.Verdict, result.AttemptNo)
	if err != nil {
		return attemptResult{}, err
	}
	if assessment.Verdict != "FAIL" && question.pointID != nil {
		_, err = tx.ExecContext(ctx, `
			update t_knowledge_point set status='VERIFIED' where id=$1 and status='CANDIDATE'`, *question.pointID)
		if err != nil {
			return attemptResult{}, err
		}
	}
	result.Stage, result.NextDueAt, err = updateSchedule(ctx, tx, userID, questionID, assessment.Verdict)
	if err != nil {
		return attemptResult{}, err
	}
	if err = touchConversation(ctx, tx, question.conversationID); err != nil {
		return attemptResult{}, err
	}
	result.RetryAllowed = assessment.Verdict != "PASS" && result.AttemptNo == 1
	return result, tx.Commit()
}

type schedulePlan struct {
	stage int
	days  int
	done  bool
}

func planSchedule(verdict string, stage int, status string) schedulePlan {
	switch verdict {
	case "PARTIAL":
		return schedulePlan{stage: 1, days: 3}
	case "FAIL":
		return schedulePlan{stage: 1, days: 1}
	}
	if stage == 0 || status == "DONE" {
		return schedulePlan{stage: 1, days: 1}
	}
	switch stage {
	case 1:
		return schedulePlan{stage: 3, days: 3}
	case 3:
		return schedulePlan{stage: 7, days: 7}
	default:
		return schedulePlan{stage: 7, done: true}
	}
}

func updateSchedule(ctx context.Context, tx *sql.Tx, userID string, questionID int64, verdict string) (int, *time.Time, error) {
	var stage int
	var status string
	err := tx.QueryRowContext(ctx, `select stage, status from t_review_schedule where question_id=$1`, questionID).
		Scan(&stage, &status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, nil, err
	}
	plan := planSchedule(verdict, stage, status)
	if plan.done {
		_, err := tx.ExecContext(ctx, `
			update t_review_schedule set status='DONE', done_at=now() where question_id=$1 and status='PENDING'`, questionID)
		return plan.stage, nil, err
	}
	var nextDueAt time.Time
	err = tx.QueryRowContext(ctx, `
		insert into t_review_schedule (user_id, question_id, stage, due_at)
		values ($1, $2, $3, now()+make_interval(days => $4))
		on conflict (question_id) do update set
			stage=excluded.stage, due_at=excluded.due_at, status='PENDING', done_at=null
		returning due_at`, userID, questionID, plan.stage, plan.days).Scan(&nextDueAt)
	nextDueAt = nextDueAt.UTC()
	return plan.stage, &nextDueAt, err
}

func (s service) skip(ctx context.Context, userID string, questionID int64) (*time.Time, error) {
	tx, err := s.beginQuizWrite(ctx, userID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var skipped, answered bool
	err = tx.QueryRowContext(ctx, `
		select q.skipped, exists (select 1 from t_test_record where question_id=q.id)
		from t_question q
		join t_message m on m.id=q.message_id
		join t_conversation c on c.id=m.conversation_id
		where q.id=$1 and c.user_id=$2`, questionID, userID).Scan(&skipped, &answered)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, forbidden("题目不存在或无权访问")
	}
	if err != nil {
		return nil, err
	}
	if answered {
		return nil, badRequest("这道题已经作答，不能跳过")
	}
	if skipped {
		return nil, badRequest("这道题已经跳过")
	}
	if _, err = tx.ExecContext(ctx, `update t_question set skipped=true where id=$1`, questionID); err != nil {
		return nil, err
	}
	var due time.Time
	err = tx.QueryRowContext(ctx, `
		update t_review_schedule set due_at=now()+interval '1 day'
		where question_id=$1 and status='PENDING' returning due_at`, questionID).Scan(&due)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, tx.Commit()
	}
	if err != nil {
		return nil, err
	}
	due = due.UTC()
	return &due, tx.Commit()
}

type helpTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s service) help(ctx context.Context, userID string, questionID int64, userQuestion string) (string, error) {
	question, err := ownedQuestion(ctx, s.app.DB, userID, questionID)
	if err != nil {
		return "", err
	}
	prompt := "材料：\n" + truncateMaterial(question.material, 8000) + "\n\n题目：" + question.Text +
		"\n\n我的问题：" + userQuestion
	answer, err := s.app.Complete(ctx, userID, "HELP", helpPrompt, prompt)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(answer) == "" {
		return "", errors.New("求助回答生成失败，请重试")
	}
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// 更新题目取得行锁。题目在模型返回前被删除时，不再写入求助记录。
	var current int64
	err = tx.QueryRowContext(ctx, `update t_question set help_used=true where id=$1 returning id`, questionID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return "", forbidden("题目不存在或无权访问")
	}
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `
		insert into t_help_turn (question_id, role, content)
		values ($1, 'USER', $2), ($1, 'ASSISTANT', $3)`, questionID, userQuestion, answer); err != nil {
		return "", err
	}
	return answer, tx.Commit()
}

func (s service) helpHistory(ctx context.Context, userID string, questionID int64) ([]helpTurn, error) {
	if _, err := ownedQuestion(ctx, s.app.DB, userID, questionID); err != nil {
		return nil, err
	}
	rows, err := s.app.DB.QueryContext(ctx, `select role, content from t_help_turn where question_id=$1 order by id`, questionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	turns := make([]helpTurn, 0)
	for rows.Next() {
		var turn helpTurn
		if err := rows.Scan(&turn.Role, &turn.Content); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, rows.Err()
}
