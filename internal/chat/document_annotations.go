package chat

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func decodeAnnotation(w http.ResponseWriter, r *http.Request, input *annotationRequest) (string, bool) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return "", platform.Decode(w, r, input)
	}
	const maxImage = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxImage+(64<<10))
	if err := r.ParseMultipartForm(maxImage + (64 << 10)); err != nil {
		platform.Error(w, http.StatusBadRequest, "原页截图最多 2 MiB")
		return "", false
	}
	defer r.MultipartForm.RemoveAll()
	payload, _, err := r.FormFile("request")
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "缺少批注内容")
		return "", false
	}
	defer payload.Close()
	data, err := io.ReadAll(io.LimitReader(payload, 65537))
	if err != nil || len(data) > 65536 || json.Unmarshal(data, input) != nil {
		platform.Error(w, http.StatusBadRequest, "批注内容不合法")
		return "", false
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		platform.Error(w, http.StatusBadRequest, "请选择截图")
		return "", false
	}
	defer file.Close()
	data, err = io.ReadAll(io.LimitReader(file, maxImage+1))
	if err != nil || len(data) > maxImage {
		platform.Error(w, http.StatusBadRequest, "原页截图最多 2 MiB")
		return "", false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 1500 || config.Height > 1500 ||
		(format != "jpeg" && format != "png") {
		platform.Error(w, http.StatusBadRequest, "请选择最长边不超过 1500 像素的 JPEG 或 PNG 截图")
		return "", false
	}
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data), true
}

// 按 PDF.js 的 UTF-16 偏移校验局部文字，无需重新加载整份原件。
type selectionContext struct {
	Start int    `json:"start"`
	Text  string `json:"text"`
}

func (c selectionContext) matches(key, quote string) bool {
	parts := strings.Split(key, "-")
	if len(parts) != 4 || parts[2] != "t" {
		return false
	}
	offset, err := strconv.Atoi(parts[3])
	if err != nil || c.Start < 0 || c.Start > offset || offset-c.Start > 300 {
		return false
	}
	before := offset - c.Start
	length := platform.TextLen(c.Text)
	if length > before+platform.TextLen(quote)+300 || c.Start+length > 80000 {
		return false
	}
	prefix := truncate(c.Text, before)
	return platform.TextLen(prefix) == before && strings.HasPrefix(c.Text[len(prefix):], quote)
}

func documentAnchor(key, pageCount string) (int, bool, bool) {
	parts := strings.Split(key, "-")
	if len(parts) < 3 || parts[0] != "p" {
		return 0, false, false
	}
	page, pageErr := strconv.Atoi(parts[1])
	pages, countErr := strconv.Atoi(pageCount)
	if pageErr != nil || countErr != nil || page < 1 || page > pages {
		return 0, false, false
	}
	switch parts[2] {
	case "t":
		if len(parts) == 4 {
			offset, err := strconv.Atoi(parts[3])
			return page, false, err == nil && offset >= 0 && offset < 80000
		}
	case "v":
		if len(parts) == 3 {
			return page, true, true
		}
		if len(parts) == 7 {
			var box [4]int
			for i, part := range parts[3:] {
				n, err := strconv.Atoi(part)
				if err != nil || n < 0 || n > 1000 {
					return page, true, false
				}
				box[i] = n
			}
			return page, true, box[2] > 0 && box[3] > 0 && box[0]+box[2] <= 1001 && box[1]+box[3] <= 1001
		}
	}
	return page, false, false
}
