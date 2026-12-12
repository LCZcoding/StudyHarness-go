package materials

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dslipak/pdf"
)

const originalLimit = 50 << 20
const convertedLimit = 80 << 20
const pageLimit = 200

var errOfficeMissing = errors.New("课件预览暂不可用，请联系管理员检查 LibreOffice Impress")
var errSlide = errors.New("课件解析失败，请确认文件完整且未加密")
var errSlideTimeout = errors.New("课件转换超时，请稍后重试或拆分文件")
var errPages = errors.New("文件须包含 1 至 200 页")
var errPreviewSize = errors.New("生成的课件预览过大，请拆分文件后再上传")

type documentPreviews struct {
	dir     string
	command string
	slot    chan struct{}
}

func newDocumentPreviews(dataDir, command string) *documentPreviews {
	return &documentPreviews{dir: filepath.Join(dataDir, "slide-previews"), command: command, slot: make(chan struct{}, 1)}
}

func (p *documentPreviews) acquire(ctx context.Context) error {
	select {
	case p.slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *documentPreviews) release() { <-p.slot }

func (p *documentPreviews) path(id string) string { return filepath.Join(p.dir, id+".pdf") }

func (p *documentPreviews) store(id string, content []byte) {
	if err := p.write(id, content); err != nil {
		slog.Warn("store slide preview", "document_id", id, "error", err)
	}
}

func (p *documentPreviews) write(id string, content []byte) error {
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(p.dir, "preview-*.pdf")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(content)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	return os.Rename(file.Name(), p.path(id))
}

func validSlides(format string, data []byte) bool {
	if format == "PPT" {
		return bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1})
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	found := false
	var expanded uint64
	for _, file := range reader.File {
		if file.UncompressedSize64 > 256<<20 || expanded > 256<<20-file.UncompressedSize64 {
			return false
		}
		expanded += file.UncompressedSize64
		name := strings.ToLower(file.Name)
		if name == "ppt/vbaproject.bin" {
			return false
		}
		found = found || name == "ppt/presentation.xml"
	}
	return found
}

func (p *documentPreviews) convert(ctx context.Context, format string, data []byte) ([]byte, error) {
	if !validSlides(format, data) {
		return nil, errSlide
	}
	command := p.command
	if command == "" {
		command = "soffice"
	}
	executable, err := exec.LookPath(command)
	if err != nil {
		slog.Error("slide preview unavailable", "format", format, "error", err)
		return nil, errOfficeMissing
	}
	work, err := os.MkdirTemp("", "study-slides-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	source := filepath.Join(work, "slides."+strings.ToLower(format))
	if err := os.WriteFile(source, data, 0600); err != nil {
		return nil, err
	}
	// 每次转换使用独立配置，禁止宏，避免连接桌面进程或复用其他请求的状态。
	profileDir := filepath.Join(work, "profile")
	if err := os.MkdirAll(filepath.Join(profileDir, "user"), 0700); err != nil {
		return nil, err
	}
	settings := `<?xml version="1.0" encoding="UTF-8"?><oor:items xmlns:oor="http://openoffice.org/2001/registry"><item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="MacroSecurityLevel" oor:op="fuse"><value>3</value></prop></item></oor:items>`
	if err := os.WriteFile(filepath.Join(profileDir, "user", "registrymodifications.xcu"), []byte(settings), 0600); err != nil {
		return nil, err
	}
	profilePath := filepath.ToSlash(profileDir)
	if !strings.HasPrefix(profilePath, "/") {
		profilePath = "/" + profilePath
	}
	profile := url.URL{Scheme: "file", Path: profilePath}
	conversion, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	filter := `pdf:impress_pdf_Export:{"ExportHiddenSlides":{"type":"boolean","value":"true"}}`
	cmd := exec.CommandContext(conversion, executable, "-env:UserInstallation="+profile.String(),
		"--headless", "--nologo", "--nodefault", "--norestore",
		"--convert-to", filter, "--outdir", work, source)
	// systemd 服务账号可能没有可写的家目录，将 dconf 等缓存限制在本次转换目录。
	cmd.Env = append(os.Environ(), "XDG_CACHE_HOME="+filepath.Join(work, "cache"))
	if err := cmd.Run(); err != nil {
		slog.Warn("slide conversion failed", "format", format, "error", err, "timeout", conversion.Err() == context.DeadlineExceeded)
		if conversion.Err() == context.DeadlineExceeded {
			return nil, errSlideTimeout
		}
		return nil, errSlide
	}
	file, err := os.Open(filepath.Join(work, "slides.pdf"))
	if errors.Is(err, os.ErrNotExist) {
		slog.Warn("slide conversion produced no PDF", "format", format)
		return nil, errSlide
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, err := io.ReadAll(io.LimitReader(file, convertedLimit+1))
	if len(result) > convertedLimit {
		return nil, errPreviewSize
	}
	return result, err
}

func openPDF(data io.ReaderAt, size int64) (reader *pdf.Reader, pages int, err error) {
	defer func() {
		if recover() != nil {
			reader, pages, err = nil, 0, errPDF
		}
	}()
	reader, err = pdf.NewReader(data, size)
	if err != nil {
		return nil, 0, errPDF
	}
	pages = reader.NumPage()
	if pages < 1 || pages > pageLimit {
		return nil, 0, errPages
	}
	return reader, pages, nil
}

func pdfPageText(data []byte, page int) (text string, err error) {
	defer func() {
		if recover() != nil {
			text, err = "", errPDF
		}
	}()
	reader, pages, err := openPDF(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	if page < 1 || page > pages {
		return "", errPages
	}
	original := reader.Page(page)
	if original.V.IsNull() {
		return "", errPDF
	}
	var output strings.Builder
	if !original.V.Key("Contents").IsNull() {
		appendGlyphs(&output, original.Content().Text)
	}
	return truncate(output.String(), 80000), nil
}
