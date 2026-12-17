package core

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

const visitorCookie = "study_visitor"
const analyticsDay = "(CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai')::date"

func (h handlers) friendLinks(w http.ResponseWriter, _ *http.Request) {
	type link struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	links := []link{}
	if h.app.FriendURL != "" {
		links = append(links, link{h.app.FriendName, h.app.FriendURL})
	}
	const coursesURL = "https://henu.hodaru.com/courses/"
	if strings.TrimSuffix(h.app.FriendURL, "/") != strings.TrimSuffix(coursesURL, "/") {
		links = append(links, link{"河南大学计算机课程资源导航", coursesURL})
	}
	platform.JSON(w, http.StatusOK, links)
}

func (h handlers) recordVisit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.app.AnalyticsAdmin == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	cookie, err := r.Cookie(visitorCookie)
	id := ""
	if err == nil && platform.ValidUUID(cookie.Value) {
		id = cookie.Value
	}
	if id == "" {
		var value [16]byte
		rand.Read(value[:])
		value[6] = (value[6] & 0x0f) | 0x40
		value[8] = (value[8] & 0x3f) | 0x80
		id = fmt.Sprintf("%x-%x-%x-%x-%x", value[:4], value[4:6], value[6:8], value[8:10], value[10:])
		http.SetCookie(w, &http.Cookie{
			Name: visitorCookie, Value: id, Path: "/api/site/visit", MaxAge: 365 * 24 * 60 * 60,
			HttpOnly: true, Secure: h.app.SecureCookies, SameSite: http.SameSiteLaxMode,
		})
	}
	// 页面实际导航才会上报。每天的 UV 用随机浏览器 ID 去重，不保存账号、IP 和访问路径。
	_, err = h.app.DB.ExecContext(r.Context(), `INSERT INTO t_site_visit (visit_day, visitor_id)
		VALUES (`+analyticsDay+`, $1)
		ON CONFLICT (visit_day, visitor_id) DO UPDATE SET views = t_site_visit.views + 1`, id)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type dailyActivity struct {
	Date string `json:"date"`
	UV   int64  `json:"uv"`
	PV   int64  `json:"pv"`
}

func (h handlers) siteActivity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := h.app.UserID(r)
	if user == "" || h.app.AnalyticsAdmin == "" {
		platform.Error(w, http.StatusNotFound, "统计不可用")
		return
	}
	ctx := r.Context()
	var admin bool
	err := h.app.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM t_user WHERE id=$1 AND username=$2)`,
		user, h.app.AnalyticsAdmin).Scan(&admin)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if !admin {
		platform.Error(w, http.StatusNotFound, "统计不可用")
		return
	}
	days, ok := optionalInt(w, r, "days", 7)
	if !ok {
		return
	}
	if days != 7 && days != 30 {
		platform.Error(w, http.StatusBadRequest, "days 必须为 7 或 30")
		return
	}
	rows, err := h.app.DB.QueryContext(ctx, `
		WITH dates AS (SELECT `+analyticsDay+` - n AS day FROM generate_series(0, $1::int - 1) n),
		visits AS (SELECT visit_day, visitor_id, views FROM t_site_visit WHERE visit_day IN (SELECT day FROM dates)),
		totals AS (SELECT count(DISTINCT visitor_id) AS uv, coalesce(sum(views), 0)::bigint AS pv FROM visits),
		daily AS (SELECT visit_day, count(*) AS uv, sum(views)::bigint AS pv FROM visits GROUP BY visit_day)
		SELECT dates.day, coalesce(daily.uv, 0), coalesce(daily.pv, 0), totals.uv, totals.pv
		FROM dates CROSS JOIN totals LEFT JOIN daily ON daily.visit_day=dates.day ORDER BY dates.day`, days)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	out := struct {
		UV    int64           `json:"uv"`
		PV    int64           `json:"pv"`
		Daily []dailyActivity `json:"daily"`
	}{Daily: make([]dailyActivity, 0, days)}
	for rows.Next() {
		var day dailyActivity
		var date time.Time
		if err := rows.Scan(&date, &day.UV, &day.PV, &out.UV, &out.PV); err != nil {
			platform.InternalError(w, err)
			return
		}
		day.Date = date.Format(time.DateOnly)
		out.Daily = append(out.Daily, day)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, out)
}
