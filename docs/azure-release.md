# Azure 发布

发布目标是现有 Azure Linux x86_64 实例中的 `studyharness.service`。手动发布复用 Go、PostgreSQL 和前端 CI。启用自动发布后，`main` 的推送通过 CI 即触发发布。GitHub runner 始终构建通过检查的提交，并在上传前确认它仍是 `main` 的最新提交。Azure 校验 SHA-256，切换版本并检查本机 Go 服务与 Nginx HTTPS。启动或健康检查失败时恢复上一版本。工作流随后从公网检查 HTTPS。

## 配置 GitHub 环境

在仓库 Settings → Environments 创建 `studyharness-production`，将允许发布的分支限制为 `main`。

| 类型 | 名称 | 值 |
| --- | --- | --- |
| Variable | `STUDYHARNESS_SSH_HOST` | Azure 公网 IP 或 SSH 主机名 |
| Variable | `STUDYHARNESS_SSH_PORT` | SSH 端口，空值默认 `22` |
| Variable | `STUDYHARNESS_SSH_KNOWN_HOSTS` | 从现有可信管理连接核对过的 OpenSSH 主机公钥记录 |
| Secret | `STUDYHARNESS_SSH_PRIVATE_KEY` | 专用于 StudyHarness 发布的 Ed25519 私钥 |

在仓库级 Actions Variables 设置 `STUDYHARNESS_AUTO_DEPLOY=false`。首次手动部署通过后改成 `true`。日后可将它改回 `false` 暂停自动部署，手动入口仍可使用。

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

在 Actions 打开 **Deploy StudyHarness to Azure**，从 `main` 运行。

1. 保持 `verify_only` 勾选，确认 SSH、发布账号权限、本机健康检查及公网健康检查都通过。
2. 再次运行并取消勾选 `verify_only`，工作流测试并部署所选提交。
3. 通过 HTTPS 登录并读取一篇旧笔记。发布只会重启 StudyHarness，已有会话需要重新登录。若服务返回间歇性错误，用 `journalctl -u studyharness` 核对新版本的启动日志。
4. 将仓库级变量 `STUDYHARNESS_AUTO_DEPLOY` 改为 `true`。下一次推送到 `main` 并通过 CI 时自动发布。
