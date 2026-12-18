package materials

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

func (c controller) registerStudy(api *gin.RouterGroup) {
	platform.GET(api, "/reading-times", c.readingTimes)
	api.POST("/reading-times", platform.HTTP(c.addReadingTime))
	platform.GET(api, "/study-guides", c.guides)
	platform.GET(api, "/study-guides/:id", c.guide)
	api.PUT("/study-guides/:id", platform.HTTP(c.saveGuide))
	api.POST("/study-guides/analyze", platform.HTTP(c.analyze))
	platform.GET(api, "/study-documents/:id/extraction", c.extraction)
	api.POST("/study-documents/:id/extraction", platform.HTTP(c.extract))
}

func (c controller) readingTimes(w http.ResponseWriter, r *http.Request) {
	u, ok := c.app.User(w, r)
	if !ok {
		return
	}
	rows, err := c.app.DB.QueryContext(r.Context(), `SELECT id,reading_seconds FROM t_study_document WHERE user_id=$1 AND reading_seconds>0
 UNION ALL SELECT id,reading_seconds FROM t_knowledge_document WHERE user_id=$1 AND reading_seconds>0`, u)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	result := map[string]int64{}
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			platform.InternalError(w, err)
			return
		}
		result[id] = n
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, result)
}

func (c controller) addReadingTime(w http.ResponseWriter, r *http.Request) {
	u, ok := c.app.User(w, r)
	if !ok {
		return
	}
	var in struct {
		ID, Kind, Account string
		Seconds           int
	}
	if !platform.Decode(w, r, &in) {
		return
	}
	if !platform.ValidUUID(in.ID) || in.Account != u || in.Seconds < 1 || in.Seconds > 60 || (in.Kind != "study" && in.Kind != "knowledge") {
		platform.Error(w, 400, "阅读记录无效")
		return
	}
	table := "t_study_document"
	if in.Kind == "knowledge" {
		table = "t_knowledge_document"
	}
	var total int64
	err := c.app.DB.QueryRowContext(r.Context(), "UPDATE "+table+" SET reading_seconds=reading_seconds+$1 WHERE id=$2 AND user_id=$3 RETURNING reading_seconds", in.Seconds, in.ID, u).Scan(&total)
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, 404, "资料不存在")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, total)
}

type studyGuide struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Folder   string          `json:"folder"`
	Complete bool            `json:"complete"`
	Revision int             `json:"revision"`
	Body     json.RawMessage `json:"body,omitempty"`
	Updated  time.Time       `json:"updated"`
}

func (c controller) guides(w http.ResponseWriter, r *http.Request) {
	u, ok := c.app.User(w, r)
	if !ok {
		return
	}
	rows, err := c.app.DB.QueryContext(r.Context(), `SELECT id,title,coalesce(folder_id::text,''),complete,revision,updated_at FROM t_study_guide WHERE user_id=$1 ORDER BY updated_at DESC`, u)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	out := []studyGuide{}
	for rows.Next() {
		var g studyGuide
		if err := rows.Scan(&g.ID, &g.Title, &g.Folder, &g.Complete, &g.Revision, &g.Updated); err != nil {
			platform.InternalError(w, err)
			return
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, out)
}
func (c controller) guide(w http.ResponseWriter, r *http.Request) {
	u, ok := c.app.User(w, r)
	if !ok {
		return
	}
	var g studyGuide
	err := c.app.DB.QueryRowContext(r.Context(), `SELECT id,title,coalesce(folder_id::text,''),complete,revision,updated_at,body FROM t_study_guide WHERE user_id=$1 AND id::text=$2`, u, r.PathValue("id")).Scan(&g.ID, &g.Title, &g.Folder, &g.Complete, &g.Revision, &g.Updated, &g.Body)
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, 404, "复习资料不存在")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, g)
}

// Conditional writes prevent an older tab overwriting edits or completed batches.
func (c controller) saveGuide(w http.ResponseWriter, r *http.Request) {
	u, ok := c.app.User(w, r)
	if !ok {
		return
	}
	var g studyGuide
	if !platform.Decode(w, r, &g) {
		return
	}
	id := r.PathValue("id")
	if !platform.ValidUUID(id) || g.Folder != "" && !platform.ValidUUID(g.Folder) || strings.TrimSpace(g.Title) == "" || len([]rune(g.Title)) > 160 || len(g.Body) == 0 || g.Body[0] != '{' {
		platform.Error(w, 400, "复习资料格式不正确")
		return
	}
	var rev int
	var err error
	if g.Revision == 0 {
		err = c.app.DB.QueryRowContext(r.Context(), `INSERT INTO t_study_guide(id,user_id,title,folder_id,body,complete)
 SELECT $1,$2,$3,NULLIF($4,'')::uuid,$5,$6 WHERE $4='' OR EXISTS(SELECT 1 FROM t_material_folder WHERE user_id=$2 AND id::text=$4)
 ON CONFLICT DO NOTHING RETURNING revision`, id, u, g.Title, g.Folder, string(g.Body), g.Complete).Scan(&rev)
	} else {
		err = c.app.DB.QueryRowContext(r.Context(), `UPDATE t_study_guide SET body=$1,complete=$2,updated_at=now(),revision=revision+1 WHERE user_id=$3 AND id=$4 AND revision=$5 RETURNING revision`, string(g.Body), g.Complete, u, id, g.Revision).Scan(&rev)
	}
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, 409, "目录已变化或其他页面已保存，请重新打开")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, rev)
}

var guideSlots = make(chan struct{}, 2)

func occupy(ctx context.Context, slots chan struct{}) bool {
	select {
	case slots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}
func studyError(w http.ResponseWriter, err error) {
	if code, msg, ok := platform.ModelAccessError(err); ok {
		platform.Error(w, code, msg)
		return
	}
	platform.Error(w, 502, "模型没有返回完整结果，请检查密钥或稍后重试")
}
