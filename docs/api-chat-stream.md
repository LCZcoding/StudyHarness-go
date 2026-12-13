# 流式对话

`POST /api/ai/chat/stream` 接收 JSON，要求携带登录时收到的 `JSESSIONID` Cookie。先通过 [会话接口](api-conversations.md) 拿到 `conversationId`。

```json
{
  "conversationId": "0d5a1d0e-3a1b-4d6f-9c2e-8b7f1a2c3d4e",
  "message": "线程池核心线程数该怎样估算？先给方向。",
  "useRag": true,
  "useTools": false,
  "asNote": false
}
```

`conversationId` 必须是 UUID，`message` 不能为空且最长 4000 字符。三个开关默认关闭。

- `useRag` 检索当前用户的资料，返回至多 5 个片段。
- `useTools` 启用关键词搜索和网页抓取。时间工具在普通对话中始终可用。
- `asNote` 把回复写成 Markdown 笔记。此模式使用历史对话并跳过资料检索和工具调用。

## 事件与落库

响应为 `200 text/event-stream`，每个事件的 `data` 是 JSON。

- `sources` 包含 `sources` 数组。片段字段为 `knowledgeItemId`、`title`、`chunkSeq`、`snippet`、`score`。如果命中资料，此事件早于正文。
- `tool` 记录工具的开始和结束，以 `id` 对应同一次调用。字段为 `id`、`phase`、`name`、`args`、`ok`、`ms`、`result`。
- `delta` 的 `text` 是正文增量。
- `note` 的 `noteId` 是对话内的消息 ID，只在笔记模式中发出。
- `done` 的数据为 `{"messageId":527}`。收到时，这轮用户消息和助理回复已经写入 PostgreSQL。
- `error` 的 `message` 可直接显示给用户。已经开始的响应通过此事件报告模型或存储错误。

流成功完成后会在同一个事务内保存两条消息。普通对话的助理消息类型为 `ANSWER`，笔记类型为 `NOTE`。中断的模型调用不会写入半个对话轮次。两种回复都需要用户主动保存才会进入笔记库。完整消息可通过 [会话历史接口](api-conversation-history.md) 回读。

流开始前，非法请求返回 400，未登录返回 401，不存在或无权访问的会话返回 403。客户端可读错误体为 `{"message":"…"}`。
