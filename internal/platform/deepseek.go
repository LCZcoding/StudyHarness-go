package platform

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
)

const deepSeekModel = "deepseek-flash"

type KeyStorageMode string

const (
	KeySession    KeyStorageMode = "session"
	KeyRemembered KeyStorageMode = "remembered"
)

// DeepSeekKeyStatus 只包含有效保存方式与账号长期副本是否存在，用于显示和确认切换。
type DeepSeekKeyStatus struct {
	StorageMode      KeyStorageMode `json:"storageMode,omitempty"`
	HasRememberedKey bool           `json:"hasRememberedKey"`
}

// DeepSeekKeys 验证 Key 并管理账号记住的加密副本。临时 Key 由登录会话持有。
type DeepSeekKeys struct {
	db     *sql.DB
	cipher cipher.AEAD
	http   *http.Client
}

// NewDeepSeekKeys 只允许向 DeepSeek 官方地址发送用户 Key。拒绝重定向，
// 避免上游重定向将认证信息交给其他地址。测试可以用 transport 模拟上游。
func NewDeepSeekKeys(db *sql.DB, encodedKey string, transport http.RoundTripper) (*DeepSeekKeys, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encodedKey))
	if err != nil || len(key) != 32 {
		return nil, errors.New("STUDY_DEEPSEEK_KEY_ENCRYPTION_KEY 需要 Base64 编码的 32 字节密钥")
	}
	block, err := aes.NewCipher(key)
	clear(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &DeepSeekKeys{db: db, cipher: aead, http: &http.Client{
		Transport: transport,
		Timeout:   180 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}, nil
}

func (s *DeepSeekKeys) client(key string) *Client {
	return &Client{
		BaseURL: "https://api.deepseek.com", Model: deepSeekModel, APIKey: key,
		HTTP: s.http, userDeepSeekKey: true,
	}
}

func (s *DeepSeekKeys) hasRememberedKey(ctx context.Context, userID string) (bool, error) {
	var configured bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM t_user_deepseek_key WHERE user_id=$1)`, userID).Scan(&configured)
	return configured, err
}

func (s *DeepSeekKeys) validate(ctx context.Context, key string) error {
	if len(key) == 0 || len(key) > 512 || strings.ContainsFunc(key, func(r rune) bool { return r < '!' || r > '~' }) {
		return modelAccessError{http.StatusBadRequest, "请输入有效的 DeepSeek API Key 格式"}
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

func (s *DeepSeekKeys) remember(ctx context.Context, userID, key string) error {
	// 用账号 ID 绑定密文，防止跨账号使用复制的密文。
	ciphertext := s.cipher.Seal(nil, nil, []byte(key), []byte(userID))
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO t_user_deepseek_key (user_id, ciphertext) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET ciphertext=EXCLUDED.ciphertext, updated_at=now()`,
		userID, ciphertext)
	return err
}

func (s *DeepSeekKeys) forget(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM t_user_deepseek_key WHERE user_id=$1`, userID)
	return err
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

// DeepSeekKeyStatus 查询当前会话可用的 Key。当前会话的临时 Key 优先于账号长期副本。
func (a *App) DeepSeekKeyStatus(ctx context.Context, userID string) (DeepSeekKeyStatus, error) {
	current, err := lockKeySession(ctx, userID)
	if err != nil {
		return DeepSeekKeyStatus{}, err
	}
	defer current.mu.Unlock()
	hasRemembered, err := a.DeepSeekKeys.hasRememberedKey(ctx, userID)
	if err != nil {
		return DeepSeekKeyStatus{}, err
	}
	status := DeepSeekKeyStatus{HasRememberedKey: hasRemembered}
	switch {
	case current.deepSeekKey != "":
		status.StorageMode = KeySession
	case hasRemembered:
		status.StorageMode = KeyRemembered
	}
	return status, nil
}

// SaveDeepSeekKey 默认只保存到当前会话。任何有效配置的清除都在新 Key 验证成功后进行。
func (a *App) SaveDeepSeekKey(ctx context.Context, userID, key string, mode KeyStorageMode, forgetRemembered bool) error {
	if mode == "" {
		mode = KeySession
	}
	if mode != KeySession && mode != KeyRemembered {
		return modelAccessError{http.StatusBadRequest, "请选择有效的 Key 保存方式"}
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

	if mode == KeyRemembered {
		if err := keys.remember(ctx, userID, key); err != nil {
			return err
		}
		current.deepSeekKey = ""
		return nil
	}
	if forgetRemembered {
		if err := keys.forget(ctx, userID); err != nil {
			return err
		}
	} else {
		hasRemembered, err := keys.hasRememberedKey(ctx, userID)
		if err != nil {
			return err
		}
		if hasRemembered {
			return modelAccessError{http.StatusConflict, "切换前请确认移除账号长期保存的 Key"}
		}
	}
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
	if current.deepSeekKey != "" {
		current.deepSeekKey = ""
		return nil
	}
	return a.DeepSeekKeys.forget(ctx, userID)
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
	defer current.mu.Unlock()
	if current.deepSeekKey != "" {
		return keys.client(current.deepSeekKey), nil
	}
	var ciphertext []byte
	err = keys.db.QueryRowContext(ctx, `SELECT ciphertext FROM t_user_deepseek_key WHERE user_id=$1`, userID).Scan(&ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, modelAccessError{http.StatusPreconditionRequired, "请先在设置中配置 DeepSeek API Key"}
	}
	if err != nil {
		return nil, err
	}
	key, err := keys.cipher.Open(nil, nil, ciphertext, []byte(userID))
	if err != nil {
		return nil, modelAccessError{http.StatusUnprocessableEntity, "已保存的 DeepSeek API Key 无法读取，请重新配置"}
	}
	client := keys.client(string(key))
	clear(key)
	return client, nil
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
