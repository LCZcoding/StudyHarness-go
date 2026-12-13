# Azure 发布

发布目标是现有 Azure Linux x86_64 实例中的 `studyharness.service`。每次发布都从 GitHub Actions 手动开始，复用 Go、PostgreSQL 和前端 CI。GitHub runner 构建通过检查的提交，并在上传前确认它仍是 `main` 的最新提交。Azure 校验 SHA-256，切换版本并检查本机 Go 服务与 Nginx HTTPS。启动或健康检查失败时恢复上一版本。工作流随后从公网检查 HTTPS。

## 数据库迁移

正式发布会把 `db/migrations/*.sql` 嵌入同一提交的 Go 程序，通过 `-ldflags '-X main.releaseMigrations=enabled'` 启用迁移。服务器切换版本并重启服务时，新进程用已有的 `DATABASE_URL` 执行检查，完成后才监听 HTTP。发布包后续每次重启都会检查，已执行的脚本会跳过。GitHub 无需持有生产数据库密码，现有 SSH 发布协议保持不变。

- **预检**　勾选 `verify_only` 时不安装新程序，也不执行生产库迁移。CI 在独立 PostgreSQL 实例测试迁移。
- **首次发布**　先备份数据库。关闭全量初始化时，数据库需已有 V4 或更新的业务结构。服务账号需要建表、修改相关表和回填数据的权限。空库及旧版升级见 [数据库升级](../README.md#数据库升级)。
- **检查结果**　查看 `journalctl -u studyharness.service` 中的 `Database migrations complete`，或查询 `SELECT version, filename, applied_at FROM t_schema_migration ORDER BY version;`。版本 5 添加笔记文件夹和保存状态，已有完整笔记结构的数据库保留现状。
- **失败处理**　迁移使用事务级互斥锁，等待锁最多 5 秒。待执行的增量脚本与版本记录在同一事务中提交。脚本报错会回滚该事务，校验值不符会阻止启动。原部署脚本在健康检查失败后尝试恢复旧程序。已经提交的迁移不会随程序回退而撤销。
- **新增迁移**　从 `0006_描述.sql` 起按连续四位编号命名，描述使用小写英文字母、数字和下划线。同步维护空库的 `db/schema.sql`。新脚本须兼容已建好的空库和上一版本程序，不单独写事务控制语句。已发布脚本保持不变，通过新版本修正。耗时回填应拆开处理，避免超出服务启动和健康检查窗口。

## 课件预览与故障排查

在 Ubuntu 服务器安装 `sudo apt-get install --no-install-recommends libreoffice-impress fonts-noto-cjk`。CI 里的安装只对构建机生效。服务默认从 PATH 查找 `soffice`，也可配置 `STUDY_SOFFICE` 指向可执行文件。旧版课件首次打开时才会触发转换，`/api/health` 不会检查转换器。

```bash
sudo journalctl -u studyharness.service --since '30 minutes ago' --no-pager
sudo awk '/\/preview-pdf/ {print $4,$5,$9}' /var/log/nginx/access.log | tail -20
(cd /opt/studyharness && sudo -u "$(systemctl show -p User --value studyharness)" /usr/bin/soffice --version)
```

预览返回 503 时先查转换器路径和执行权限。422 表示转换失败或预览超出限制，504 表示超时。200 或 206 表示已返回预览数据。客户端命中本地缓存时可能没有新的请求。

线上保留通用 `/api/` 代理和站点 6 MiB 默认限制，在独立的 `location = /api/study-documents` 中沿用相同 HTTP 代理和转发头，设置 `client_max_body_size 51m;` 和 `proxy_read_timeout 330s;`。Go 限制原件 50 MiB，额外 1 MiB 留给表单。413 属于请求体过大，已有课件的 GET 预览不受此限制。

LibreOffice 子进程与网站共享内存额度。当前实例使用 `MemoryHigh=256M` 和 `MemoryMax=384M`，可通过 `systemctl show studyharness -p MemoryHigh -p MemoryMax -p MemorySwapCurrent` 核对。若转换缓慢，检查服务 cgroup 的 memory.events 和交换空间，大课件应单独验证。

## 配置 GitHub 环境

在仓库 Settings → Environments 创建 `studyharness-production`，将允许发布的分支限制为 `main`。

| 类型 | 名称 | 值 |
| --- | --- | --- |
| Variable | `STUDYHARNESS_SSH_HOST` | Azure 公网 IP 或 SSH 主机名 |
| Variable | `STUDYHARNESS_SSH_PORT` | SSH 端口，空值默认 `22` |
| Variable | `STUDYHARNESS_SSH_KNOWN_HOSTS` | 从现有可信管理连接核对过的 OpenSSH 主机公钥记录 |
| Secret | `STUDYHARNESS_SSH_PRIVATE_KEY` | 专用于 StudyHarness 发布的 Ed25519 私钥 |

通过现有管理会话执行 `sudo cat /etc/ssh/ssh_host_ed25519_key.pub` 获取服务器主机公钥。把主机名加在公钥类型前作为 `known_hosts` 一行，若 SSH 端口不是 22，主机一栏写成 `[HOST]:PORT`。将配对的发布**公钥**放进下文的 `authorized_keys`。

## 一次性配置 Azure

从可信工作区通过现有 SSH 管理连接上传 `scripts/deploy-azure.sh` 到管理员家目录。以下命令适用于已经有 `/opt/studyharness/current` 的实例。

```bash
sudo useradd --system --create-home --user-group --shell /bin/bash \
  --home-dir /home/studyharness-deploy studyharness-deploy
sudo chown root:root /home/studyharness-deploy
sudo chmod 0755 /home/studyharness-deploy
sudo install -d -o root -g root -m 0755 /home/studyharness-deploy/.ssh
sudo install -o root -g root -m 0755 "$HOME/deploy-azure.sh" /usr/local/sbin/studyharness-deploy
sudo install -d -o studyharness-deploy -g studyharness-deploy -m 0755 \
  /opt/studyharness/deploy /opt/studyharness/deploy/releases
```

用 `sudoedit /home/studyharness-deploy/.ssh/authorized_keys` 写入一行，再运行 `sudo chmod 0644 /home/studyharness-deploy/.ssh/authorized_keys`。

```text
restrict,command="/usr/local/sbin/studyharness-deploy" ssh-ed25519 替换为发布公钥
```

用 `sudo visudo -f /etc/sudoers.d/studyharness-deploy` 写入这一行。

```sudoers
studyharness-deploy ALL=(root) NOPASSWD: /usr/bin/systemctl restart studyharness.service
```

给发布账号设置可以切换的链接。第二条链接指向当前运行的同一版本。

```bash
(
  set -eu
  active=$(readlink -f /opt/studyharness/current)
  test -x "$active/studyharness"
  test -f "$active/web/index.html"
  sudo -u studyharness-deploy ln -sT "$active" /opt/studyharness/deploy/current
  sudo ln -sT /opt/studyharness/deploy/current /opt/studyharness/current.next
  sudo mv -Tf /opt/studyharness/current.next /opt/studyharness/current
)
```

仅邀请测试时，用 `sudoedit /opt/studyharness/.env` 加入 `STUDY_REGISTRATION_ENABLED=false`，它会在包含注册开关的版本启动时生效。

## 发布和验收

在 Actions 打开 **Deploy StudyHarness to Azure**，点击 **Run workflow** 并选择 `main`。

1. 需要预检时，保持 `verify_only` 勾选。工作流检查 SSH、发布账号权限、本机和公网健康接口。
2. 正式发布时，取消勾选 `verify_only`，点击 **Run workflow**。工作流测试并部署所选提交。
3. 通过 HTTPS 登录并读取一篇旧笔记。发布只会重启 StudyHarness，已有会话需要重新登录。若服务返回间歇性错误，用 `journalctl -u studyharness` 核对新版本的启动日志。
