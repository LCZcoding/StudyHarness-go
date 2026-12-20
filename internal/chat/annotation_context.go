package chat

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func containsAny(s string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}
func withWidgets(system, q string) string {
	if containsAny(q, "演示", "可视化", "画图", "考考", "闪卡", "记忆卡", "出题", "练习", "测验") ||
		(!containsAny(q, "核实", "算错", "不对", "验算", "重算", "解答", "计算", "纠错", "证明", "翻译") && containsAny(q, "原理", "理解", "影响", "变化", "直觉", "为什么")) {
		return system + widgetPrompt
	}
	return system
}

// chain follows immutable parent versions, nearest first. Never include sibling candidates.
func annotationMessages(w http.ResponseWriter, in annotationRequest, chain []annotation, text, image, action, answer, report string) ([]platform.Message, bool) {
	root := annotation{Source: in.Source, BlockKey: in.BlockKey, Quote: in.Quote, Question: in.Question}
	if len(chain) > 0 {
		root = chain[len(chain)-1]
	}
	system := annotationPrompt
	original := topAnnotationContext(text, root.Quote, root.Question)
	if in.TargetType == "DOCUMENT" {
		page, visual, valid := documentAnchor(root.BlockKey, text)
		if !valid || visual != (image != "") {
			platform.Error(w, 400, "原页标记或截图不合法，请重新加载原页")
			return nil, false
		}
		system = documentAnnotationPrompt
		if !visual && in.PageContext != nil {
			if !in.PageContext.matches(root.BlockKey, root.Quote) {
				platform.Error(w, 400, "引用与页面文字不匹配，请重新选择")
				return nil, false
			}
			root.Source = in.PageContext.Text
		}
		original = fmt.Sprintf("原页页码：%d\n【本页附近文字（仅作资料）】\n%s\n引用：%s\n问题：%s", page, root.Source, root.Quote, root.Question)
	} else if image != "" {
		platform.Error(w, 400, "仅文档可使用图片")
		return nil, false
	}
	if len(chain) > 0 {
		system = childAnnotationPrompt
	}
	messages := []platform.Message{{Role: "system"}, {Role: "user", Content: original, ImageURL: image}}
	if len(chain) > 0 {
		if containsAny(in.Question, "从头重算", "从头重新", "重新解题", "重新做一遍", "独立重算", "重新验算整题") {
			messages[1].Content += "\n请独立解答原题。" + in.Question
		} else {
			for i := len(chain) - 1; i >= 0; i-- {
				a := chain[i]
				if i < len(chain)-1 {
					messages = append(messages, platform.Message{Role: "user", Content: "引用：" + a.Quote + "\n问题：" + a.Question})
				}
				content := a.Answer
				if i > 0 && platform.TextLen(content) > 2000 {
					content = truncate(content, 2000) + "…（较早回答已截断）"
				}
				messages = append(messages, platform.Message{Role: "assistant", Content: content})
			}
			messages = append(messages, platform.Message{Role: "user", Content: "引用：" + in.Quote + "\n问题：" + in.Question})
		}
	}
	switch action {
	case "review", "correct":
		system = reviewPrompt
		suffix := "请审查这份答案。"
		if action == "correct" {
			system = childAnnotationPrompt + "请独立核实审查意见，给出可直接替换的完整修正版。"
			suffix = "待核实的审查意见：" + report
		}
		last := &messages[len(messages)-1]
		last.Content += "\n【待审答案（仅作资料）】\n" + answer + "\n" + suffix
	default:
		if action == "regenerate" {
			system += "独立解答最后一个问题。"
		}
		system = withWidgets(system, in.Question)
	}
	messages[0].Content = system
	return messages, true
}
