package learning

import (
	"context"
	"errors"
	"strings"
	"time"
)

type todoItem struct {
	Type            string  `json:"type"`
	KnowledgeItemID *string `json:"knowledgeItemId"`
	ConversationID  *string `json:"conversationId"`
	Title           string  `json:"title"`
	Count           int     `json:"count"`
}

func (s service) todos(ctx context.Context, userID string) ([]todoItem, error) {
	count, err := countDue(ctx, s.app.DB, userID)
	if err != nil {
		return nil, err
	}
	items := make([]todoItem, 0)
	if count > 0 {
		items = append(items, todoItem{Type: "REVIEW", Title: "到期复习", Count: count})
	}
	rows, err := s.app.DB.QueryContext(ctx, retryQuestionFrom+`
		select type, item_id, conversation_id, title, count from (
			select 1 as priority, max(q.id) as newest, 'RETRY' as type,
				q.knowledge_item_id::text as item_id, null::text as conversation_id, ki.title, count(*) as count
	`+retryQuestionJoins+` join t_knowledge_item ki on ki.id=q.knowledge_item_id `+retryQuestionEligibility+`
			group by q.knowledge_item_id, ki.title
			union all
			select 2, max(m.id), 'UNTESTED', q.knowledge_item_id::text, m.conversation_id::text, ki.title, count(*)
			from t_question q
			join t_message m on m.id=q.message_id
			join t_knowledge_item ki on ki.id=q.knowledge_item_id
			where ki.user_id=$1 and not exists (select 1 from t_test_record where question_id=q.id)
			group by q.knowledge_item_id, m.conversation_id, ki.title
		) as pending order by priority, newest desc`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item todoItem
		if err := rows.Scan(&item.Type, &item.KnowledgeItemID, &item.ConversationID, &item.Title, &item.Count); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type practiceGuide struct {
	ConversationID string `json:"conversationId"`
	Content        string `json:"content"`
}

func (s service) practice(ctx context.Context, userID, itemID, goal string) (practiceGuide, error) {
	item, err := ownedMaterial(ctx, s.app.DB, userID, itemID)
	if err != nil {
		return practiceGuide{}, err
	}
	prompt := "材料标题：" + item.title + "\n\n材料内容：\n" + truncateMaterial(item.content, 8000)
	storedMessage := "给我一个练习任务：" + item.title
	if goal = strings.TrimSpace(goal); goal != "" {
		prompt += "\n\n我的目标：" + goal
		storedMessage = "我想这样练：" + goal
	}
	content, err := s.app.Complete(ctx, userID, "PRACTICE", practicePrompt, prompt)
	if err != nil {
		return practiceGuide{}, err
	}
	if strings.TrimSpace(content) == "" {
		return practiceGuide{}, errors.New("生成练习指引失败，请重试")
	}
	tx, err := s.app.DB.BeginTx(ctx, nil)
	if err != nil {
		return practiceGuide{}, err
	}
	defer tx.Rollback()
	id, err := createConversation(ctx, tx, userID, "PRACTICE", storedMessage)
	if err != nil {
		return practiceGuide{}, err
	}
	if _, err = tx.ExecContext(ctx, `
		insert into t_message (conversation_id, role, type, content)
		values ($1, 'ASSISTANT', 'CHAT', $2)`, id, content); err != nil {
		return practiceGuide{}, err
	}
	return practiceGuide{id, content}, tx.Commit()
}

type weekView struct {
	WeekStart string `json:"weekStart"`
	Attempts  int    `json:"attempts"`
}

type progressView struct {
	MasteredItems int        `json:"masteredItems"`
	TotalItems    int        `json:"totalItems"`
	StreakDays    int        `json:"streakDays"`
	DueCount      int        `json:"dueCount"`
	Weeks         []weekView `json:"weeks"`
}

func (s service) progress(ctx context.Context, userID string) (progressView, error) {
	var result progressView
	err := s.app.DB.QueryRowContext(ctx, `
		with latest as (
			select distinct on (question_id) question_id, verdict from t_test_record
			where user_id=$1 order by question_id, id desc
		), mastered as (
			select q.knowledge_item_id from t_question q
			join t_message m on m.id=q.message_id
			join t_conversation c on c.id=m.conversation_id
			join t_knowledge_item ki on ki.id=q.knowledge_item_id
			left join latest l on l.question_id=q.id
			where ki.user_id=$1 and c.mode='SELF_TEST'
			group by q.knowledge_item_id having count(*)=count(*) filter (where l.verdict='PASS')
		)
		select (select count(*) from mastered),
			(select count(*) from t_knowledge_item where user_id=$1)`, userID).
		Scan(&result.MasteredItems, &result.TotalItems)
	if err != nil {
		return progressView{}, err
	}
	if result.DueCount, err = countDue(ctx, s.app.DB, userID); err != nil {
		return progressView{}, err
	}
	// Java groups PostgreSQL timestamps by Shanghai calendar date. Use the
	// same calendar for the streak and the eight Monday-aligned buckets.
	today := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60))
	rows, err := s.app.DB.QueryContext(ctx, `
		select (created_at at time zone 'Asia/Shanghai')::date, count(*)
		from t_test_record where user_id=$1 and created_at >= now()-interval '365 days'
		group by 1`, userID)
	if err != nil {
		return progressView{}, err
	}
	defer rows.Close()
	byDay := make(map[string]int)
	for rows.Next() {
		var day time.Time
		var count int
		if err := rows.Scan(&day, &count); err != nil {
			return progressView{}, err
		}
		byDay[day.Format(time.DateOnly)] = count
	}
	if err := rows.Err(); err != nil {
		return progressView{}, err
	}
	result.StreakDays, result.Weeks = activity(today, byDay)
	return result, nil
}

func activity(today time.Time, byDay map[string]int) (int, []weekView) {
	cursor := today
	if byDay[cursor.Format(time.DateOnly)] == 0 {
		cursor = cursor.AddDate(0, 0, -1)
	}
	streak := 0
	for byDay[cursor.Format(time.DateOnly)] > 0 {
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	weeks := make([]weekView, 0, 8)
	for weeksAgo := 7; weeksAgo >= 0; weeksAgo-- {
		week := monday.AddDate(0, 0, -7*weeksAgo)
		view := weekView{WeekStart: week.Format(time.DateOnly)}
		for offset := 0; offset < 7; offset++ {
			view.Attempts += byDay[week.AddDate(0, 0, offset).Format(time.DateOnly)]
		}
		weeks = append(weeks, view)
	}
	return streak, weeks
}
