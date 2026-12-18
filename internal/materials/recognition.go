package materials

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/lib/pq"
)

type ocrPage struct {
	Index *int   `json:"index"`
	Text  string `json:"text"`
}
type recognition struct {
	Count int       `json:"page_count"`
	Pages []ocrPage `json:"pages"`
}

var ocrSlots = make(chan struct{}, 1)
var layout = regexp.MustCompile(`<｜ref｜>([^<]+)<｜/ref｜><｜box｜>[^<]*<｜/box｜>`)

func (o recognition) ordered(count int) ([]string, error) {
	if o.Count != count || len(o.Pages) != count {
		return nil, errors.New("页数不匹配")
	}
	result := make([]string, count)
	seen := make([]bool, count)
	for _, p := range o.Pages {
		if p.Index == nil || *p.Index < 0 || *p.Index >= count || seen[*p.Index] || len(p.Text) > 300000 {
			return nil, errors.New("页码或内容不合法")
		}
		seen[*p.Index] = true
		text := layout.ReplaceAllString(p.Text, "[$1] ")
		result[*p.Index] = strings.TrimSpace(strings.ReplaceAll(text, "\x00", ""))
	}
	return result, nil
}

func (c controller) extraction(w http.ResponseWriter, r *http.Request) {
	doc, _, ok := c.ownedOriginal(w, r)
	if !ok {
		return
	}
	rows, err := c.app.DB.QueryContext(r.Context(), "SELECT page,content FROM t_study_page_text WHERE document_id=$1 AND extraction='ocr' ORDER BY page", doc.ID)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	pages := []string{}
	for rows.Next() {
		var n int
		var text string
		if err := rows.Scan(&n, &text); err != nil {
			platform.InternalError(w, err)
			return
		}
		if n != len(pages)+1 {
			break
		}
		pages = append(pages, text)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	if len(pages) != doc.PageCount {
		pages = []string{}
	}
	platform.JSON(w, 200, pages)
}

// The browser credential never leaves the browser. Session keys are sent only to the official OCR endpoint.
func (c controller) extract(w http.ResponseWriter, r *http.Request) {
	doc, user, ok := c.ownedOriginal(w, r)
	if !ok {
		return
	}
	var input struct{ Result *recognition }
	if !platform.Decode(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 280*time.Second)
	defer cancel()
	if !occupy(ctx, ocrSlots) {
		platform.Error(w, 503, "识别服务繁忙")
		return
	}
	defer func() { <-ocrSlots }()
	if input.Result == nil {
		client, err := c.app.ModelClient(ctx, user)
		if err != nil {
			studyError(w, err)
			return
		}
		if client == nil || client.APIKey == "" || (strings.TrimRight(client.BaseURL, "/") != "https://api.deepseek.com" && strings.TrimRight(client.BaseURL, "/") != "https://api.deepseek.com/v1") {
			platform.Error(w, 422, "图片资料识别需要 DeepSeek 官方接口与密钥")
			return
		}
		var raw []byte
		if err = c.app.DB.QueryRowContext(ctx, "SELECT file_bytes FROM t_study_document WHERE user_id=$1 AND id=$2", user, doc.ID).Scan(&raw); err != nil {
			platform.InternalError(w, err)
			return
		}
		input.Result, err = recognize(ctx, client.APIKey, doc.Format, raw)
		if err != nil {
			platform.Error(w, 502, err.Error())
			return
		}
	}
	pages, err := input.Result.ordered(doc.PageCount)
	if err != nil {
		platform.Error(w, 422, "识别结果不完整，请使用逐页视觉识别")
		return
	}
	_, err = c.app.DB.ExecContext(ctx, `INSERT INTO t_study_page_text(document_id,page,content,extraction)
 SELECT id,n,body,'ocr' FROM t_study_document,unnest($3::text[]) WITH ORDINALITY AS t(body,n)
 WHERE id=$1 AND user_id=$2 ON CONFLICT(document_id,page) DO UPDATE SET content=excluded.content,extraction='ocr'`, doc.ID, user, pq.Array(pages))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, 200, pages)
}
func recognize(ctx context.Context, key, format string, raw []byte) (*recognition, error) {
	// Stream the file between the small multipart header and trailer without copying it.
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if err := form.WriteField("purpose", "rich_layout_recognition"); err != nil {
		return nil, err
	}
	if _, err := form.CreateFormFile("file", "study."+strings.ToLower(format)); err != nil {
		return nil, err
	}
	split := buf.Len()
	if err := form.Close(); err != nil {
		return nil, err
	}
	body := io.MultiReader(bytes.NewReader(buf.Bytes()[:split]), bytes.NewReader(raw), bytes.NewReader(buf.Bytes()[split:]))
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.deepseek.com/v1/tools/ocr", body)
	if err != nil {
		return nil, err
	}
	req.ContentLength = int64(buf.Len() + len(raw))
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+key)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("OCR 连接失败或超时")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("DeepSeek OCR 返回 %d，请检查文件、密钥和余额", res.StatusCode)
	}
	var result recognition
	if json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&result) != nil {
		return nil, errors.New("无法读取识别结果")
	}
	return &result, nil
}
