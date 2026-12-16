package materials

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/lib/pq"
)

// Build one missing document per request so the first results need not wait for conversion.
func (c controller) indexNext(w http.ResponseWriter, r *http.Request) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	var input struct{ After string }
	if !platform.Decode(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	var d originalDocument
	err := c.app.DB.QueryRowContext(ctx, `SELECT id,format,page_count FROM t_study_document d WHERE user_id=$1 AND id::text>$2
 AND NOT EXISTS(SELECT 1 FROM t_study_page_text t WHERE t.document_id=d.id)
 ORDER BY id::text LIMIT 1`, user, input.After).Scan(&d.ID, &d.Format, &d.PageCount)
	if errors.Is(err, sql.ErrNoRows) {
		platform.JSON(w, 200, map[string]bool{"done": true})
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	var data []byte
	if d.Format == "PDF" {
		err = c.app.DB.QueryRowContext(ctx, "SELECT file_bytes FROM t_study_document WHERE id=$1 AND user_id=$2", d.ID, user).Scan(&data)
	} else {
		data, err = c.convertSavedOriginal(ctx, d, user)
	}
	if err == nil {
		err = c.documents.acquire(ctx)
		if err == nil {
			defer c.documents.release()
			var texts []string
			texts, err = indexPages(ctx, data, d.PageCount)
			if err == nil {
				_, err = c.app.DB.ExecContext(ctx, `INSERT INTO t_study_page_text(document_id,page,content)
 SELECT id,n,body FROM t_study_document,unnest($3::text[]) WITH ORDINALITY AS t(body,n)
 WHERE id=$1 AND user_id=$2 ON CONFLICT DO NOTHING`, d.ID, user, pq.Array(texts))
			}
		}
	}
	platform.JSON(w, 200, map[string]any{"after": d.ID, "failed": err != nil})
}

func indexPages(ctx context.Context, data []byte, count int) (texts []string, err error) {
	defer func() {
		if recover() != nil {
			texts, err = nil, errPDF
		}
	}()
	reader, pages, err := openPDF(bytes.NewReader(data), int64(len(data)))
	if err != nil || pages != count {
		return nil, errPDF
	}
	texts = make([]string, pages)
	for i := range texts {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		page := reader.Page(i + 1)
		if page.V.IsNull() {
			return nil, errPDF
		}
		if page.V.Key("Contents").IsNull() {
			continue
		}
		var output strings.Builder
		appendGlyphs(&output, page.Content().Text)
		texts[i] = strings.ReplaceAll(truncate(output.String(), 80000), "\x00", "")
	}
	return texts, nil
}

const searchSQL = `
WITH entries(kind,target,item,page,title,body,stamp) AS (
 SELECT 'document',id::text,'',0,filename,'',created_at FROM t_study_document WHERE user_id=$1
 UNION ALL SELECT 'document',d.id::text,'',t.page,d.filename,t.content,d.created_at FROM t_study_page_text t JOIN t_study_document d ON d.id=t.document_id WHERE d.user_id=$1
 UNION ALL SELECT 'section',id::text,'',0,concat_ws(' · ',doc_title,title),content,created_at FROM t_knowledge_item WHERE user_id=$1
 UNION ALL SELECT 'note',m.id::text,'',0,coalesce(nullif(note_title,''),'笔记'),coalesce(note_content,content),m.created_at FROM t_message m JOIN t_conversation c ON c.id=m.conversation_id WHERE c.user_id=$1 AND note_saved
 UNION ALL SELECT lower(target_type),target_id,id::text,CASE WHEN target_type='DOCUMENT' THEN coalesce(substring(block_key from '^p-([0-9]+)')::int,1) ELSE 0 END,'批注 · '||left(question,60),concat_ws(' ',quote,question,answer),created_at FROM t_annotation WHERE user_id=$1
 UNION ALL SELECT 'chat',c.id::text,m.id::text,0,'历史对话',content,m.created_at FROM t_message m JOIN t_conversation c ON c.id=m.conversation_id WHERE c.user_id=$1 AND m.role IN ('USER','ASSISTANT') AND c.mode='FREE_CHAT'
), hits AS (
 SELECT *,strpos(lower(body),lower($2)) AS pos, (page=0 AND strpos(lower(title),lower($2))>0) AS named FROM entries
 WHERE $3='' OR $3=CASE WHEN kind='chat' THEN 'chat' WHEN item<>'' THEN 'annotation' ELSE 'document' END
)
SELECT kind,target,item,page,title,substring(body from greatest(pos-42,1) for 180)
FROM hits WHERE named OR pos>0 ORDER BY named DESC,stamp DESC,target,page,item LIMIT 60`

func (c controller) search(w http.ResponseWriter, r *http.Request) {
	user, ok := c.app.User(w, r)
	if !ok {
		return
	}
	values := r.URL.Query()
	q := strings.TrimSpace(values.Get("q"))
	if q == "" || len(q) > 320 || strings.ContainsRune(q, 0) {
		platform.Error(w, 400, "搜索词无效")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	rows, err := c.app.DB.QueryContext(ctx, searchSQL, user, q, values.Get("kind"))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	results := []map[string]any{}
	for rows.Next() {
		var kind, target, item, title, body string
		var page int
		if err := rows.Scan(&kind, &target, &item, &page, &title, &body); err != nil {
			platform.InternalError(w, err)
			return
		}
		results = append(results, map[string]any{"kind": kind, "target": target, "item": item, "page": page, "title": title, "body": body})
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	platform.JSON(w, 200, results)
}
