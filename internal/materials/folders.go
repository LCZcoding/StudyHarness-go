package materials

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/lib/pq"
)

type folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c controller) listFolders(w http.ResponseWriter, r *http.Request) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	rows, err := c.app.DB.QueryContext(r.Context(), `SELECT id, name FROM t_material_folder WHERE user_id=$1 ORDER BY name, id`, user)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	result := make([]folder, 0)
	for rows.Next() {
		var item folder
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			platform.InternalError(w, err)
			return
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, result)
}

func (c controller) createFolder(w http.ResponseWriter, r *http.Request) {
	c.saveFolder(w, r, "", http.StatusCreated,
		`INSERT INTO t_material_folder(user_id, name) VALUES ($1, $2) RETURNING id, name`)
}

func (c controller) renameFolder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "文件夹标识不合法")
		return
	}
	c.saveFolder(w, r, id, http.StatusOK,
		`UPDATE t_material_folder SET name=$2 WHERE user_id=$1 AND id=$3 RETURNING id, name`)
}

func (c controller) saveFolder(w http.ResponseWriter, r *http.Request, id string, status int, query string) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	var body struct{ Name string }
	if !platform.Decode(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || textLength(name) > maxTitleChars || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		platform.Error(w, http.StatusBadRequest, "请输入 1 至 100 字的文件夹名称")
		return
	}
	args := []any{user, name}
	if id != "" {
		args = append(args, id)
	}
	var item folder
	err := c.app.DB.QueryRowContext(r.Context(), query, args...).Scan(&item.ID, &item.Name)
	var pg *pq.Error
	switch {
	case errors.Is(err, sql.ErrNoRows):
		platform.Error(w, http.StatusNotFound, "文件夹不存在或无权访问")
	case errors.As(err, &pg) && pg.Code == "23505":
		platform.Error(w, http.StatusConflict, "已存在同名文件夹")
	case err != nil:
		platform.InternalError(w, err)
	default:
		platform.JSON(w, status, item)
	}
}

func (c controller) requireFolder(w http.ResponseWriter, ctx context.Context, user, id string) bool {
	if id == "" {
		return true
	}
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "文件夹标识不合法")
		return false
	}
	var owned bool
	err := c.app.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM t_material_folder WHERE user_id=$1 AND id=$2)`, user, id).Scan(&owned)
	if err != nil {
		platform.InternalError(w, err)
		return false
	}
	if !owned {
		platform.Error(w, http.StatusNotFound, "文件夹不存在或无权访问")
	}
	return owned
}

func (c controller) moveKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	c.moveDocument(w, r, `UPDATE t_knowledge_document SET folder_id=nullif($3, '')::uuid WHERE user_id=$1 AND id=$2 RETURNING id`)
}

func (c controller) moveDocument(w http.ResponseWriter, r *http.Request, query string) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var body struct {
		FolderID json.RawMessage `json:"folderId"`
	}
	if !platform.Decode(w, r, &body) {
		return
	}
	var destination string
	if !platform.ValidUUID(id) || json.Unmarshal(body.FolderID, &destination) != nil {
		platform.Error(w, http.StatusBadRequest, "资料或文件夹标识不合法")
		return
	}
	if !c.requireFolder(w, r.Context(), user, destination) {
		return
	}
	err := c.app.DB.QueryRowContext(r.Context(), query, user, id, destination).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		platform.Error(w, http.StatusNotFound, "资料不存在或无权访问")
	case err != nil:
		platform.InternalError(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
