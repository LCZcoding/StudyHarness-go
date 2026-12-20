package main

import (
	"net/http"
	"strings"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
)

type apiRoute struct {
	method, path, title, success string
	public, streaming            bool
}

func apiIndex(routes []apiRoute) map[string]any {
	bodies := map[string]map[string]any{
		"post /auth/login":                             jsonBody("username password", "username:s password:s captchaId:s captchaAnswer:s"),
		"post /auth/register":                          jsonBody("username password captchaId captchaAnswer", "username:s password:s captchaId:s captchaAnswer:s"),
		"post /auth/captcha":                           jsonBody("purpose", "purpose:s"),
		"put /settings/ai/key":                         jsonBody("key", "key:s storageMode:s"),
		"post /settings/ai/key/test":                   jsonBody("target", "target:s key:s"),
		"post /conversations":                          jsonBody("mode", "mode:s"),
		"post /ai/chat/stream":                         jsonBody("conversationId message", "conversationId:u message:s useRag:b useTools:b asNote:b"),
		"post /notes/{messageId}":                      jsonBody("title", "title:s folderId:i"),
		"patch /notes/{messageId}":                     jsonBody("title", "title:s folderId:i"),
		"post /notes/folders":                          jsonBody("name", "name:s"),
		"put /notes/folders/{folderId}":                jsonBody("name", "name:s"),
		"put /notes/{messageId}":                       jsonBody("content", "content:s"),
		"post /annotations/ask":                        jsonBody("targetType targetId quote question", "targetType:s targetId:s blockKey:s quote:s question:s parentId:i parentVersion:i"),
		"put /annotations/{id}/selected-version":       jsonBody("version", "version:i"),
		"post /annotations/{id}/regenerate":            jsonBody("version", "version:i"),
		"post /annotations/{id}/reviews":               jsonBody("version", "version:i"),
		"post /annotations/{id}/correct":               jsonBody("version reviewId", "version:i reviewId:i"),
		"patch /annotations/{id}":                      jsonBody("answer", "answer:s"),
		"post /knowledge-items":                        jsonBody("title content", "title:s content:s folderId:u sourceFilename:s"),
		"post /knowledge-items/upload":                 requestBody("multipart/form-data", "file", "title:s file:f folderId:u"),
		"patch /knowledge-items/documents/{id}/folder": folderMoveBody(),
		"post /material-folders":                       jsonBody("name", "name:s"),
		"patch /material-folders/{id}":                 jsonBody("name", "name:s"),
		"post /study-documents":                        requestBody("multipart/form-data", "file", "file:f folderId:u"),
		"patch /study-documents/{id}":                  jsonBody("filename", "filename:s"),
		"patch /study-documents/{id}/folder":           folderMoveBody(),
		"post /quiz/generate":                          jsonBody("knowledgeItemId", "knowledgeItemId:u"),
		"post /quiz/{questionId}/attempt":              jsonBody("answer", "answer:s"),
		"post /quiz/{questionId}/help":                 jsonBody("question", "question:s"),
		"post /practice/guide":                         jsonBody("knowledgeItemId", "knowledgeItemId:u goal:s"),
	}
	toQuery := map[string][]string{
		"/notes":           {"limit:i", "offset:i"},
		"/annotations":     {"targetType:s", "targetId:s"},
		"/metrics/summary": {"days:i"},
		"/site/activity":   {"days:i"},
	}
	paths := make(map[string]map[string]any)
	for _, route := range routes {
		responses := map[string]any{
			route.success: map[string]any{"description": "成功"},
			"400":         map[string]any{"description": "请求不合法"},
		}
		if route.streaming {
			responses[route.success] = map[string]any{"description": "流式响应",
				"content": map[string]any{"text/event-stream": map[string]any{"schema": apiType("s")}}}
		}
		operation := map[string]any{"summary": route.title, "responses": responses}
		switch route.path {
		case "/auth/login", "/auth/register", "/auth/captcha":
			responses["403"] = map[string]any{"description": "需要图形验证码或当前未开放注册"}
			responses["429"] = map[string]any{"description": "尝试过于频繁"}
			if route.path == "/auth/login" {
				responses["401"] = map[string]any{"description": "凭据错误，连续失败后要求图形验证码"}
			}
		case "/auth/captcha/{id}":
			responses["200"] = map[string]any{"description": "图形验证码",
				"content": map[string]any{"image/png": map[string]any{"schema": apiType("f")}}}
			responses["404"] = map[string]any{"description": "验证码不可用"}
		}
		if !route.public {
			operation["security"] = []map[string][]string{{"session": {}}}
			responses["401"] = map[string]any{"description": "未登录"}
			responses["403"] = map[string]any{"description": "无权访问"}
		}
		if route.method == "put" && route.path == "/settings/ai/key" {
			operation["description"] = "要求 HTTPS。仅接受当前登录会话使用的临时 Key，storageMode 可以省略或设为 session。浏览器长存和直连由客户端管理。"
			responses["409"] = map[string]any{"description": "需要确认移除账号已记住的 Key"}
		}
		if route.path == "/settings/ai/key/test" {
			operation["description"] = "要求 HTTPS。target=draft 时提供 key，target=session 时仅测试当前会话的 Key。发起一次短模型调用，不保存。"
		}
		params := make([]map[string]any, 0)
		for _, segment := range strings.Split(route.path, "/") {
			if !strings.HasPrefix(segment, "{") {
				continue
			}
			name := strings.Trim(segment, "{}")
			kind := "i"
			if name == "conversationId" || name == "knowledgeItemId" ||
				(name == "id" && (strings.HasPrefix(route.path, "/study-documents/") ||
					strings.HasPrefix(route.path, "/material-folders/") || strings.HasPrefix(route.path, "/knowledge-items/documents/"))) {
				kind = "u"
			} else if route.path == "/auth/captcha/{id}" {
				kind = "s"
			}
			params = append(params, map[string]any{"name": name, "in": "path", "required": true, "schema": apiType(kind)})
		}
		if route.method == "get" {
			for _, field := range toQuery[route.path] {
				name, kind, _ := strings.Cut(field, ":")
				required := route.path == "/annotations" || name == "message"
				params = append(params, map[string]any{"name": name, "in": "query", "required": required, "schema": apiType(kind)})
			}
		}
		if len(params) > 0 {
			operation["parameters"] = params
		}
		if body := bodies[route.method+" "+route.path]; body != nil {
			if route.method == "post" && strings.HasPrefix(route.path, "/annotations/") {
				form := requestBody("multipart/form-data", "request image", "request:f image:f")
				body["content"].(map[string]any)["multipart/form-data"] = form["content"].(map[string]any)["multipart/form-data"]
			}
			operation["requestBody"] = body
		}
		if paths[route.path] == nil {
			paths[route.path] = make(map[string]any)
		}
		paths[route.path][route.method] = operation
	}
	return map[string]any{
		"openapi": "3.0.3",
		"info":    map[string]string{"title": "StudyHarness API", "version": "1.0.0"},
		"servers": []map[string]string{{"url": "/api"}},
		"paths":   paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"session": map[string]string{"type": "apiKey", "in": "cookie", "name": "JSESSIONID"},
			},
		},
	}
}

func apiType(kind string) map[string]string {
	switch kind {
	case "u":
		return map[string]string{"type": "string", "format": "uuid"}
	case "i":
		return map[string]string{"type": "integer", "format": "int64"}
	case "b":
		return map[string]string{"type": "boolean"}
	case "f":
		return map[string]string{"type": "string", "format": "binary"}
	default:
		return map[string]string{"type": "string"}
	}
}

func jsonBody(required, fields string) map[string]any {
	return requestBody("application/json", required, fields)
}

func folderMoveBody() map[string]any {
	body := jsonBody("folderId", "folderId:u")
	media := body["content"].(map[string]any)["application/json"].(map[string]any)
	properties := media["schema"].(map[string]any)["properties"].(map[string]any)
	properties["folderId"] = map[string]any{"type": "string", "format": "uuid", "nullable": true}
	return body
}

func requestBody(mediaType, required, fields string) map[string]any {
	properties := make(map[string]any)
	for _, field := range strings.Fields(fields) {
		name, kind, _ := strings.Cut(field, ":")
		properties[name] = apiType(kind)
	}
	schema := map[string]any{"type": "object", "properties": properties, "required": strings.Fields(required)}
	return map[string]any{"required": true, "content": map[string]any{mediaType: map[string]any{"schema": schema}}}
}

func setupAPIIndex(api *gin.RouterGroup) {
	routes := []apiRoute{
		{"get", "/health", "健康检查", "200", true, false},
		{"post", "/auth/register", "注册并登录", "201", true, false},
		{"post", "/auth/login", "登录", "200", true, false},
		{"post", "/auth/captcha", "领取图形验证码", "200", true, false},
		{"get", "/auth/captcha/{id}", "获取验证码图片", "200", true, false},
		{"post", "/auth/logout", "退出登录", "204", true, false},
		{"get", "/auth/session", "恢复当前登录会话", "200", false, false},
		{"get", "/settings/ai", "查询账号模型配置状态", "200", false, false},
		{"put", "/settings/ai/key", "验证并保存 DeepSeek API Key", "204", false, false},
		{"post", "/settings/ai/key/test", "测试 DeepSeek 模型连通性", "204", false, false},
		{"delete", "/settings/ai/key", "清除 DeepSeek API Key", "204", false, false},
		{"post", "/conversations", "新建会话", "201", false, false},
		{"get", "/conversations", "查询会话列表", "200", false, false},
		{"get", "/conversations/{conversationId}/messages", "查询会话消息", "200", false, false},
		{"post", "/ai/chat/stream", "流式对话与笔记生成", "200", false, true},
		{"get", "/notes", "查询笔记列表", "200", false, false},
		{"get", "/notes/folders", "查询笔记文件夹", "200", false, false},
		{"post", "/notes/folders", "创建笔记文件夹", "200", false, false},
		{"put", "/notes/folders/{folderId}", "重命名笔记文件夹", "200", false, false},
		{"delete", "/notes/folders/{folderId}", "删除文件夹并保留笔记", "200", false, false},
		{"post", "/notes/{messageId}", "保存回复到笔记库", "200", false, false},
		{"patch", "/notes/{messageId}", "更新笔记标题和位置", "200", false, false},
		{"delete", "/notes/{messageId}", "移出笔记库", "200", false, false},
		{"get", "/notes/{messageId}", "读取笔记", "200", false, false},
		{"put", "/notes/{messageId}", "保存笔记正文", "200", false, false},
		{"get", "/annotations", "查询批注", "200", false, false},
		{"post", "/annotations/ask", "创建批注或追问", "200", false, false},
		{"get", "/annotations/{id}/versions", "批注版本与审查记录", "200", false, false},
		{"put", "/annotations/{id}/selected-version", "采纳版本", "200", false, false},
		{"post", "/annotations/{id}/regenerate", "独立重新生成", "200", false, false},
		{"post", "/annotations/{id}/reviews", "快速审查", "200", false, false},
		{"post", "/annotations/{id}/correct", "生成修正版", "200", false, false},
		{"patch", "/annotations/{id}", "编辑批注", "200", false, false},
		{"delete", "/annotations/{id}", "删除批注", "200", false, false},
		{"get", "/knowledge-items", "查询资料", "200", false, false},
		{"get", "/knowledge-items/{knowledgeItemId}", "读取资料章节", "200", false, false},
		{"post", "/knowledge-items", "添加文本资料", "201", false, false},
		{"post", "/knowledge-items/upload", "上传资料", "201", false, false},
		{"patch", "/knowledge-items/documents/{id}/folder", "移动章节资料", "204", false, false},
		{"delete", "/knowledge-items/documents/{id}", "删除章节资料及关联学习记录", "204", false, false},
		{"get", "/material-folders", "查询资料文件夹", "200", false, false},
		{"post", "/material-folders", "创建资料文件夹", "201", false, false},
		{"patch", "/material-folders/{id}", "重命名资料文件夹", "200", false, false},
		{"get", "/study-documents", "查询原页文档", "200", false, false},
		{"post", "/study-documents", "上传原页文档", "201", false, false},
		{"get", "/study-documents/{id}", "读取原页文档信息", "200", false, false},
		{"get", "/study-documents/{id}/file", "下载资料原件", "200", false, false},
		{"get", "/study-documents/{id}/preview-pdf", "读取 PDF 或课件预览", "200", false, false},
		{"get", "/study-documents/{id}/pages/{page}/text", "读取原页文本", "200", false, false},
		{"patch", "/study-documents/{id}", "重命名原页资料", "200", false, false},
		{"patch", "/study-documents/{id}/folder", "移动原页资料", "204", false, false},
		{"delete", "/study-documents/{id}", "删除原页资料及其批注", "204", false, false},
		{"post", "/quiz/generate", "生成测验", "200", false, false},
		{"get", "/quiz/conversations/{conversationId}", "读取测验", "200", false, false},
		{"post", "/quiz/{questionId}/attempt", "提交作答", "200", false, false},
		{"post", "/quiz/{questionId}/help", "题目求助", "200", false, false},
		{"get", "/quiz/{questionId}/help", "查询求助历史", "200", false, false},
		{"post", "/quiz/{questionId}/skip", "跳过题目", "200", false, false},
		{"get", "/todos", "查询待办", "200", false, false},
		{"post", "/review/start", "开始复习", "200", false, false},
		{"get", "/progress", "查询学习进度", "200", false, false},
		{"post", "/practice/guide", "生成演练方案", "200", false, false},
		{"get", "/metrics/summary", "查询 AI 调用统计", "200", false, false},
		{"get", "/site/links", "查询友链", "200", true, false},
		{"post", "/site/visit", "记录一次页面访问", "204", true, false},
		{"get", "/site/activity", "查询站点 UV/PV", "200", false, false},
	}
	index := apiIndex(routes)
	serve := func(w http.ResponseWriter, _ *http.Request) { platform.JSON(w, http.StatusOK, index) }
	platform.GET(api, "/v3/api-docs", serve)
	platform.GET(api, "/v3/api-docs/default", serve)
	platform.GET(api, "/doc.html", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/api/swagger-ui.html", http.StatusTemporaryRedirect)
	})
	platform.GET(api, "/swagger-ui.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="zh-CN"><meta charset="utf-8">
<title>StudyHarness API</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui.css">
<div id="swagger-ui"></div>
<script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url:"/api/v3/api-docs",dom_id:"#swagger-ui",withCredentials:true})</script>
</html>`))
	})
}
