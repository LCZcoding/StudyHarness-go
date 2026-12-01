# 登录与创建会话

所有请求使用 `/api` 前缀。含 JSON 请求体时设置 `Content-Type: application/json`，需要身份的请求带上登录时收到的 `JSESSIONID` Cookie。

## 登录会话

- `POST /api/auth/register` 接收 `username` 和 `password`，返回 201 和 `{"userId":"UUID"}`，并建立登录会话。
- `POST /api/auth/login` 接收同样的字段，返回 200、用户 ID 和会话 Cookie。凭据错误返回 401。
- `POST /api/auth/logout` 结束当前登录会话，返回 204。重复登出同样返回 204。

## 创建对话

`POST /api/conversations` 接收 `{"mode":"FREE_CHAT"}`。支持 `FREE_CHAT`、`SELF_TEST`、`REVIEW`、`PRACTICE`。

成功时返回 201、`Location: /conversations/<UUID>` 和 `{"conversationId":"UUID"}`。请求体不合法时返回 400，未登录时返回 401。客户端可读错误体为 `{"message":"…"}`。

取得 ID 后即可 [发送流式消息](api-chat-stream.md) 或 [查询会话历史](api-conversation-history.md)。
