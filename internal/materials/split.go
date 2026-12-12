package materials

import (
	"fmt"
	"strings"
	"unicode"
)

const (
	minSectionChars = 8000
	maxSectionChars = 12000
	minTailChars    = 2000
	maxSections     = 30
	maxTitleChars   = 100
	sentenceMarks   = "。！？；.!?;\n"
)

type section struct {
	title   string
	content string
}

func splitDocument(title, text string) ([]section, error) {
	sections := packSections(documentUnits(text))
	switch {
	case len(sections) == 0:
		return nil, fmt.Errorf("content 不能为空")
	case len(sections) > maxSections:
		return nil, fmt.Errorf("文档切分后超过 %d 章（当前 %d 章），请拆分后分次上传", maxSections, len(sections))
	case len(sections) == 1:
		sections[0].title = truncate(strings.TrimSpace(title), maxTitleChars)
	default:
		for i := range sections {
			if sections[i].title == "" {
				first, _, _ := strings.Cut(sections[i].content, "\n")
				probe := truncate(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(first), "#")), 30)
				if textLength(probe) < 10 {
					probe = fmt.Sprintf("第 %d 部分", i+1)
				}
				sections[i].title = probe
			}
			sections[i].title = truncate(strings.TrimSpace(sections[i].title), maxTitleChars)
		}
	}
	return sections, nil
}

func documentUnits(text string) []section {
	lines := normalizedLines(text)
	byHeading := hasHeading(lines, 2)
	var units []section
	var body strings.Builder
	var parent, title string
	block := ""
	flush := func() {
		content := strings.TrimSpace(body.String())
		body.Reset()
		if content != "" {
			units = append(units, cutUnit(title, content)...)
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		previous := block
		block = markdownBlock(block, trimmed)
		if byHeading && previous == "" && block == "" {
			if level := headingLevel(trimmed, 2); level > 0 {
				flush()
				name := strings.TrimSpace(trimmed[level:])
				title = name
				if level == 1 {
					parent = name
				} else if parent != "" {
					title = parent + " · " + name
				}
			}
		}
		body.WriteString(line)
		body.WriteByte('\n')
		if !byHeading && block == "" && trimmed == "" {
			flush()
		}
	}
	flush()
	return units
}

func normalizedLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n")
}

func hasHeading(lines []string, maxLevel int) bool {
	block := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		previous := block
		block = markdownBlock(block, trimmed)
		if previous == "" && block == "" && headingLevel(trimmed, maxLevel) > 0 {
			return true
		}
	}
	return false
}

// 保留代码块和独立公式内部的空行，避免分章时拆开 Markdown 的定界符。
func markdownBlock(open, line string) string {
	if open != "" {
		if open == "$$" || open == `\]` {
			if strings.HasSuffix(line, open) {
				return ""
			}
		} else if strings.HasPrefix(line, open) && strings.Trim(line, open[:1]) == "" {
			return ""
		}
		return open
	}
	for _, mark := range []string{"`", "~"} {
		count := len(line) - len(strings.TrimLeft(line, mark))
		if count >= 3 {
			return line[:count]
		}
	}
	if strings.HasPrefix(line, "$$") && !strings.HasSuffix(line[2:], "$$") {
		return "$$"
	}
	if strings.HasPrefix(line, `\[`) && !strings.HasSuffix(line[2:], `\]`) {
		return `\]`
	}
	return ""
}

func headingLevel(line string, maxLevel int) int {
	level := len(line) - len(strings.TrimLeft(line, "#"))
	if level == 0 || level > maxLevel || level == len(line) || (line[level] != ' ' && line[level] != '\t') {
		return 0
	}
	return level
}

func cutUnit(title, content string) []section {
	var cuts []section
	rest := []rune(content)
	length := textLength(content)
	for length > maxSectionChars {
		pieces := (length + maxSectionChars - 1) / maxSectionChars
		target := length / pieces
		limit := runeLimit(rest, target)
		cut := lastSentenceEnd(rest[:limit], runeLimit(rest[:limit], target/2))
		if cut == -1 {
			cut = limit
		}
		cuts = append(cuts, section{title, strings.TrimSpace(string(rest[:cut]))})
		length -= runeLength(rest[:cut])
		rest = rest[cut:]
		for len(rest) > 0 && unicode.IsSpace(rest[0]) {
			length -= utf16Width(rest[0])
			rest = rest[1:]
		}
	}
	if tail := strings.TrimSpace(string(rest)); tail != "" {
		cuts = append(cuts, section{title, tail})
	}
	if title != "" && len(cuts) > 1 {
		for i := range cuts {
			cuts[i].title = fmt.Sprintf("%s（%d）", title, i+1)
		}
	}
	return cuts
}

func lastSentenceEnd(text []rune, floor int) int {
	for i := len(text) - 1; i >= floor; i-- {
		if strings.ContainsRune(sentenceMarks, text[i]) {
			return i + 1
		}
	}
	return -1
}

func packSections(units []section) []section {
	var packed []section
	var body strings.Builder
	var title string
	length := 0
	for _, unit := range units {
		unitLength := textLength(unit.content)
		if length > 0 && (length+2+unitLength > maxSectionChars || length >= minSectionChars) {
			packed = append(packed, section{title, body.String()})
			body.Reset()
			title = ""
			length = 0
		}
		if title == "" {
			title = unit.title
		}
		if length > 0 {
			body.WriteString("\n\n")
			length += 2
		}
		body.WriteString(unit.content)
		length += unitLength
	}
	if length > 0 {
		packed = append(packed, section{title, body.String()})
	}
	if len(packed) > 1 {
		last, previous := packed[len(packed)-1], &packed[len(packed)-2]
		if tailLength := textLength(last.content); tailLength < minTailChars && textLength(previous.content)+2+tailLength <= maxSectionChars {
			previous.content += "\n\n" + last.content
			packed = packed[:len(packed)-1]
		}
	}
	return packed
}

// Java 按 UTF-16 单元计算文字上限。Go 沿用这个口径，在字符边界裁剪，
// 让同一份含 emoji 等补充字符的资料在两端得到一致的长度判定。
func textLength(text string) int {
	length := 0
	for _, char := range text {
		length += utf16Width(char)
	}
	return length
}

func runeLength(text []rune) int {
	length := 0
	for _, char := range text {
		length += utf16Width(char)
	}
	return length
}

func utf16Width(char rune) int {
	if char > '\uffff' {
		return 2
	}
	return 1
}

func runeLimit(text []rune, budget int) int {
	for i, char := range text {
		budget -= utf16Width(char)
		if budget < 0 {
			return i
		}
	}
	return len(text)
}

func truncate(text string, limit int) string {
	for offset, char := range text {
		limit -= utf16Width(char)
		if limit < 0 {
			return text[:offset]
		}
	}
	return text
}
