package learning

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type question struct {
	ID     int64  `json:"questionId"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Text   string `json:"text"`
}

type questionState struct {
	question
	Verdict *string `json:"verdict"`
}

type quizResponse[Q question | questionState] struct {
	ConversationID string `json:"conversationId"`
	Questions      []Q    `json:"questions"`
}

type questionSource struct {
	question
	itemID  string
	pointID *string
}

func listQuestions(ctx context.Context, db dbQueryer, conversationID string, unansweredOnly bool) ([]questionState, error) {
	rows, err := db.QueryContext(ctx, `
		select q.id, q.kind, q.target, m.content,
			case when q.skipped then 'SKIPPED' else latest.verdict end
		from t_question q
		join t_message m on m.id=q.message_id
		left join lateral (
			select verdict from t_test_record where question_id=q.id order by id desc limit 1
		) latest on true
		where m.conversation_id=$1 and (not $2 or (not q.skipped and latest.verdict is null))
		order by q.id`, conversationID, unansweredOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]questionState, 0)
	for rows.Next() {
		var state questionState
		if err := rows.Scan(&state.ID, &state.Kind, &state.Target, &state.Text, &state.Verdict); err != nil {
			return nil, err
		}
		result = append(result, state)
	}
	return result, rows.Err()
}

func existingQuiz(ctx context.Context, db dbQueryer, id string, unansweredOnly bool) (quizResponse[question], error) {
	states, err := listQuestions(ctx, db, id, unansweredOnly)
	if err != nil {
		return quizResponse[question]{}, err
	}
	quiz := quizResponse[question]{id, make([]question, 0, len(states))}
	for _, state := range states {
		quiz.Questions = append(quiz.Questions, state.question)
	}
	return quiz, nil
}

func (s service) conversation(ctx context.Context, userID, id string) (quizResponse[questionState], error) {
	var storedID string
	err := s.app.DB.QueryRowContext(ctx, `select id::text from t_conversation where id=$1 and user_id=$2`, id, userID).Scan(&storedID)
	if errors.Is(err, sql.ErrNoRows) {
		err = forbidden("会话不存在或无权访问")
	}
	if err != nil {
		return quizResponse[questionState]{}, err
	}
	questions, err := listQuestions(ctx, s.app.DB, storedID, false)
	return quizResponse[questionState]{storedID, questions}, err
}

func unfinishedSelfTest(ctx context.Context, db dbQueryer, userID, itemID string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		select c.id::text
		from t_conversation c
		join t_message m on m.conversation_id=c.id
		join t_question q on q.message_id=m.id
		where c.user_id=$1 and c.mode='SELF_TEST' and q.knowledge_item_id=$2
			and not q.skipped and not exists (select 1 from t_test_record where question_id=q.id)
		order by c.created_at desc limit 1`, userID, itemID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// 测验与待办共用这条重试条件，让待办里可重试的题进入测验时仍按同一规则判断。
const retryQuestionFrom = `
	with latest as (
		select distinct on (question_id) question_id, verdict, attempt_no
		from t_test_record where user_id=$1 order by question_id, id desc
	)
`

const retryQuestionJoins = `
	from latest l
	join t_question q on q.id=l.question_id
	join t_review_schedule rs on rs.question_id=q.id
`

const retryQuestionEligibility = `
	where l.verdict <> 'PASS' and l.attempt_no=1 and rs.status='PENDING' and rs.due_at > now()
`

func findRetry(ctx context.Context, db dbQueryer, userID, itemID string) (questionSource, error) {
	var old questionSource
	err := db.QueryRowContext(ctx, retryQuestionFrom+`
		select q.id, q.knowledge_item_id::text, q.knowledge_point_id::text, q.kind, q.target, m.content
	`+retryQuestionJoins+` join t_message m on m.id=q.message_id `+retryQuestionEligibility+`
		and q.knowledge_item_id=$2 order by q.id desc limit 1`, userID, itemID).
		Scan(&old.ID, &old.itemID, &old.pointID, &old.Kind, &old.Target, &old.Text)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return old, err
}

func recentVerified(ctx context.Context, db dbQueryer, userID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		select name from t_knowledge_point where user_id=$1 and status='VERIFIED'
		order by created_at desc limit 5`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func quizShape(retry questionSource) (int, bool) {
	if retry.ID == 0 {
		return 3, true
	}
	return 2, retry.Kind != "EXPLAIN"
}

func (s service) generate(ctx context.Context, userID, itemID string) (quizResponse[question], error) {
	item, err := ownedMaterial(ctx, s.app.DB, userID, itemID)
	if err != nil {
		return quizResponse[question]{}, err
	}
	for range 3 {
		reusable, err := unfinishedSelfTest(ctx, s.app.DB, userID, item.id)
		if err != nil {
			return quizResponse[question]{}, err
		}
		if reusable != "" {
			return existingQuiz(ctx, s.app.DB, reusable, false)
		}
		retry, err := findRetry(ctx, s.app.DB, userID, item.id)
		if err != nil {
			return quizResponse[question]{}, err
		}
		count, requireExplain := quizShape(retry)
		verified, err := recentVerified(ctx, s.app.DB, userID)
		if err != nil {
			return quizResponse[question]{}, err
		}
		tasks, err := s.draft(ctx, userID, item.content, count, requireExplain, verified)
		if err != nil {
			return quizResponse[question]{}, err
		}
		quiz, shapeChanged, err := s.saveSelfTest(ctx, userID, item, tasks, requireExplain)
		if !shapeChanged {
			return quiz, err
		}
	}
	return quizResponse[question]{}, requestError{409, "测验状态已更新，请重试"}
}

func (s service) saveSelfTest(ctx context.Context, userID string, item material, tasks []taskDraft, requireExplain bool) (quizResponse[question], bool, error) {
	tx, err := s.beginQuizWrite(ctx, userID)
	if err != nil {
		return quizResponse[question]{}, false, err
	}
	defer tx.Rollback()
	exists, err := materialExists(ctx, tx, userID, item.id)
	if err != nil {
		return quizResponse[question]{}, false, err
	}
	if !exists {
		return quizResponse[question]{}, false, forbidden("资料不存在或无权访问")
	}
	reusable, err := unfinishedSelfTest(ctx, tx, userID, item.id)
	if err != nil {
		return quizResponse[question]{}, false, err
	}
	if reusable != "" {
		quiz, err := existingQuiz(ctx, tx, reusable, false)
		return quiz, false, err
	}
	retry, err := findRetry(ctx, tx, userID, item.id)
	if err != nil {
		return quizResponse[question]{}, false, err
	}
	count, needsExplain := quizShape(retry)
	if count != len(tasks) || needsExplain != requireExplain {
		return quizResponse[question]{}, true, nil
	}
	id, err := createConversation(ctx, tx, userID, "SELF_TEST", "请考考我："+item.title)
	if err != nil {
		return quizResponse[question]{}, false, err
	}
	quiz := quizResponse[question]{id, make([]question, 0, 3)}
	if retry.ID != 0 {
		q, err := copyQuestion(ctx, tx, id, retry)
		if err != nil {
			return quizResponse[question]{}, false, err
		}
		quiz.Questions = append(quiz.Questions, q)
	}
	for _, task := range tasks {
		q, err := newQuestion(ctx, tx, id, userID, item.id, task)
		if err != nil {
			return quizResponse[question]{}, false, err
		}
		quiz.Questions = append(quiz.Questions, q)
	}
	return quiz, false, tx.Commit()
}

func materialExists(ctx context.Context, tx *sql.Tx, userID, itemID string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM t_knowledge_item WHERE user_id=$1 AND id=$2)`,
		userID, itemID).Scan(&exists)
	return exists, err
}

func copyQuestion(ctx context.Context, tx *sql.Tx, conversationID string, source questionSource) (question, error) {
	q, err := insertQuestion(ctx, tx, conversationID, source)
	if err != nil {
		return question{}, err
	}
	result, err := tx.ExecContext(ctx, `update t_review_schedule set question_id=$1 where question_id=$2`, q.ID, source.ID)
	if err != nil {
		return question{}, err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return question{}, fmt.Errorf("moving review schedule for question %d affected %d rows: %v", source.ID, rows, err)
	}
	return q, nil
}

func newQuestion(ctx context.Context, tx *sql.Tx, conversationID, userID, itemID string, task taskDraft) (question, error) {
	var pointID string
	err := tx.QueryRowContext(ctx, `
		insert into t_knowledge_point (user_id, name, status) values ($1, $2, 'CANDIDATE')
		on conflict (user_id, name) do update set name=excluded.name returning id::text`, userID, task.Target).Scan(&pointID)
	if err != nil {
		return question{}, err
	}
	return insertQuestion(ctx, tx, conversationID, questionSource{
		question: question{Kind: task.Kind, Target: task.Target, Text: task.Text},
		itemID:   itemID, pointID: &pointID,
	})
}

func insertQuestion(ctx context.Context, tx *sql.Tx, conversationID string, source questionSource) (question, error) {
	q := source.question
	err := tx.QueryRowContext(ctx, `
		with message as (
			insert into t_message (conversation_id, role, type, content)
			values ($1, 'ASSISTANT', 'QUESTION', $2) returning id
		)
		insert into t_question (message_id, knowledge_item_id, knowledge_point_id, kind, target)
		select id, $3, $4, $5, $6 from message returning id`,
		conversationID, q.Text, source.itemID, source.pointID, q.Kind, q.Target).Scan(&q.ID)
	return q, err
}
