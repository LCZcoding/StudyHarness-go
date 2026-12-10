# StudyHarness Go

StudyHarness 是一个以引导式对话和费曼自测为主的学习工具。可以先自由提问，再把对话整理成笔记或测验。也可以导入学习资料，逐章阅读、向 AI 解释所学，并在待办页复习。

- **对话与笔记** · SSE 流式回答、时间工具、按开关检索个人资料或联网、保存 Markdown 笔记、段落批注和多轮追问。
- **资料与测验** · 粘贴正文或上传 Markdown、TXT、PDF，按标题切章。每轮出题、判分、补讲、求助和跳过都使用原学习流程。
- **复习与演练** · PASS 按 1、3、7 天复习，支持到期题与其他资料交错练习。演练方案可以续聊，进度页展示作答情况。
- **工具与观测** · 独立图片搜索 MCP 服务支持 SSE 和 stdio，后端提供按场景汇总的 AI 调用统计。

## 本地运行

需要 Go 1.25+、Node.js 22+ 和 PostgreSQL 16+。默认使用账号自带的 DeepSeek API Key，资料向量检索默认关闭。以下命令在仓库根目录执行。

有现成的 PostgreSQL 可以直接使用，也可以启动本地开发库。

```powershell
docker run --name studyharness-db -d -p 127.0.0.1:5432:5432 -e POSTGRES_PASSWORD=local-dev -e POSTGRES_DB=ai_agent_study postgres:16

$env:DATABASE_URL = 'postgres://postgres:local-dev@127.0.0.1:5432/ai_agent_study?sslmode=disable'
go run ./cmd/studyharness
```

另开一个终端启动 Vue。

```powershell
cd ai-agent-frontend
npm ci
npm run dev
```

浏览器可打开 `http://localhost:5173` 查看本地开发页面。配置 DeepSeek API Key 时，通过 HTTPS 入口打开「设置」。后端默认监听 `8123`，Vite 将 `/api` 转发给后端。运行 `npm run build` 后，Go 服务也可以直接从 `ai-agent-frontend/dist` 提供页面。

- 健康检查位于 `/api/health`。
- OpenAPI 位于 `/api/v3/api-docs`，Swagger UI 位于 `/api/swagger-ui.html`。
- 更新时间、接口状态和 SSE 帧语义见 [接口文档](docs/api-chat-stream.md)。

## 沿用 Java 版数据

Go 版沿用原 PostgreSQL 表、ID 和 BCrypt 密码散列。切换前备份数据库。空库会用 V4 全量结构初始化，启动时会给 V2/V3 库补齐 V4 结构，并为已有章节回填文档 ID。若库仍是 V1，先执行 `psql "$env:DATABASE_URL" -v ON_ERROR_STOP=1 -f db/migration-v2.sql`。数据库由管理员维护时，按现有版本执行 V2、V3、V4 业务迁移。已执行过 `db/account-schema.sql` 的环境可以保留旧表。新版停用该表，旧账号密文需要用户重新填写 Key 才能继续使用。

切换后需要重新登录。正式对话的历史和笔记从 PostgreSQL 读取。旧版独立对话接口以 JSON 保存新的本地记忆，Java 的 Kryo 缓存文件需单独转换。

## 配置

- `DATABASE_URL` 为必填的 PostgreSQL 连接串。若数据库已有 V4 业务结构，设 `STUDY_INIT_DB=false` 可跳过启动初始化。
- `STUDY_DEEPSEEK_BYOK` 默认开启，用户的模型请求使用自己的 Key 和 `deepseek-flash`。默认的「仅本次会话使用」保存在当前登录会话的服务端内存里，刷新后可用。登出、会话闲置过期、主动清除或服务重启后需要重新填写。
- 「在此浏览器保存 30 天」按本站和账号保存在浏览器 `localStorage`，从保存时起算，使用时检查过期并清理。用户也可在设置中清除。浏览器直接向 DeepSeek 发送 Key。StudyHarness 通过同源 WebSocket 传递学习功能所需的模型请求体和结果，PostgreSQL 不保存用户 Key。此方式需要浏览器能访问 `https://api.deepseek.com`。旧版独立对话和 LiManus 接口继续使用会话 Key。
- 本地可以设 `STUDY_DEEPSEEK_BYOK=false` 沿用部署方配置。`DASHSCOPE_API_KEY` 使用百炼，`DEEPSEEK_API_KEY` 使用 DeepSeek，也可通过 `AI_BASE_URL`、`AI_API_KEY`、`AI_CHAT_MODEL` 接入其他 OpenAI 兼容服务。旧联网工具可选配 `TAVILY_API_KEY`。
- `STUDY_PGVECTOR_ENABLED` 默认关闭，资料仍可导入、阅读和测验。显式启用时需要 pgvector 和部署方的向量服务。用 `AI_EMBEDDING_BASE_URL`、`AI_EMBEDDING_API_KEY`、`AI_EMBEDDING_MODEL` 配置，已有索引需沿用原嵌入模型。
- `STUDY_ADDR` 默认 `:8123`，可用 `PORT` 覆盖默认端口。独立部署前端时用 `STUDY_CORS_ORIGINS` 配置允许的来源，以逗号分隔。端到端 HTTPS 部署可设 `STUDY_SECURE_COOKIES=true`。
- 由反向代理终止 HTTPS 时，将 `STUDY_HTTPS_PROXY_IP` 设为代理连接 Go 时的源 IP。同机 Nginx 可以使用 `127.0.0.1`，并将 `STUDY_ADDR` 设为 `127.0.0.1:8123`、启用 `STUDY_SECURE_COOKIES=true`。在 Nginx 中用 `proxy_set_header X-Forwarded-Proto $scheme;` 覆盖来访的协议头。临时凭据提交路径是 `PUT /api/settings/ai/key`，反代和监控均应跳过记录这条请求的正文。
- 前端与 `/api/ai/browser-model` 使用同一个 HTTPS 域名。反向代理在这条路径保留前端 `Host`，用 HTTP/1.1 转发 WebSocket `Upgrade` 和 `Connection`，读取超时至少 315 秒。配置了 CSP 时，允许 `connect-src` 访问官方 DeepSeek HTTPS 地址和本站的 `wss://` 地址。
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
