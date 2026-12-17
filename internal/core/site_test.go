package core

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestFriendLinks(t *testing.T) {
	type link struct{ Name, URL string }
	courses := link{"河南大学计算机课程资源导航", "https://henu.hodaru.com/courses/"}
	custom := link{"自定义", "https://example.com/"}
	same := link{"课程", "https://henu.hodaru.com/courses"}
	for _, tc := range []struct {
		config link
		want   []link
	}{
		{custom, []link{custom, courses}},
		{link{}, []link{courses}},
		{courses, []link{courses}},
		{same, []link{same}},
	} {
		h := handlers{app: &platform.App{FriendName: tc.config.Name, FriendURL: tc.config.URL}}
		w := httptest.NewRecorder()
		h.friendLinks(w, httptest.NewRequest("GET", "/api/site/links", nil))
		var links []link
		if err := json.Unmarshal(w.Body.Bytes(), &links); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(links, tc.want) {
			t.Fatalf("configured %v: got %v, want %v", tc.config, links, tc.want)
		}
	}
}
