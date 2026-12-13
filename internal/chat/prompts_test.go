package chat

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/LCZcoding/StudyHarness-go/internal/materials"
)

func BenchmarkLongAnnotation(b *testing.B) {
	text := strings.Repeat("中文😀", 50000) + "目标" + strings.Repeat("上下文", 500)
	b.ReportAllocs()
	for b.Loop() {
		topAnnotationContext(text, "目标", "什么意思？")
	}
}

func TestTopAnnotationContext(t *testing.T) {
	prefix := strings.Repeat("中", 1900)
	overlap := prefix + "目标" + strings.Repeat("文", 300)
	for _, tc := range []struct{ name, text, want string }{
		{"contained", "这是目标所在的段落", "这是目标所在的段落"},
		{"overlap", overlap + "尾部", overlap},
		{"missing", prefix + strings.Repeat("文", 101), prefix + strings.Repeat("文", 100)},
		{"distant", strings.Repeat("甲", 3000) + "目标尾部", strings.Repeat("甲", 2000) + "\n\n【选区附近】\n" + strings.Repeat("甲", 300) + "目标尾部"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := topAnnotationContext(tc.text, "目标", "为什么？")
			want := "【正文开头】\n" + tc.want + "\n\n【选中片段】\n目标\n\n【问题】\n为什么？"
			if got != want {
				t.Errorf("unexpected context: got %d bytes, want %d", len(got), len(want))
			}
		})
	}
}

func TestAnnotationWindowSurrogateBoundary(t *testing.T) {
	for _, n := range []int{298, 299} {
		side := strings.Repeat("文", n)
		text := "😀" + side + "目标" + side + "😀"
		start, end := annotationWindow(text, strings.Index(text, "目标"), len("目标"))
		want := text
		if n == 299 {
			want = side + "目标" + side
		}
		if got := text[start:end]; !utf8.ValidString(got) || got != want {
			t.Errorf("invalid window for %d units", n)
		}
	}
}

func TestRAGPromptDistinctSources(t *testing.T) {
	sources := []materials.Source{{Content: "材料甲"}, {Content: "材料乙"}, {Content: "材料甲"}, {Content: "材料乙补充"}}
	got := ragPrompt("提问", sources)
	if !strings.Contains(got, "\n材料甲\n材料乙\n材料乙补充\n") || strings.Count(got, "材料甲") != 1 {
		t.Fatal(got)
	}
}
