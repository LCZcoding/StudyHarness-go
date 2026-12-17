package core

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

// 即使重新挂载旧路由，使用服务端凭据也必须先登录。
func TestLegacyRequiresLogin(t *testing.T) {
	for mode, keys := range map[string]*platform.DeepSeekKeys{"server": nil, "byok": platform.NewDeepSeekKeys(nil)} {
		t.Run(mode, func(t *testing.T) {
			router := gin.New()
			RegisterLegacy(router.Group("/api"), &platform.App{DeepSeekKeys: keys}, "", t.TempDir(), "")
			for _, path := range []string{"/api/ai/love_app/chat/sync", "/api/ai/love_app/chat/sse", "/api/ai/manus/chat"} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+"?message=hello", nil))
				if w.Code != http.StatusUnauthorized {
					t.Errorf("%s: got %d, want 401", path, w.Code)
				}
			}
		})
	}
}
