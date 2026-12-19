package materials

import "testing"

func TestOCRPageOrderAndCoverage(t *testing.T) {
	first, second := 0, 1
	a := ocrPage{&first, "<｜ref｜>title<｜/ref｜><｜box｜>[[1,2,3,4]]<｜/box｜>进程"}
	b := ocrPage{&second, "调度"}
	pages, err := (recognition{2, []ocrPage{b, a}}).ordered(2)
	if err != nil || pages[0] != "[title] 进程" || pages[1] != "调度" {
		t.Fatal(pages, err)
	}
	for _, invalid := range []recognition{{1, []ocrPage{a}}, {2, []ocrPage{a, a}}, {2, []ocrPage{{}, b}}} {
		if _, err := invalid.ordered(2); err == nil {
			t.Fatal("accepted missing or duplicate page")
		}
	}
}
