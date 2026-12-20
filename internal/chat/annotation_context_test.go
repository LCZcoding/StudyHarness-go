package chat

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestAnnotationIsolation(t *testing.T) {
	in := annotationRequest{TargetType: "DOCUMENT", BlockKey: "p-1-v", Quote: "整页图像", Question: "解答"}
	w := httptest.NewRecorder()
	if _, ok := annotationMessages(w, in, nil, "1", "", "regenerate", "旧答案", ""); ok {
		t.Fatal("missing image accepted")
	}
	msgs, ok := annotationMessages(w, in, nil, "1", "image", "regenerate", "旧答案", "")
	if !ok || len(msgs) != 2 || strings.Contains(msgs[1].Content, "旧答案") || msgs[1].ImageURL != "image" {
		t.Fatal(msgs)
	}
	chain := []annotation{{Question: "为什么？", Quote: "4", Answer: "4-0=3"}, {BlockKey: in.BlockKey, Question: in.Question, Quote: in.Quote, Answer: "完成于4"}}
	in.Question = "你是不是算错了？"
	msgs, ok = annotationMessages(w, in, chain, "1", "image", "", "", "")
	if !ok || len(msgs) != 6 || msgs[1].ImageURL != "image" || !strings.Contains(msgs[3].Content, "为什么？") || msgs[4].Content != "4-0=3" || msgs[4].Role != "assistant" || strings.Contains(msgs[0].Content, "study-widget") {
		t.Fatal(msgs)
	}
	in.Question = "重新验算整题"
	msgs, ok = annotationMessages(w, in, chain, "1", "image", "", "", "")
	if !ok || len(msgs) != 2 || strings.Contains(msgs[1].Content, "4-0=3") {
		t.Fatal(msgs)
	}
}

func TestAnnotationLegacyUpgrade(t *testing.T) {
	db := openContractDB(t)
	owner := createTestUser(t, db, "legacy")
	_, err := db.Exec(`WITH parent AS (INSERT INTO t_annotation(user_id,target_type,target_id,block_key,quote,question,answer,edited)
 VALUES($1,'NOTE','1','p-1','词','问题','原编辑',true) RETURNING id)
 INSERT INTO t_annotation(user_id,target_type,target_id,block_key,quote,question,answer,parent_id)
 SELECT $1,'NOTE','1','p-1','词','追问','旧回答',id FROM parent`, owner)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := dbschema.Migrate(t.Context(), db); err != nil {
			t.Fatal(err)
		}
		var n int
		err = db.QueryRow(`SELECT count(*) FROM t_annotation a JOIN t_annotation_version v ON v.annotation_id=a.id AND v.version_no=a.selected_version
 WHERE a.answer=v.answer AND ((a.parent_version=1 AND v.kind='initial') OR (a.parent_id IS NULL AND v.kind='edit'))`).Scan(&n)
		if err != nil || n != 2 {
			t.Fatal(n, err)
		}
	}
}

// Opt in to paid calls with synthetic data only.
func TestAnnotationAccuracyLive(t *testing.T) {
	if os.Getenv("STUDY_TEST_ANNOTATION_LIVE") != "1" {
		t.Skip("live model test disabled")
	}
	client := platform.Client{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-flash", APIKey: os.Getenv("TEST_DEEPSEEK_API_KEY")}
	if client.APIKey == "" {
		t.Fatal("TEST_DEEPSEEK_API_KEY required")
	}
	root := annotation{Quote: "静态抢占优先级，数字越大越优先。进程(到达,运行,优先级)：P1(0,8,0),P2(2,5,1),P3(4,7,3),P4(0,3,2),P5(5,2,7)。无调度开销。", Question: "求 P4 和 P1 完成时刻，按顺序只写两个整数，用英文逗号分隔。"}
	for _, prior := range []string{"", "4,26", "3,25"} {
		in := annotationRequest{TargetType: "NOTE", Quote: root.Quote, Question: root.Question}
		var chain []annotation
		if prior != "" {
			root.Answer = prior
			chain = []annotation{root}
			in.Quote = prior
			in.Question = "你算错了吧？请核实。" + root.Question
		}
		msgs, _ := annotationMessages(httptest.NewRecorder(), in, chain, root.Quote, "", "", "", "")
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		resp, err := client.Complete(ctx, platform.Request{Messages: msgs})
		cancel()
		if err != nil || strings.ReplaceAll(strings.TrimSpace(resp.Text), " ", "") != "3,25" {
			t.Errorf("prior %q got %q err %v", prior, resp.Text, err)
		}
	}
}
