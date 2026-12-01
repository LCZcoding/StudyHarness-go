package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/go-pdf/fpdf"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func openToolRoot(base, userID string) (*os.Root, error) {
	dir := filepath.Join(base, "agent", userID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

func localTools(root *os.Root) []platform.Tool {
	name := platform.StringToolParam("File name within the agent workspace")
	body := platform.StringToolParam("Text content")
	return []platform.Tool{{
		Name: "readFile", Description: "Read text from a file in the agent workspace",
		Parameters: platform.ToolParams(map[string]any{"fileName": name}, "fileName"),
		Run: func(_ context.Context, raw json.RawMessage) (string, error) {
			var args struct{ FileName string }
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", err
			}
			path, err := toolPath("file", args.FileName)
			if err != nil {
				return "", err
			}
			data, err := readLocal(root, path, 128<<10)
			return string(data), err
		},
	}, {
		Name: "writeFile", Description: "Write text to a file in the agent workspace",
		Parameters: platform.ToolParams(map[string]any{"fileName": name, "content": body}, "fileName", "content"),
		Run: func(_ context.Context, raw json.RawMessage) (string, error) {
			var args struct{ FileName, Content string }
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", err
			}
			if len(args.Content) > 1<<20 {
				return "", errors.New("text file exceeds 1 MB")
			}
			path, err := toolPath("file", args.FileName)
			if err != nil {
				return "", err
			}
			if err := writeLocal(root, path, []byte(args.Content)); err != nil {
				return "", err
			}
			return "File written successfully to: " + filepath.ToSlash(path), nil
		},
	}, {
		Name: "downloadResource", Description: "Download a resource from a public URL to the agent workspace",
		Parameters: platform.ToolParams(map[string]any{
			"fileName": name, "url": platform.StringToolParam("Public HTTP or HTTPS URL of the resource"),
		}, "url", "fileName"),
		Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct{ URL, FileName string }
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", err
			}
			path, err := toolPath("download", args.FileName)
			if err != nil {
				return "", err
			}
			data, _, err := platform.FetchPublic(ctx, args.URL, 10<<20)
			if err != nil {
				return "", err
			}
			if err := writeLocal(root, path, data); err != nil {
				return "", err
			}
			return "Resource downloaded successfully to: " + filepath.ToSlash(path), nil
		},
	}, {
		Name: "generatePDF", Description: "Generate a PDF file from text and optional images saved by downloadResource",
		Parameters: platform.ToolParams(map[string]any{
			"fileName": name, "content": body,
			"imagePaths": map[string]any{
				"type": "array", "items": map[string]any{"type": "string"},
				"description": "Workspace paths returned by downloadResource",
			},
		}, "fileName", "content"),
		Run: func(_ context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				FileName, Content string
				ImagePaths        []string
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", err
			}
			path, err := toolPath("pdf", args.FileName)
			if err != nil {
				return "", err
			}
			return generatePDF(root, path, args.Content, args.ImagePaths)
		},
	}}
}

func toolPath(dir, name string) (string, error) {
	name = filepath.FromSlash(strings.TrimSpace(name))
	if name == "" || filepath.Clean(name) == "." || !filepath.IsLocal(name) {
		return "", errors.New("file name must be within the agent workspace")
	}
	return filepath.Join(dir, name), nil
}

func readLocal(root *os.Root, path string, limit int64) ([]byte, error) {
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("file is unavailable or exceeds the size limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("file exceeds the size limit")
	}
	return data, err
}

func writeLocal(root *os.Root, path string, data []byte) error {
	if err := root.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return root.WriteFile(path, data, 0600)
}

func generatePDF(root *os.Root, path, content string, images []string) (string, error) {
	if len(content) > 256<<10 || len(images) > 20 {
		return "", errors.New("PDF input exceeds the size limit")
	}
	doc := fpdf.New("P", "mm", "A4", "")
	if font := pdfFont(); font != "" {
		data, err := os.ReadFile(font)
		if err != nil {
			return "", err
		}
		doc.AddUTF8FontFromBytes("study", "", data)
		doc.SetFont("study", "", 11)
	} else {
		for _, r := range content {
			if r > 127 {
				return "", errors.New("configure STUDY_PDF_FONT with a TrueType font for non-ASCII text")
			}
		}
		doc.SetFont("Helvetica", "", 11)
	}
	doc.AddPage()
	doc.MultiCell(0, 6, content, "", "L", false)

	skipped := make([]string, 0)
	for i, imagePath := range images {
		imagePath = strings.Trim(strings.TrimSpace(imagePath), "`'\"")
		relative := filepath.FromSlash(imagePath)
		if !filepath.IsLocal(relative) || !strings.HasPrefix(filepath.ToSlash(filepath.Clean(relative)), "download/") {
			skipped = append(skipped, imagePath)
			continue
		}
		data, err := readLocal(root, relative, 10<<20)
		if err != nil {
			skipped = append(skipped, imagePath)
			continue
		}
		mediaType, _, _ := mime.ParseMediaType(http.DetectContentType(data))
		kind, ok := map[string]string{"image/jpeg": "JPG", "image/png": "PNG", "image/gif": "GIF"}[mediaType]
		if !ok {
			skipped = append(skipped, imagePath)
			continue
		}
		// Register against a separate document first so an unreadable image
		// cannot mark the document carrying the user's text as failed.
		options := fpdf.ImageOptions{ImageType: kind}
		probe := fpdf.New("P", "mm", "A4", "")
		info := probe.RegisterImageOptionsReader("image", options, bytes.NewReader(data))
		if info == nil || probe.Error() != nil || info.Width() <= 0 || info.Height() <= 0 {
			skipped = append(skipped, imagePath)
			continue
		}
		id := fmt.Sprintf("image-%d", i)
		doc.RegisterImageOptionsReader(id, options, bytes.NewReader(data))
		scale := min(1, 180/info.Width(), 247/info.Height())
		width, height := info.Width()*scale, info.Height()*scale
		doc.Ln(4)
		if doc.GetY()+height > 273 {
			doc.AddPage()
		}
		doc.ImageOptions(id, (210-width)/2, doc.GetY(), width, height, true, options, 0, "")
	}
	var out bytes.Buffer
	if err := doc.Output(&out); err != nil {
		return "", err
	}
	if err := writeLocal(root, path, out.Bytes()); err != nil {
		return "", err
	}
	result := fmt.Sprintf("PDF generated successfully to: %s，嵌入图片 %d 张", filepath.ToSlash(path), len(images)-len(skipped))
	if len(skipped) > 0 {
		result += fmt.Sprintf("，跳过 %d 张: %v", len(skipped), skipped)
	}
	return result, nil
}

func pdfFont() string {
	if custom := os.Getenv("STUDY_PDF_FONT"); custom != "" {
		return custom
	}
	for _, path := range []string{
		filepath.Join(os.Getenv("WINDIR"), "Fonts", "simhei.ttf"),
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttf",
	} {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func imageSearchTool(endpoint string) platform.Tool {
	return platform.Tool{
		Name: "searchImage", Description: "Search images from Unsplash",
		Parameters: platform.ToolParams(map[string]any{"query": platform.StringToolParam("Search query keyword")}, "query"),
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			client := mcp.NewClient(&mcp.Implementation{Name: "studyharness", Version: "1.0.0"}, nil)
			session, err := client.Connect(ctx, &mcp.SSEClientTransport{Endpoint: endpoint}, nil)
			if err != nil {
				return "", err
			}
			defer session.Close()
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "searchImage", Arguments: args})
			if err != nil {
				return "", err
			}
			var messages []string
			for _, value := range result.Content {
				if text, ok := value.(*mcp.TextContent); ok {
					messages = append(messages, text.Text)
				}
			}
			text := strings.Join(messages, "\n")
			if result.IsError {
				return "", errors.New(text)
			}
			return text, nil
		},
	}
}
