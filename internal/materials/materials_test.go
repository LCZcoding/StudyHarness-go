package materials

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitDocumentUsesUTF16AndKeepsFenceHeadings(t *testing.T) {
	material := "# 并发\r\n" + strings.Repeat("原理🙂。", 2050) + "\r\n## 调度\r\n" +
		"```sh\r\n# 这是注释\r\n```\r\n" + strings.Repeat("参数。", 2000)
	parts, err := splitDocument("讲义", material)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 2 || parts[0].title != "并发" || parts[1].title != "并发 · 调度" {
		t.Fatalf("wrong section boundaries or titles: %d sections", len(parts))
	}
	if !strings.Contains(parts[1].content, "```sh\n# 这是注释\n```") {
		t.Fatal("code fence was altered")
	}
	parts, err = splitDocument("Emoji", strings.Repeat("🙂", 12001))
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 3 {
		t.Fatalf("expected three sections, got %d", len(parts))
	}
	for _, part := range parts {
		if textLength(part.content) > maxSectionChars || !utf8.ValidString(part.content) || strings.ContainsRune(part.content, utf8.RuneError) {
			t.Fatal("split exceeded section limit or split a Unicode character")
		}
	}
}

func TestEmbeddingChunksKeepHeadingPathsAndOverlap(t *testing.T) {
	text := strings.Repeat("abcdefg。", 380)
	chunks := embeddingChunks("并发 · 调度", "## 调度\n### 示例\n简短片段\n### 正文\n"+text)
	if len(chunks) < 4 || chunks[0].title != "并发 · 调度 + 示例" || chunks[1].title != "并发 · 调度 · 正文" {
		t.Fatalf("wrong embedding chunk count or heading path: %d", len(chunks))
	}
	for _, chunk := range chunks {
		if textLength(chunk.text) > maxChunkChars {
			t.Fatal("embedding text exceeds its limit")
		}
	}
	first, second := []rune(chunks[1].text), []rune(chunks[2].text)
	if !strings.HasPrefix(string(second), string(first[len(first)-chunkOverlapChars:])) {
		t.Fatal("adjacent chunks lost their overlap")
	}
}

func TestExtractDocumentPDFReadsMultipleStreamsAndLines(t *testing.T) {
	first := strings.Repeat("A study section with plain text. ", 4)
	second := "A second line."
	third := "Some text in a separate stream."
	stream := func(operators string) string {
		return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(operators)+1, operators)
	}
	data := makePDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 6 0 R >> >> /Contents [4 0 R 5 0 R] >>",
		stream(fmt.Sprintf("BT /F1 12 Tf 36 750 Td (%s) Tj 0 -18 Td (%s) Tj ET", first, second)),
		stream(fmt.Sprintf("BT /F1 12 Tf 36 714 Td (%s) Tj ET", third)),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	})
	text, err := extractDocument(context.Background(), "notes.PDF", data)
	if err != nil {
		t.Fatal(err)
	}
	if want := first + "\n" + second + "\n" + third + "\n"; text != want {
		t.Fatalf("extracted text = %q, want %q", text, want)
	}
	if _, err := extractDocument(context.Background(), "corrupt.pdf", []byte("%PDF-1.4\n")); err != errPDF {
		t.Fatalf("unexpected error for malformed PDF: %v", err)
	}
}

func makePDF(objects []string) []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	xrefs := []string{"0000000000 65535 f \n"}
	for i, body := range objects {
		xrefs = append(xrefs, fmt.Sprintf("%010d 00000 n \n", b.Len()))
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xrefOffset := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n%s", len(xrefs), strings.Join(xrefs, ""))
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(xrefs), xrefOffset)
	return []byte(b.String())
}
