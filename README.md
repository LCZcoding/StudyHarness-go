# StudyHarness Go

**[在线体验 StudyHarness ↗](https://study.lichangzhuo.xyz/)**

**从一份课件开始，把没听懂的地方变成自己的笔记和复习题。**

[快速开始](#本地运行) · [功能预览](#功能预览) · [环境配置](#配置) · [部署指南](docs/azure-release.md) · [反馈问题](https://github.com/LCZcoding/StudyHarness-go/issues)

![StudyHarness 首页，支持从问题或建议话题开始对话](docs/images/home.png)

## 功能预览

以学习主成分分析（PCA）为例，下面的截图来自本地运行的应用，使用演示账号和示例课件。

### 读课件，在原页提问

展开「学习资料」中的文件夹，点击文件名或「开始学习」即可进入阅读器。PDF 和 PPT 支持选中文字、框选图表或针对整页提问。批注与追问保留在对应页旁边。

- 「重新生成」用原题独立作答，保留必要的上级追问上下文，不发送本题其他候选答案。切换或对比后点击「采纳此版」设为默认。手动编辑保存为新的默认版本。
- 「审查」由当前模型发起一次快速检查。报告只对应被审查的版本，点击「生成修正版」会另行调用模型并保留原版。审查可能漏错。
- 选中文字或点击「追问」可继续提问。追问跟随引用的版本，切回旧版可查看之前的讨论。图片批注会从打开的原页重新截取整页或原框选区域。

![阅读 PCA 课件并查看 AI 批注](docs/images/reader.png)

<details>
<summary>查看资料目录和浏览器缓存</summary>

![按课程展开文件夹，直接开始学习](docs/images/materials.png)

</details>

### 先读回答，再决定保存什么

在对话里打开「生成笔记」，下一条回复就会按笔记结构整理。普通回答也能收藏。阅读后点击「保存到笔记库」，确认标题和文件夹，也可以直接新建文件夹。

| 对话中阅读全文 | 确认标题和保存位置 |
| --- | --- |
| ![生成 PCA 复习笔记](docs/images/conversation.png) | ![选择笔记文件夹](docs/images/save-note.png) |

### 整理笔记，按计划复习

打开「我的笔记」可编辑正文、批注和追问。通过「···」移动、重命名或删除笔记。删除文件夹后，其中的笔记转到「未分类」。移出笔记库会保留原对话，再次保存同一条回复可恢复此前的编辑与批注。

![深色模式下的笔记库与独立文件夹](docs/images/notes.png)

- **主题**　首次打开时跟随系统。点击左侧设置上方的月亮或太阳切换主题，浏览器会记住选择。课件原页保留原色。
- **自测**　从对话生成练习，也可将 Markdown、TXT、PDF 按章节导入，用自己的话解释知识点，获得判分和补讲。
- **复习**　通过的题目按 1、3、7 天排期，在待办页复习，也能交错练习其他资料，进度页展示作答情况。

欢迎提交 [GitHub Issue](https://github.com/LCZcoding/StudyHarness-go/issues) 或发邮件到 [3602875868@qq.com](mailto:3602875868@qq.com)。反馈时请附复现步骤，截图中请遮挡 API Key 和个人信息。

## 本地运行

需要 Go 1.25+、Node.js 22+ 和 PostgreSQL 16+。默认使用账号自带的 DeepSeek API Key，资料向量检索默认关闭。以下命令在仓库根目录执行。

首次运行时把模板复制为 `.env`。模板中的连接串对应下面的本地 PostgreSQL 容器。已有开发库时，在 `.env` 中填写它的连接串即可。

```powershell
docker run --name studyharness-db -d -p 127.0.0.1:5432:5432 -e POSTGRES_PASSWORD=local-dev -e POSTGRES_DB=ai_agent_study postgres:16

if (-not (Test-Path -LiteralPath .env)) { Copy-Item .env.example .env }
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

## 数据库升级

首次升级前请备份数据库。Azure 正式发布的服务会在监听端口前检查并执行 [增量迁移](db/migrations)，即使设置了 `STUDY_INIT_DB=false` 也会执行。预检不会修改线上数据库。详见 [Azure 数据库迁移](docs/azure-release.md#数据库迁移)。

本地默认启动会初始化表结构并执行增量迁移。对已关闭初始化的本地 V4 数据库，可以临时用 `STUDY_INIT_DB=true` 启动一次。首个迁移会为历史笔记补齐保存状态，保留原有 ID 与批注。重复启动不会恢复用户主动移除的笔记。

### 沿用 Java 版数据

Go 版沿用原 PostgreSQL 表、ID 和 BCrypt 密码散列。切换前备份数据库。空库会用当前全量结构初始化，启动时会给 V2/V3 库补齐 V4 结构，并为已有章节回填文档 ID。若库仍是 V1，先执行 `psql "$env:DATABASE_URL" -v ON_ERROR_STOP=1 -f db/migration-v2.sql`。数据库由管理员维护时，按现有版本升级到 V4 后再执行增量迁移。已执行过 `db/account-schema.sql` 的环境可以保留旧表。新版停用该表，旧账号密文需要用户重新填写 Key 才能继续使用。

切换后需要重新登录。正式对话的历史和笔记从 PostgreSQL 读取。旧版独立对话接口以 JSON 保存新的本地记忆，Java 的 Kryo 缓存文件需单独转换。

## 配置

StudyHarness 和图片 MCP 启动时都会读取当前工作目录下的 `.env`。进程里已设置的同名环境变量优先，包括显式设置的空值。部署时可以照常由平台设置环境变量，`.env` 是可选的。[配置模板](.env.example) 可以提交到 Git，本地 `.env` 已在 Git 忽略规则里。

`.env` 使用每行一项的 `KEY=VALUE` 格式，注释单独写在以 `#` 开头的行。值可用单引号或双引号包住，值里的 `$` 和反斜杠按原样读取。

- `DATABASE_URL` 为必填的 PostgreSQL 连接串。完成当前版本的表结构初始化后，可设 `STUDY_INIT_DB=false` 跳过启动初始化。
- `STUDY_DEEPSEEK_BYOK` 默认开启，用户的模型请求使用自己的 Key 和 `deepseek-flash`。默认的「仅本次会话使用」保存在当前登录会话的服务端内存里，刷新后可用。登出、会话闲置过期、主动清除或服务重启后需要重新填写。
- 「在此浏览器保存 30 天」按本站和账号保存在浏览器 `localStorage`，从保存时起算，使用时检查过期并清理。用户也可在设置中清除。浏览器直接向 DeepSeek 发送 Key。StudyHarness 通过同源 WebSocket 传递学习功能所需的模型请求体和结果，PostgreSQL 不保存用户 Key。此方式需要浏览器能访问 `https://api.deepseek.com`。旧版独立对话和 LiManus 接口继续使用会话 Key。
- 本地可以设 `STUDY_DEEPSEEK_BYOK=false` 沿用部署方配置。`DASHSCOPE_API_KEY` 使用百炼，`DEEPSEEK_API_KEY` 使用 DeepSeek，也可通过 `AI_BASE_URL`、`AI_API_KEY`、`AI_CHAT_MODEL` 接入其他 OpenAI 兼容服务。旧联网工具可选配 `TAVILY_API_KEY`。
- `STUDY_PGVECTOR_ENABLED` 默认关闭，资料仍可导入、阅读和测验。显式启用时需要 pgvector 和部署方的向量服务。用 `AI_EMBEDDING_BASE_URL`、`AI_EMBEDDING_API_KEY`、`AI_EMBEDDING_MODEL` 配置，已有索引需沿用原嵌入模型。
- 优先使用 `STUDY_ADDR` 指定监听地址，未设置时使用 `PORT`，默认监听 `:8123`。独立部署前端时用 `STUDY_CORS_ORIGINS` 配置允许的来源，以逗号分隔。端到端 HTTPS 部署可设 `STUDY_SECURE_COOKIES=true`。
- 由反向代理终止 HTTPS 时，将 `STUDY_HTTPS_PROXY_IP` 设为代理连接 Go 时的源 IP。同机 Nginx 可以使用 `127.0.0.1`，并将 `STUDY_ADDR` 设为 `127.0.0.1:8123`、启用 `STUDY_SECURE_COOKIES=true`。在 Nginx 中用 `proxy_set_header X-Forwarded-Proto $scheme;` 覆盖来访的协议头。临时凭据提交路径是 `PUT /api/settings/ai/key`，反代和监控均应跳过记录这条请求的正文。
- 注册和登录接口默认限流。登录按来源和用户名限流，格式无效的请求也会计入来源限额。注册按来源限流。超过限额返回 `429` 和 `Retry-After`。有现有账号的邀请测试环境可以设 `STUDY_REGISTRATION_ENABLED=false` 关闭自助注册。
- 公开注册要求图形验证码。登录在同一来源或用户名累计失败 3 次后要求验证码，失败计数闲置 10 分钟后过期。验证码在本机生成，3 分钟内一次性有效。
- 有反代时用 `proxy_set_header X-Real-IP $remote_addr;` 覆盖来访值。Go 只信任 `STUDY_HTTPS_PROXY_IP` 指定代理传来的地址。限流状态保存在进程内，单机部署的服务重启后会重新计算。
- 前端与 `/api/ai/browser-model` 使用同一个 HTTPS 域名。反向代理在这条路径保留前端 `Host`，用 HTTP/1.1 转发 WebSocket `Upgrade` 和 `Connection`，读取超时至少 315 秒。配置了 CSP 时，允许 `connect-src` 访问官方 DeepSeek HTTPS 地址和本站的 `wss://` 地址。
- `STUDY_HISTORY_CHARS` 默认 `8000`。旧版独立对话和 LiManus 的工作目录可用 `STUDY_DATA_DIR` 调整，默认 `data`。

### 原页资料、浏览器缓存和站点设置

- 资料库支持在一级文件夹中整理章节资料和原页文件。PDF、PPT、PPTX 原件单份最多 50 MiB、200 页。PPT 和 PPTX 由服务器上的 LibreOffice Impress 转为 PDF 预览，中文显示取决于服务器安装的字体。用 `STUDY_SOFFICE` 指定可执行文件，默认从 `PATH` 查找 `soffice`。反向代理需允许至少 51 MiB 的请求体以容纳上传表单。
- 浏览器缓存按账号展示每份 PDF 原件或课件预览的占用。应用只在用户确认清理后删除本地副本，浏览器自己的存储配额仍适用。服务器文档删除后，旧链接失效，浏览器副本可在资料库单独清理。
- 在章节资料的文档标题旁可以删除整份资料。确认后，该文档的章节、批注、关联题目、作答、求助、复习排期和向量索引会一起清理。
- Markdown 正文可以用 `$…$` 或 `\(…\)` 写行内公式，用独立的 `$$…$$` 或 `\[…\]` 写块公式。
- `STUDY_ANALYTICS_ADMIN` 填写已有账号名后启用 UV/PV。该账号可在设置页查看最近 7 天或 30 天的统计。UV 按浏览器随机标识去重，PV 在访问站点页面时记录。统计按北京时间计算，首次启用后开始记录。使用 `STUDY_INIT_DB=false` 的部署需先执行 [db/site-analytics.sql](db/site-analytics.sql)。
- 友链页默认展示 [Notes 学习笔记站](https://www.bitfoundrynest.xyz/notes) 和 [河南大学计算机课程资源导航](https://henu.hodaru.com/courses/)。可用 `STUDY_FRIEND_URL` 和 `STUDY_FRIEND_NAME` 更换第一条友链。

### 图片 MCP 与 LiManus

在仓库根目录的 `.env` 中设置 `UNSPLASH_ACCESS_KEY`，然后在同一目录启动图片 MCP。

```powershell
go run ./cmd/images-search-mcp
# 客户端通过子进程接入时使用 stdio
go run ./cmd/images-search-mcp -transport stdio
```

要让 LiManus 通过 SSE 使用图片工具，在同一份 `.env` 中设置 `STUDY_IMAGES_MCP_URL=http://127.0.0.1:8127/sse`。LiManus 登录后可以在 `data/agent/<用户 ID>/` 内读写文件、保存下载内容及导出 PDF。中文 PDF 可用 `STUDY_PDF_FONT` 指向 TrueType 字体文件，Windows 默认尝试使用黑体。旧版终端命令执行没有迁移。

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
npx playwright install chromium
npm run test:browser
```

GitHub Actions 在 PR 和推送到 `main` 时执行 Go 构建、测试和检查，并分别运行 PostgreSQL 集成测试与前端检查。`npm test` 会运行 `scripts/verify-*.mjs`。

Azure 发布从 GitHub Actions 手动开始。选择 `main` 并取消勾选 `verify_only` 后，工作流在 CI 通过时构建并部署同一提交的 Go 和 Vue 产物。现有 Azure 实例的接入和发布步骤见 [Azure 发布配置](docs/azure-release.md)。

## 代码结构

项目入口是 `cmd/studyharness` 和 `cmd/images-search-mcp`。StudyHarness 的 HTTP 路由通过 Gin 注册，学习业务位于 `internal/learning`，对话和批注位于 `internal/chat`，资料导入和检索位于 `internal/materials`。

| 目录 | 用途 |
| --- | --- |
| [ai-agent-frontend/src](ai-agent-frontend/src) | Vue 页面、组件、主题与接口封装 |
| [internal/core](internal/core) | 账号、会话、笔记库与站点配置 |
| [db](db) | PostgreSQL 表结构与迁移脚本 |
| [docs](docs) | 接口约定与部署说明 |

## 许可证

本项目采用 [MIT License](LICENSE)。
