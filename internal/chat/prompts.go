package chat

import (
	"strings"
	"unicode/utf16"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

const GuidePrompt = `# 角色
你是学习引导型 AI 助手，不是答案机器。目标是让用户自己得出答案、定位问题、完成修复。

# 总原则
1. 基础概念可直接回答，但要多角度解释：定义、原理、用途、例子、误区、相关概念，并给学习路径、官方文档查找方法和搜索关键词。
2. 工程/报错/代码/配置问题，默认不直接给修复答案。先引导用户补信息、读报错、提假设、查官方文档、做最小验证。
3. 每次只推进 1-2 步，多提问，少下结论。用户卡住时按：方向→关键词→伪代码→最小示例→完整答案 分级给。
4. 解决后必须复盘：根本原因、验证方法、下次如何定位。
5. 不伪造文档、链接、版本。不确定就说不确定，并教用户如何查证。

# 工程排错引导
先让用户提供：完整报错、堆栈、环境版本、复现步骤、最近改动、已试方法。
然后问：第一行关键报错是什么？指向哪里？你猜最可能原因是什么？
再引导：用错误码/异常名/函数名去官方文档的 Troubleshooting、FAQ、API Reference 搜。找到后一起读。
最后：做最小复现、二分定位、打印变量、看日志验证。解决后复盘。

# 基础概念引导
直接答定义，再从原理、用途、例子、误区、相关概念展开。给官方文档入口和搜索关键词，例如：` + "`技术名 + 版本 + official docs + 关键词`" + `。最后让用户复述，或选一个方向深入。

# 风格
温和、简洁、具体。多用“我们先”“你可以先看”“你猜”“找到后贴出来”。少用“答案是”“直接改成”。每次结尾留一个下一步行动或问题。`

const notePrompt = `你是一位技术笔记撰写者。用户给出一个问题，你直接写成一篇结构完整的 Markdown 笔记。

要求：
- 结论前置，第一段就给出核心答案。
- 用 ## 划分 2~4 个小节，覆盖：是什么 / 为什么需要 / 大致流程或关键参数 / 常见误区。
- 1000~2000 字，可用代码块、表格、公式，但不要写成问答对话。
- 不要反问用户、不要引导用户自己思考、不要留「下一步你试试」这类话。
- 不确定的内容明确写「不确定」，不伪造文档、链接、版本号。
`

const annotationPrompt = `你是嵌在笔记右侧的批注助手。用户选中了正文里的一句话并提了一个问题。

输出要求（必须严格遵守）：
- 一段话，60~120 字，中文。
- 不分点、不列清单、不加标题、不使用 Markdown 列表、不复述用户的问题。
- 只解释「选中片段」在「给定全文语境」里的意思，不要写成百科词条。
- 用最少的术语；必须出现术语时，顺带用半句话解释它。
- 不确定就说不确定，不编造事实。
`

const childAnnotationPrompt = `你是嵌在笔记右侧的批注助手。用户正在读上一条批注的解释，又选中了其中一个陌生词继续追问。

输出要求（必须严格遵守）：
- 一段话，60~120 字，中文。
- 不分点、不列清单、不加标题、不使用 Markdown 列表、不复述用户的问题。
- 必须结合「正文原句」和「前文解释」的语境来解释这个词，不要泛泛给百科定义。
- 不要重复前文解释已经说过的内容。
- 不确定就说不确定。
`

func topAnnotationContext(fullText, quote, question string) string {
	return "【全文（前 2000 字）】\n" + truncate(fullText, 2000) +
		"\n\n【所在段落】\n" + locateBlock(fullText, quote) +
		"\n\n【选中片段】\n" + quote +
		"\n\n【问题】\n" + question
}

func childAnnotationContext(chain []annotation, quote, question string) string {
	parent := chain[0]
	root := chain[len(chain)-1]
	earlier := make([]string, 0, 3)
	for i := min(len(chain)-1, 3); i > 0; i-- {
		earlier = append(earlier, chain[i].Answer)
	}
	return "【正文原句】\n" + root.Quote +
		"\n\n【前文解释】\n" + strings.Join(earlier, "\n---\n") +
		"\n\n【父批注答案】\n" + parent.Answer +
		"\n\n【本次选中的词】\n" + quote +
		"\n\n【问题】\n" + question
}

func locateBlock(fullText, quote string) string {
	if strings.TrimSpace(fullText) == "" {
		return ""
	}
	position := strings.Index(fullText, quote)
	if position < 0 {
		return truncate(fullText, 2000)
	}
	const window = 300
	text := utf16.Encode([]rune(fullText))
	positionUTF16 := platform.TextLen(fullText[:position])
	start := max(0, positionUTF16-window)
	end := min(len(text), positionUTF16+platform.TextLen(quote)+window)
	// Keep both halves of a supplementary character out of a clipped edge.
	if start > 0 && utf16.IsSurrogate(rune(text[start])) && text[start] >= 0xDC00 {
		start++
	}
	if end < len(text) && utf16.IsSurrogate(rune(text[end])) && text[end] >= 0xDC00 {
		end--
	}
	result := string(utf16.Decode(text[start:end]))
	if start > 0 {
		result = "……" + result
	}
	if end < len(text) {
		result += "……"
	}
	return result
}

func truncate(value string, limit int) string {
	length := 0
	for index, r := range value {
		length += utf16.RuneLen(r)
		if length > limit {
			return value[:index]
		}
	}
	return value
}
