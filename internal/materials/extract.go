package materials

import (
	"bytes"
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dslipak/pdf"
)

var errPDF = errors.New("PDF 解析失败，请确认文件未加密且格式正常")

func extractDocument(ctx context.Context, filename string, data []byte) (string, error) {
	var text string
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".md", ".txt":
		text = string(data)
		if !utf8.ValidString(text) {
			text = string([]rune(text))
		}
	case ".pdf":
		var err error
		text, err = extractPDF(ctx, data)
		if err != nil {
			return "", err
		}
	default:
		return "", errors.New("只支持 .md / .txt / .pdf")
	}
	if textLength(text) < 100 || strings.TrimSpace(text) == "" {
		return "", errors.New("这个文件没有可提取的文字（PDF 可能是扫描件），请换成文字版或转成 .md")
	}
	return text, nil
}

func extractPDF(ctx context.Context, data []byte) (text string, err error) {
	// Some malformed streams panic inside the PDF parser. Report a bad upload
	// without losing the HTTP connection.
	defer func() {
		if recover() != nil {
			text, err = "", errPDF
		}
	}()
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", errPDF
	}
	var output strings.Builder
	for i := 1; i <= reader.NumPage(); i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		page := reader.Page(i)
		if page.V.IsNull() {
			return "", errPDF
		}
		if !page.V.Key("Contents").IsNull() {
			appendGlyphs(&output, page.Content().Text)
		}
		output.WriteByte('\n')
	}
	return output.String(), nil
}

func appendGlyphs(output *strings.Builder, glyphs []pdf.Text) {
	for i, glyph := range glyphs {
		if i > 0 {
			previous := glyphs[i-1]
			onePoint := math.Max(1, math.Abs(glyph.FontSize)*0.12)
			if math.Abs(glyph.Y-previous.Y) > onePoint {
				output.WriteByte('\n')
			} else if glyph.X-previous.X-previous.W > onePoint &&
				!strings.HasSuffix(previous.S, " ") && strings.TrimLeftFunc(glyph.S, unicode.IsSpace) == glyph.S {
				output.WriteByte(' ')
			}
		}
		output.WriteString(glyph.S)
	}
}
