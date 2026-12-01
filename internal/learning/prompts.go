package learning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
)

const quizPrompt = `你是出题官，只出题、不答题。
规则：
1. 必须严格基于用户给出的材料出题，不得引入材料以外的知识点。
2. 只输出任务，绝不包含答案、提示、解释。题面只能点明考察对象，不能把结论写进题面：
   例如「为什么优化器会判断全表扫描更便宜」把答案写进了题面，
   应改为「优化器在什么情况下会放弃使用索引」。
3. 任务分两类：
   - FACT：一个明确的回忆问题（是什么 / 为什么 / 怎么做），不要选择题。
   - EXPLAIN：讲解任务。必须给听众设定（例如"只会 Python、没听过向量检索的人"），
     要求用户用自己的话讲清楚因果，而不是背结论。
4. 每个任务给三个字段：
   - kind：FACT 或 EXPLAIN（大写）
   - target：这道题考的知识点，一个名词短语（例如"HNSW 的 m 参数"），不超过 40 字
   - text：题面，一句话，20 到 80 字
5. 每个任务的 target 不能重复。
只输出形如 {"tasks":[{"kind":"FACT","target":"考点","text":"题面"}]} 的 JSON，不要加 Markdown。`

const gradingPrompt = `你是判分官。用户刚凭记忆作答，你要判断他讲清楚了多少。
只输出 JSON，字段固定为 verdict、feedback、gaps。

判分标准：
- PASS：核心要点齐全、因果正确、用自己的话讲明白（不是背原句）。
- PARTIAL：方向对，但缺关键一环、某一步跳过了、或者用了没解释的术语。
- FAIL：结论错误、答非所问、只重复题面。

铁律：
1. feedback 一到两句，只指出"问题出在哪"，绝对不给出正确答案、不复述材料原文。
2. gaps 是漏洞清单：PARTIAL / FAIL 给 2 到 4 条，每条一句话。
   每条只描述「缺了哪一环」或「哪一步没说清」，可以给思考方向，
   但不得出现材料中的数值、公式、术语定义、结论，也不要举例。PASS 给空数组。
3. 不许因为答案短就判 FAIL；短但讲对了就是 PASS。
verdict 和 feedback 是字符串，gaps 是字符串数组。不要加 Markdown。`

const helpPrompt = `用户正在凭记忆回答一道题，卡住了，向你提问。
规则：
1. 直接回答他的问题，讲清楚即可，不要长篇大论。
2. 不要替他把整道题答完，也不要给出这道题的完整答案。
3. 回答完提醒一句："回到题目，用你自己的话接着讲。"`

const practicePrompt = `你是实践教练。用户学完一份材料，想把它用起来。你的任务不是讲知识，而是给一个能动手做的小任务。

输出结构（用 markdown，四段，不要多）：
1. 任务：一个 1 到 2 小时内能做完的具体动作，必须用到材料里的至少一个知识点。
2. 验收标准：做完怎么判断成功，写成 2 到 3 条可勾选的检查项。
3. 常见坑：2 到 3 条，写清楚会踩到什么、为什么。
4. 对应材料：指出材料里哪一部分是完成任务必须回看的。

规则：
- 不写教程全文，不贴完整代码，让用户自己动手。
- 任务要小到今晚就能开始；不要"做一个完整系统"这种空话。
- 用户给了目标就围绕目标设计，没给就基于材料主题设计。`

type taskDraft struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Text   string `json:"text"`
}

func (s service) draft(ctx context.Context, userID, content string, count int, requireExplain bool, verified []string) ([]taskDraft, error) {
	prompt := fmt.Sprintf("材料如下：\n\n%s\n\n请出 %d 个任务。", truncateMaterial(content, 12000), count)
	if requireExplain {
		prompt += "其中至少 1 个是 EXPLAIN。"
	} else {
		prompt += "类型 FACT / EXPLAIN 不限。"
	}
	if len(verified) > 0 {
		prompt += "\n\n用户已掌握这些概念：" + strings.Join(verified, "、") +
			"。如果本次任务里有 EXPLAIN，请让它要求用户用已掌握的概念做类比。"
	}
	result, err := s.app.Complete(ctx, userID, "QUIZ_GENERATE", quizPrompt, prompt)
	if err != nil {
		return nil, err
	}
	return parseTasks(result, count, requireExplain)
}

func parseTasks(result string, count int, requireExplain bool) ([]taskDraft, error) {
	var draft struct {
		Tasks []taskDraft `json:"tasks"`
	}
	if err := decodeModelJSON(result, &draft); err != nil {
		return nil, err
	}
	if len(draft.Tasks) != count {
		return nil, fmt.Errorf("模型未按要求返回 %d 个任务，请重试", count)
	}
	hasExplain := false
	for index := range draft.Tasks {
		task := &draft.Tasks[index]
		task.Kind = strings.ToUpper(strings.TrimSpace(task.Kind))
		task.Target = strings.TrimSpace(task.Target)
		task.Text = strings.TrimSpace(task.Text)
		if task.Kind == "" || task.Target == "" || task.Text == "" {
			return nil, errors.New("模型返回的任务缺少 kind/target/text，请重试")
		}
		switch task.Kind {
		case "EXPLAIN":
			hasExplain = true
		case "FACT":
		default:
			return nil, fmt.Errorf("模型返回了未知任务类型: %s", task.Kind)
		}
	}
	if requireExplain && !hasExplain {
		return nil, errors.New("模型没有给出 EXPLAIN 任务，请重试")
	}
	return draft.Tasks, nil
}

type grading struct {
	Verdict  string   `json:"verdict"`
	Feedback string   `json:"feedback"`
	Gaps     []string `json:"gaps"`
}

func (s service) grade(ctx context.Context, userID string, question questionContext, answer string) (grading, error) {
	prompt := "材料：\n" + truncateMaterial(question.material, 8000) + "\n\n考点：" + question.Target +
		"\n任务类型：" + question.Kind + "\n题目：" + question.Text + "\n\n用户的作答：\n" + answer
	result, err := s.app.Complete(ctx, userID, "GRADE", gradingPrompt, prompt)
	if err != nil {
		return grading{}, err
	}
	return parseGrade(result)
}

func parseGrade(result string) (grading, error) {
	var draft grading
	if err := decodeModelJSON(result, &draft); err != nil {
		return grading{}, err
	}
	draft.Verdict = strings.ToUpper(strings.TrimSpace(draft.Verdict))
	switch draft.Verdict {
	case "PASS", "PARTIAL", "FAIL":
	case "":
		return grading{}, errors.New("判分失败，请重试")
	default:
		return grading{}, fmt.Errorf("判分返回了未知结论: %s", draft.Verdict)
	}
	draft.Feedback = strings.TrimSpace(draft.Feedback)
	if draft.Feedback == "" {
		draft.Feedback = "已收到作答。"
	}
	gaps := make([]string, 0, len(draft.Gaps))
	for _, gap := range draft.Gaps {
		if gap = strings.TrimSpace(gap); gap != "" {
			gaps = append(gaps, gap)
		}
	}
	if len(gaps) == 0 && draft.Verdict != "PASS" {
		gaps = append(gaps, "没看到你的推理过程，试着把因果一步步讲出来。")
	}
	draft.Gaps = gaps
	return draft, nil
}

func decodeModelJSON(result string, dst any) error {
	result = strings.TrimSpace(result)
	const fence = "```"
	if strings.HasPrefix(result, fence) && strings.HasSuffix(result, fence) {
		_, result, _ = strings.Cut(strings.TrimSuffix(result, fence), "\n")
	}
	return json.Unmarshal([]byte(result), dst)
}

func truncateMaterial(content string, limit int) string {
	size := 0
	for offset, char := range content {
		size += utf16.RuneLen(char)
		if size > limit {
			return content[:offset] + "\n……（材料已截断）"
		}
	}
	return content
}
