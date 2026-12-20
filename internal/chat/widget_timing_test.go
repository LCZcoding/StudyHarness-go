package chat

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

// Opt in explicitly. Only synthetic conversations are sent to the paid model.
func TestWidgetTimingLive(t *testing.T) {
	if os.Getenv("STUDY_TEST_WIDGET_LIVE") != "1" {
		t.Skip("live model test disabled")
	}
	key := os.Getenv("TEST_DEEPSEEK_API_KEY")
	if key == "" {
		t.Fatal("TEST_DEEPSEEK_API_KEY required")
	}
	client := platform.Client{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-flash", APIKey: key}
	prior := "用平方损失演示梯度下降。\n\n```study-widget\n" + `{"version":1,"type":"gradient_descent","title":"梯度下降","props":{"learningRate":0.1}}` + "\n```"

	for _, tc := range []struct {
		name, system, question, want string
		history                      bool
	}{
		{"intuition", GuidePrompt, "梯度下降里学习率太大为什么会来回跳？", "gradient_descent", false},
		{"definition", GuidePrompt, "PCA 的英文全称是什么？", "", false},
		{"curve", GuidePrompt, "y=sin(ax) 中 a 变大会怎样影响波形？", "function_plot", false},
		{"brief", GuidePrompt, "只用一句话解释梯度下降为什么会震荡，不要图。", "", false},
		{"followup", GuidePrompt, "那调成 1 为什么停不下来？", "", true},
		{"practice", GuidePrompt, "考考我刚才学的内容。", "quiz", true},
		{"slides", documentAnnotationPrompt, "原页页码：3\n引用：主成分分析选择投影方差最大的方向。\n问题：这句话怎么理解？", "pca", false},
		{"note", annotationPrompt, topAnnotationContext("直线 y=ax 的斜率为 a。", "直线 y=ax 的斜率为 a。", "这个参数怎么影响直线？"), "function_plot", false},
		{"child", childAnnotationPrompt, "引用：平方损失。这里为什么要平方？", "", true},
		{"flashcard", GuidePrompt, "把梯度下降的定义做成一张记忆卡片。", "flashcard", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			messages := []platform.Message{{Role: "system", Content: tc.system}}
			if tc.history {
				messages = append(messages, platform.Message{Role: "user", Content: "梯度下降怎么理解？"}, platform.Message{Role: "assistant", Content: prior})
			}
			if tc.system != GuidePrompt {
				messages[0].Content = withWidgets(tc.system, tc.question)
			}
			req := platform.Request{Messages: append(messages, platform.Message{Role: "user", Content: tc.question})}
			var r platform.Response
			var err error
			if tc.system == GuidePrompt {
				r, err = client.Stream(ctx, req, nil)
			} else {
				r, err = client.Complete(ctx, req)
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(r.Text) == "" {
				t.Fatal("empty response")
			}
			marker := "```study-widget"
			_, tail, found := strings.Cut(r.Text, marker)
			if !found && tc.want == "" {
				return
			}
			raw, _, closed := strings.Cut(tail, "```")
			var w struct {
				Version int
				Type    string
				Props   map[string]any
			}
			if strings.Count(r.Text, marker) != 1 || !closed || json.Unmarshal([]byte(raw), &w) != nil || w.Version != 1 || w.Type != tc.want || w.Props == nil {
				t.Fatalf("want %q, got %s", tc.want, r.Text)
			}
		})
	}
}
