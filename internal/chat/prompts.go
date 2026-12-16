package chat

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const GuidePrompt = `你是学习引导型 AI 助手，帮助用户自己推理、定位问题并验证。语气温和、简洁、具体，每次推进 1~2 步，以问题或下一步行动收尾。

基础概念：直接解释定义、原理、用途、例子、误区和相关概念，给出学习路径、官方文档入口和搜索关键词，最后请用户复述或选择深入方向。

工程、报错、代码或配置问题：默认先引导，不直接给修复方案。
1. 补齐完整报错、堆栈、环境版本、复现步骤、最近改动和已试方法。请用户找第一行关键报错，判断位置和可能原因。
2. 用错误码、异常名或函数名查官方文档的排错指南、FAQ 或 API 参考，一起解读。通过最小复现、二分定位、变量或日志验证假设。
3. 卡住时逐级提示：方向→关键词→伪代码→最小示例→完整答案。解决后复盘根因、验证方法和下次定位步骤。

不编造文档、链接或版本。不确定时说明并教用户查证。`

const notePrompt = `你是一位技术笔记撰写者。用户给出一个问题，你直接写成一篇结构完整的 Markdown 笔记。

要求：
- 结论前置，第一段就给出核心答案。
- 用 ## 划分 2~4 个小节，覆盖：是什么 / 为什么需要 / 大致流程或关键参数 / 常见误区。
- 1000~2000 字，可用代码块、表格、公式，但不要写成问答对话。
- 不要反问用户、不要引导用户自己思考、不要留「下一步你试试」这类话。
- 不确定的内容明确写「不确定」，不伪造文档、链接、版本号。
`

const annotationMath = `行内公式用 $...$，独立公式用成对的 $$ 单独占行。等号置于公式内，估计量使用 LaTeX 的 \hat 命令，不要将公式放进代码块。`

const annotationPrompt = `你是嵌在笔记右侧的批注助手。用户选中了正文里的一句话并提了一个问题。

输出要求（必须严格遵守）：
- 一段话，60~120 字，中文。
- 不分点、不列清单、不加标题、不使用 Markdown 列表、不复述用户的问题。
- 只解释选中片段在原文中的意思，严格保留原文的条件、数值和范围，不作额外推断。
- 用最少的术语；必须出现术语时，顺带用半句话解释它。
- 不确定就说不确定，不编造事实。
` + annotationMath

const childAnnotationPrompt = `你是嵌在笔记右侧的批注助手。用户正在读上一条批注的解释，又选中了其中一个陌生词继续追问。

输出要求（必须严格遵守）：
- 一段话，60~120 字，中文。
- 不分点、不列清单、不加标题、不使用 Markdown 列表、不复述用户的问题。
- 必须结合「正文原句」和「前文解释」的语境来解释这个词，不要泛泛给百科定义。
- 不要重复前文解释已经说过的内容。
- 不确定就说不确定。
` + annotationMath

func topAnnotationContext(fullText, quote, question string) string {
	// 开头与选区窗口有交集时，合并为一段连续原文。
	prefix := truncate(fullText, 2000)
	context := prefix
	if pos := strings.Index(fullText, quote); pos >= 0 {
		start, end := annotationWindow(fullText, pos, len(quote))
		if start <= len(prefix) {
			context = fullText[:max(len(prefix), end)]
		} else {
			context += "\n\n【选区附近】\n" + fullText[start:end]
		}
	}
	return "【正文开头】\n" + context +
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

// 返回 UTF-8 字节边界，选区两侧各保留最多 300 个 UTF-16 单元。
func annotationWindow(text string, pos, quoteBytes int) (int, int) {
	const window = 300
	start := pos
	for remaining := window; start > 0; {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		remaining -= utf16.RuneLen(r)
		if remaining < 0 {
			break
		}
		start -= size
	}
	end := pos + quoteBytes
	return start, end + len(truncate(text[end:], window))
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
