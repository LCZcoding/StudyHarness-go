package core

import (
	"net/http"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

type sceneMetrics struct {
	Scene             string `json:"scene"`
	Calls             int64  `json:"calls"`
	AvgMs             int    `json:"avgMs"`
	P95Ms             int    `json:"p95Ms"`
	P95FirstTokenMs   *int   `json:"p95FirstTokenMs"`
	PromptTokens      int64  `json:"promptTokens"`
	CompletionTokens  int64  `json:"completionTokens"`
	FailedCalls       int64  `json:"failedCalls"`
	CallsWithoutUsage int64  `json:"callsWithoutUsage"`
}

func (h handlers) metrics(w http.ResponseWriter, r *http.Request) {
	days, ok := optionalInt(w, r, "days", 7)
	if !ok {
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	if days < 1 || days > 90 {
		platform.Error(w, http.StatusBadRequest, "days 必须在 1 到 90 之间")
		return
	}
	rows, err := h.app.DB.QueryContext(r.Context(), `
		select scene, count(*), coalesce(avg(latency_ms),0)::int,
			coalesce(percentile_cont(0.95) within group (order by latency_ms),0)::int,
			percentile_cont(0.95) within group (order by first_token_ms)::int,
			coalesce(sum(prompt_tokens),0), coalesce(sum(completion_tokens),0),
			count(*) filter (where not success), count(*) filter (where prompt_tokens is null)
		from t_ai_call where user_id=$1 and created_at>=now()-make_interval(days => $2)
		group by scene order by count(*) desc, scene`, user, days)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	out := struct {
		Days                  int            `json:"days"`
		Scenes                []sceneMetrics `json:"scenes"`
		TotalCalls            int64          `json:"totalCalls"`
		TotalPromptTokens     int64          `json:"totalPromptTokens"`
		TotalCompletionTokens int64          `json:"totalCompletionTokens"`
		FailedCalls           int64          `json:"failedCalls"`
		CallsWithoutUsage     int64          `json:"callsWithoutUsage"`
	}{Days: days, Scenes: make([]sceneMetrics, 0)}
	for rows.Next() {
		var item sceneMetrics
		err := rows.Scan(&item.Scene, &item.Calls, &item.AvgMs, &item.P95Ms, &item.P95FirstTokenMs,
			&item.PromptTokens, &item.CompletionTokens, &item.FailedCalls, &item.CallsWithoutUsage)
		if err != nil {
			platform.InternalError(w, err)
			return
		}
		out.Scenes = append(out.Scenes, item)
		out.TotalCalls += item.Calls
		out.TotalPromptTokens += item.PromptTokens
		out.TotalCompletionTokens += item.CompletionTokens
		out.FailedCalls += item.FailedCalls
		out.CallsWithoutUsage += item.CallsWithoutUsage
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, out)
}
