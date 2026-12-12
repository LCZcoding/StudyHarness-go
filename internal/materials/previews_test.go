package materials

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSlidePreviewWithLibreOffice(t *testing.T) {
	command := os.Getenv("STUDY_TEST_SOFFICE")
	if command == "" {
		var err error
		command, err = exec.LookPath("soffice")
		if err != nil {
			t.Skip("LibreOffice Impress is not installed")
		}
	}
	preview := newDocumentPreviews(t.TempDir(), command)
	for _, format := range []string{"PPT", "PPTX"} {
		t.Run(format, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "sample-slides."+strings.ToLower(format)))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			rendered, err := preview.convert(ctx, format, raw)
			if err != nil {
				t.Fatal(err)
			}
			_, pages, err := openPDF(bytes.NewReader(rendered), int64(len(rendered)))
			if err != nil || pages != 2 {
				t.Fatalf("converted pages = %d; error %v", pages, err)
			}
			for i, marker := range []string{"ALGEBRA", "ENDMARK"} {
				text, err := pdfPageText(rendered, i+1)
				if err != nil || !strings.Contains(text, marker) {
					t.Fatalf("page %d text = %q; error %v", i+1, text, err)
				}
			}
		})
	}
}
