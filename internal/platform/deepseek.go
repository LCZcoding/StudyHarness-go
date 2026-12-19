package platform

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

const deepSeekModel = "deepseek-flash"
const deepSeekBaseURL = "https://api.deepseek.com"

type KeyStorageMode string

const KeySession KeyStorageMode = "session"

// DeepSeekKeyStatus 只描述当前服务端会话是否有 Key。浏览器保存状态由前端管理。
type DeepSeekKeyStatus struct {
	StorageMode KeyStorageMode `json:"storageMode,omitempty"`
}

// DeepSeekKeys 验证会话 Key。临时 Key 只由登录会话持有。
type DeepSeekKeys struct {
	http *http.Client

	relayMu sync.Mutex
	relays  map[string]*browserModelRelay
}

// NewDeepSeekKeys 只允许向 DeepSeek 官方地址发送用户 Key。拒绝重定向，
// 避免上游重定向将认证信息交给其他地址。测试可以用 transport 模拟上游。
func NewDeepSeekKeys(transport http.RoundTripper) *DeepSeekKeys {
	return &DeepSeekKeys{http: &http.Client{
		Transport: transport,
		Timeout:   180 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (s *DeepSeekKeys) client(key string) *Client {
	return &Client{
		BaseURL: deepSeekBaseURL, Model: deepSeekModel, APIKey: key,
		HTTP: s.http, userDeepSeekKey: true,
	}
}

func checkKeyFormat(key string) error {
	if len(key) == 0 || len(key) > 512 || strings.ContainsFunc(key, func(r rune) bool { return r < '!' || r > '~' }) {
		return modelAccessError{http.StatusBadRequest, "请输入有效的 DeepSeek API Key 格式"}
	}
	return nil
}

// TestDeepSeekKey 只发送固定短提示，不写会话，也不把模型回复返回给客户端。
func (a *App) TestDeepSeekKey(ctx context.Context, userID, key string, saved bool) error {
	current, err := lockKeySession(ctx, userID)
	if err != nil {
		return err
	}
	if saved {
		key = current.deepSeekKey
	}
	current.mu.Unlock()
	if saved && key == "" {
		return modelAccessError{http.StatusPreconditionRequired, "当前会话未配置 Key，请重新填写"}
	}
	key = strings.TrimSpace(key)
	if err := checkKeyFormat(key); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, err := a.DeepSeekKeys.client(key).post(ctx, "/chat/completions", map[string]any{
		"model": deepSeekModel, "messages": []Message{{Role: "user", Content: "Reply OK"}},
		"max_tokens": 8, "thinking": map[string]string{"type": "disabled"},
	})
	var reply modelEnvelope
	if err == nil {
		defer res.Body.Close()
		err = readJSON(res.Body, &reply)
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return modelAccessError{http.StatusGatewayTimeout, "连接 DeepSeek 超时，请稍后重试"}
	}
	if _, _, ok := ModelAccessError(err); ok {
		return err
	}
	if res == nil {
		return modelAccessError{http.StatusBadGateway, "无法连接 DeepSeek，请稍后重试"}
	}
	if err != nil || len(reply.Choices) == 0 || strings.TrimSpace(reply.Choices[0].Message.Content) == "" {
		return modelAccessError{http.StatusBadGateway, "DeepSeek 未返回有效回复，请重试"}
	}
	return nil
}

func (s *DeepSeekKeys) validate(ctx context.Context, key string) error {
	if err := checkKeyFormat(key); err != nil {
		return err
	}
	verifyCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(verifyCtx, http.MethodGet, s.client(key).BaseURL+"/models", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := s.http.Do(req)
	if err != nil {
		return modelAccessError{http.StatusBadGateway, "暂时无法验证 DeepSeek API Key，请稍后重试"}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return deepSeekAccessError(res.StatusCode)
	}
	var models struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := readJSON(res.Body, &models); err != nil {
		return modelAccessError{http.StatusBadGateway, "DeepSeek 的验证响应异常，请稍后重试"}
	}
	for _, model := range models.Data {
		if model.ID == deepSeekModel {
			return nil
		}
	}
	return modelAccessError{http.StatusUnprocessableEntity, "这把 Key 无法使用 deepseek-flash"}
}

// lockKeySession 在验证后重新检查会话。登出或过期的请求无法提交设置，也无法获取临时 Key。
// 调用方持有单个会话的锁直到当前读写完成，避免和登出、清除或同一会话的替换交错。
func lockKeySession(ctx context.Context, userID string) (*session, error) {
	current, ok := ctx.Value(sessionContextKey{}).(*session)
	if !ok || current.userID != userID {
		return nil, modelAccessError{http.StatusUnauthorized, "登录已失效，请重新登录"}
	}
	current.mu.Lock()
	if !time.Now().Before(current.expires) {
		current.deepSeekKey = ""
		current.mu.Unlock()
		return nil, modelAccessError{http.StatusUnauthorized, "登录已失效，请重新登录"}
	}
	return current, nil
}

// DeepSeekKeyStatus 查询当前服务端会话中是否有临时 Key。
func (a *App) DeepSeekKeyStatus(ctx context.Context, userID string) (DeepSeekKeyStatus, error) {
	current, err := lockKeySession(ctx, userID)
	if err != nil {
		return DeepSeekKeyStatus{}, err
	}
	defer current.mu.Unlock()
	if current.deepSeekKey != "" {
		return DeepSeekKeyStatus{StorageMode: KeySession}, nil
	}
	return DeepSeekKeyStatus{}, nil
}

// SaveDeepSeekKey 验证成功后替换当前会话里的 Key。旧版客户端不能再请求长期存储。
func (a *App) SaveDeepSeekKey(ctx context.Context, userID, key string, mode KeyStorageMode) error {
	if mode != "" && mode != KeySession {
		return modelAccessError{http.StatusBadRequest, "此接口只接受会话 Key，请更新页面后重试"}
	}
	keys := a.DeepSeekKeys
	key = strings.TrimSpace(key)
	if err := keys.validate(ctx, key); err != nil {
		return err
	}
	current, err := lockKeySession(ctx, userID)
	if err != nil {
		return err
	}
	defer current.mu.Unlock()

	current.deepSeekKey = key
	return nil
}

// RemoveDeepSeekKey 清除当前生效的保存方式。另一个会话的临时 Key 保持独立。
func (a *App) RemoveDeepSeekKey(ctx context.Context, userID string) error {
	current, err := lockKeySession(ctx, userID)
	if err != nil {
		return err
	}
	defer current.mu.Unlock()
	current.deepSeekKey = ""
	return nil
}

// ModelClient 根据通过认证的会话获取 Key。一次请求拿到的凭证只用于该次调用。
func (a *App) ModelClient(ctx context.Context, userID string) (*Client, error) {
	keys := a.DeepSeekKeys
	if keys == nil {
		return a.AI, nil
	}
	current, err := lockKeySession(ctx, userID)
	if err != nil {
		return nil, err
	}
	key := current.deepSeekKey
	current.mu.Unlock()
	if browser, ok := ctx.Value(browserModelContextKey{}).(*browserModelRequest); ok {
		return keys.browserClient(current, browser)
	}
	if key == "" {
		return nil, modelAccessError{http.StatusPreconditionRequired, "请先在设置中配置 DeepSeek API Key"}
	}
	return keys.client(key), nil
}

type modelAccessError struct {
	status  int
	message string
}

func (e modelAccessError) Error() string { return e.message }

// ModelAccessError 返回适合客户端显示的模型凭据错误。上游 401 会转成 422，
// 以免前端将模型 Key 失效误判为 StudyHarness 登录失效。
func ModelAccessError(err error) (int, string, bool) {
	var e modelAccessError
	if errors.As(err, &e) {
		return e.status, e.message, true
	}
	return 0, "", false
}

func deepSeekAccessError(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return modelAccessError{http.StatusUnprocessableEntity, "DeepSeek API Key 无效或权限不足，请在设置中检查"}
	case http.StatusPaymentRequired:
		return modelAccessError{status, "DeepSeek 账户余额不足，请检查余额后重试"}
	case http.StatusTooManyRequests:
		return modelAccessError{status, "DeepSeek 请求过于频繁，请稍后重试"}
	default:
		return modelAccessError{http.StatusBadGateway, "DeepSeek 服务暂时无法处理请求，请稍后重试"}
	}
}
