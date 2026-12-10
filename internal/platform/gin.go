package platform

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// HTTP 把 Gin 匹配到的路径参数交给现有 HTTP 处理器。请求校验、鉴权顺序和
// 错误响应继续由处理器决定，业务代码也可以直接使用请求的 context。
func HTTP(handler http.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, param := range c.Params {
			c.Request.SetPathValue(param.Key, param.Value)
		}
		handler(ginResponseWriter{c.Writer}, c.Request)
	}
}

// GET 同时注册 HEAD，延续原先 net/http GET 路由的行为。
func GET(group *gin.RouterGroup, path string, handler http.HandlerFunc) {
	group.Match([]string{http.MethodGet, http.MethodHead}, path, HTTP(handler))
}

type ginResponseWriter struct {
	gin.ResponseWriter
}

// FlushError 把底层连接的刷帧错误交回 SSE 处理器，以便及时取消上游模型调用。
// Gin 的 Flush 会提交响应头，但它的接口不返回错误。
func (w ginResponseWriter) FlushError() error {
	w.WriteHeaderNow()
	if writer, ok := w.ResponseWriter.(interface{ Unwrap() http.ResponseWriter }); ok {
		return http.NewResponseController(writer.Unwrap()).Flush()
	}
	w.Flush()
	return nil
}
