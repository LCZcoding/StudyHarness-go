package platform

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type failingFlushRecorder struct {
	*httptest.ResponseRecorder
	err error
}

func (w failingFlushRecorder) FlushError() error { return w.err }

func TestGinHTTPPreservesFlushErrors(t *testing.T) {
	disconnected := errors.New("client disconnected")
	router := gin.New()
	router.GET("/stream", HTTP(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); !errors.Is(err, disconnected) {
			t.Errorf("Flush() = %v, want %v", err, disconnected)
		}
	}))
	router.ServeHTTP(failingFlushRecorder{httptest.NewRecorder(), disconnected},
		httptest.NewRequest(http.MethodGet, "/stream", nil))
}
