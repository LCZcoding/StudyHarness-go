# 会话历史

两条读取接口都需要有效的 `JSESSIONID` Cookie。

## 会话列表

`GET /api/conversations` 返回 `{"conversations":[...]}`。每项包含 `conversationId`、`mode`、`title` 和 `updatedAt`，按最近活动降序。列表包含自由对话和演练。标题取首条用户消息的前 50 个字符，空会话的标题为 `null`。

## 消息历史

`GET /api/conversations/{conversationId}/messages` 返回 `{"messages":[...]}`。每项包含 `messageId`、`role`、`content`、`createdAt`、`type` 和 `noteSaved`，按消息 ID 升序。`ANSWER` 和 `NOTE` 均可保存。仅当 `noteSaved` 为真时，可通过 `GET /api/notes/{messageId}` 读取完整笔记。

时间字段为带时区的 RFC 3339 字符串。空结果返回空数组。未登录返回 401，非法会话 ID 返回 400。会话不存在或不属于当前用户时统一返回 403。
