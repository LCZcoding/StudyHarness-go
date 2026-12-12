package learning

import (
	"context"
	"database/sql"
	"errors"
)

type dueQuestion struct {
	questionSource
	document string
}

func dueQuestions(ctx context.Context, db dbQueryer, userID string) ([]dueQuestion, error) {
	rows, err := db.QueryContext(ctx, `
		select q.id, q.knowledge_item_id::text, q.knowledge_point_id::text,
			q.kind, q.target, m.content, coalesce(ki.doc_title, ki.title)
		from t_review_schedule rs
		join t_question q on q.id=rs.question_id
		join t_message m on m.id=q.message_id
		join t_knowledge_item ki on ki.id=q.knowledge_item_id
		where rs.user_id=$1 and rs.status='PENDING' and rs.due_at <= now()
		order by q.help_used desc, rs.due_at limit 3`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var questions []dueQuestion
	for rows.Next() {
		var q dueQuestion
		if err := rows.Scan(&q.ID, &q.itemID, &q.pointID, &q.Kind, &q.Target, &q.Text, &q.document); err != nil {
			return nil, err
		}
		questions = append(questions, q)
	}
	return questions, rows.Err()
}

func existingReview(ctx context.Context, db dbQueryer, userID string) (quizResponse[question], error) {
	var conversationID string
	err := db.QueryRowContext(ctx, `
		select id::text from t_conversation where user_id=$1 and mode='REVIEW'
		order by created_at desc limit 1`, userID).Scan(&conversationID)
	if errors.Is(err, sql.ErrNoRows) {
		return quizResponse[question]{}, nil
	}
	if err != nil {
		return quizResponse[question]{}, err
	}
	return existingQuiz(ctx, db, conversationID, true)
}

type interleavedQuestion struct {
	itemID   string
	document string
	task     taskDraft
}

func (s service) draftInterleaved(ctx context.Context, userID, document string) (interleavedQuestion, error) {
	var q interleavedQuestion
	var content string
	err := s.app.DB.QueryRowContext(ctx, `
		select id::text, content, coalesce(doc_title, title)
		from t_knowledge_item where user_id=$1 and coalesce(doc_title, title) <> $2
		order by random() limit 1`, userID, document).Scan(&q.itemID, &content, &q.document)
	if errors.Is(err, sql.ErrNoRows) {
		return interleavedQuestion{}, nil
	}
	if err != nil {
		return interleavedQuestion{}, err
	}
	verified, err := recentVerified(ctx, s.app.DB, userID)
	if err != nil {
		return interleavedQuestion{}, err
	}
	tasks, err := s.draft(ctx, userID, content, 1, false, verified)
	if err != nil {
		// 生成交错练习题失败时，把三个题位都留给现有到期题，让本轮复习仍可开始。
		return interleavedQuestion{}, nil
	}
	q.task = tasks[0]
	return q, nil
}

func (s service) startReview(ctx context.Context, userID string) (quizResponse[question], error) {
	current, err := existingReview(ctx, s.app.DB, userID)
	if err != nil || len(current.Questions) > 0 {
		return current, err
	}
	due, err := dueQuestions(ctx, s.app.DB, userID)
	if err != nil {
		return quizResponse[question]{}, err
	}
	if len(due) == 0 {
		return quizResponse[question]{}, badRequest("现在没有到期需要复习的题")
	}
	interleaved, err := s.draftInterleaved(ctx, userID, due[0].document)
	if err != nil {
		return quizResponse[question]{}, err
	}
	return s.saveReview(ctx, userID, interleaved)
}

func (s service) saveReview(ctx context.Context, userID string, interleaved interleavedQuestion) (quizResponse[question], error) {
	tx, err := s.beginQuizWrite(ctx, userID)
	if err != nil {
		return quizResponse[question]{}, err
	}
	defer tx.Rollback()
	current, err := existingReview(ctx, tx, userID)
	if err != nil || len(current.Questions) > 0 {
		return current, err
	}
	due, err := dueQuestions(ctx, tx, userID)
	if err != nil {
		return quizResponse[question]{}, err
	}
	if len(due) == 0 {
		return quizResponse[question]{}, badRequest("现在没有到期需要复习的题")
	}
	includeInterleaved := interleaved.itemID != "" && interleaved.document != due[0].document
	if includeInterleaved {
		includeInterleaved, err = materialExists(ctx, tx, userID, interleaved.itemID)
		if err != nil {
			return quizResponse[question]{}, err
		}
	}
	if includeInterleaved && len(due) > 2 {
		due = due[:2]
	}
	id, err := createConversation(ctx, tx, userID, "REVIEW", "开始复习")
	if err != nil {
		return quizResponse[question]{}, err
	}
	quiz := quizResponse[question]{id, make([]question, 0, 3)}
	for _, source := range due {
		q, err := copyQuestion(ctx, tx, id, source.questionSource)
		if err != nil {
			return quizResponse[question]{}, err
		}
		quiz.Questions = append(quiz.Questions, q)
	}
	if includeInterleaved {
		q, err := newQuestion(ctx, tx, id, userID, interleaved.itemID, interleaved.task)
		if err != nil {
			return quizResponse[question]{}, err
		}
		quiz.Questions = append(quiz.Questions, q)
	}
	return quiz, tx.Commit()
}

func countDue(ctx context.Context, db dbQueryer, userID string) (int, error) {
	var count int
	err := db.QueryRowContext(ctx, `
		select count(*) from t_review_schedule
		where user_id=$1 and status='PENDING' and due_at<=now()`, userID).Scan(&count)
	return count, err
}
