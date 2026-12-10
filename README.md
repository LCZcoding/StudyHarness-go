# StudyHarness Go

StudyHarness 是一个以引导式对话和费曼自测为主的学习工具。可以先自由提问，再把对话整理成笔记或测验。也可以导入学习资料，逐章阅读、向 AI 解释所学，并在待办页复习。

- **对话与笔记** · SSE 流式回答、时间工具、按开关检索个人资料或联网、保存 Markdown 笔记、段落批注和多轮追问。
- **资料与测验** · 粘贴正文或上传 Markdown、TXT、PDF，按标题切章。每轮出题、判分、补讲、求助和跳过都使用原学习流程。
- **复习与演练** · PASS 按 1、3、7 天复习，支持到期题与其他资料交错练习。演练方案可以续聊，进度页展示作答情况。
- **工具与观测** · 独立图片搜索 MCP 服务支持 SSE 和 stdio，后端提供按场景汇总的 AI 调用统计。

## 本地运行

需要 Go 1.25+、Node.js 22+ 和 PostgreSQL 16+。开启资料检索时，PostgreSQL 还需要安装 pgvector。以下命令在仓库根目录执行。

有现成的 PostgreSQL 可以直接使用。也可以通过官方 pgvector 镜像启动一个本地开发库。[pgvector 安装说明](https://github.com/pgvector/pgvector#installation)。

```powershell
docker run --name studyharness-db -d -p 127.0.0.1:5432:5432 -e POSTGRES_PASSWORD=local-dev -e POSTGRES_DB=ai_agent_study pgvector/pgvector:pg16

$env:DATABASE_URL = 'postgres://postgres:local-dev@127.0.0.1:5432/ai_agent_study?sslmode=disable'
$env:DASHSCOPE_API_KEY = '填入百炼 API Key'
# 可选。用 DeepSeek 处理对话和测验，百炼仍负责向量化。
# $env:DEEPSEEK_API_KEY = '填入 DeepSeek API Key'
# 当前数据库未安装 pgvector 时，可先关闭资料检索。
# $env:STUDY_PGVECTOR_ENABLED = 'false'

go run ./cmd/studyharness
```

另开一个终端启动 Vue。

```powershell
cd ai-agent-frontend
npm ci
npm run dev
```

浏览器打开 `http://localhost:5173`，注册后即可使用。后端监听 `8123`，Vite 将 `/api` 转发给后端。运行 `npm run build` 后，Go 服务也可以直接从 `ai-agent-frontend/dist` 提供页面。

- 健康检查位于 `/api/health`。
- OpenAPI 位于 `/api/v3/api-docs`，Swagger UI 位于 `/api/swagger-ui.html`。
- 更新时间、接口状态和 SSE 帧语义见 [接口文档](docs/api-chat-stream.md)。

## 沿用 Java 版数据

Go 版直接使用原 PostgreSQL 表、ID、BCrypt 密码散列和 `public.vector_store`。切换前备份数据库。Java 已运行 V2 时，将 `DATABASE_URL` 指向同一个库即可。若库仍是 V1，先执行 `psql "$env:DATABASE_URL" -v ON_ERROR_STOP=1 -f db/migration-v2.sql`。空库默认执行内置的 `db/schema.sql`，也可由数据库管理员事先执行建表脚本。既有向量请继续使用和原索引相同的嵌入模型。

切换后需要重新登录。正式对话的历史和笔记从 PostgreSQL 读取。旧版独立对话接口以 JSON 保存新的本地记忆，Java 的 Kryo 缓存文件需单独转换。

## 配置

- `DATABASE_URL` 为必填的 PostgreSQL 连接串。若业务表和向量表已建好，设 `STUDY_INIT_DB=false` 可跳过启动时的数据库初始化。
- `DASHSCOPE_API_KEY` 默认用于 `qwen-plus` 和 1024 维的 `text-embedding-v3`。可设 `DASHSCOPE_BASE_URL` 指向 API Key 对应的百炼兼容接口。[百炼向量 API 文档](https://www.alibabacloud.com/help/en/model-studio/embedding-interfaces-compatible-with-openai)。
- `DEEPSEEK_API_KEY` 可将聊天、判分及其他文本生成切换到 `deepseek-chat`。也可用 `AI_BASE_URL`、`AI_API_KEY`、`AI_CHAT_MODEL` 接入其他 OpenAI 兼容服务。向量服务可单独设 `AI_EMBEDDING_BASE_URL`、`AI_EMBEDDING_API_KEY`、`AI_EMBEDDING_MODEL`。
- `TAVILY_API_KEY` 启用联网关键词搜索。网页抓取接受公开 HTTP/HTTPS 地址。
- `STUDY_PGVECTOR_ENABLED` 默认开启。设为 `false` 时，资料照常保存，跳过向量写入及检索。
- `STUDY_ADDR` 默认 `:8123`，可用 `PORT` 覆盖默认端口。独立部署前端时用 `STUDY_CORS_ORIGINS` 配置允许的来源，以逗号分隔。端到端 HTTPS 部署可设 `STUDY_SECURE_COOKIES=true`。
- `STUDY_HISTORY_CHARS` 默认 `8000`。旧版独立对话和 LiManus 的工作目录可用 `STUDY_DATA_DIR` 调整，默认 `data`。

### 图片 MCP 与 LiManus

```powershell
$env:UNSPLASH_ACCESS_KEY = '填入 Unsplash Access Key'
go run ./cmd/images-search-mcp
# 客户端通过子进程接入时使用 stdio
go run ./cmd/images-search-mcp -transport stdio
```

使用 SSE 时，将后端的 `STUDY_IMAGES_MCP_URL` 设为 `http://127.0.0.1:8127/sse`。LiManus 登录后可以在 `data/agent/<用户 ID>/` 内读写文件、保存下载内容及导出 PDF。中文 PDF 可用 `STUDY_PDF_FONT` 指向 TrueType 字体文件，Windows 默认尝试使用黑体。旧版终端命令执行没有迁移。

## 构建与测试

```powershell
go build ./cmd/...
go test ./...
go vet ./...

# 启用真实 PostgreSQL 集成测试，测试会创建临时 schema。
$env:STUDYHARNESS_TEST_DATABASE_URL = 'postgres://postgres:local-dev@127.0.0.1:5432/ai_agent_study?sslmode=disable'
go test -count=1 ./...

cd ai-agent-frontend
npm ci
npm test
npm run build
```

GitHub Actions 在 PR 和推送到 `main` 时执行 Go 构建、测试和检查，并分别运行 PostgreSQL 集成测试与前端检查。`npm test` 会运行 `scripts/verify-*.mjs`。

项目入口是 `cmd/studyharness` 和 `cmd/images-search-mcp`。StudyHarness 的 HTTP 路由通过 Gin 注册，学习业务位于 `internal/learning`，对话和批注位于 `internal/chat`，资料导入和检索位于 `internal/materials`。
