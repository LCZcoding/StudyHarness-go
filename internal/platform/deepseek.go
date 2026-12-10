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

// DeepSeekKeys 验证并加密保存账号的 Key。只有发起该账号的模型请求时才解密。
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

func (s *DeepSeekKeys) Configured(ctx context.Context, userID string) (bool, error) {
	var configured bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM t_user_deepseek_key WHERE user_id=$1)`, userID).Scan(&configured)
	return configured, err
}

// Save 先验证新 Key，再用一条 SQL 替换记录。验证失败时，已保存的 Key 仍可用。
func (s *DeepSeekKeys) Save(ctx context.Context, userID, key string) error {
	key = strings.TrimSpace(key)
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
			// 将账号 ID 作为关联数据，密文即使被复制到另一行也无法解密。
			ciphertext := s.cipher.Seal(nil, nil, []byte(key), []byte(userID))
			_, err = s.db.ExecContext(ctx, `
				INSERT INTO t_user_deepseek_key (user_id, ciphertext) VALUES ($1, $2)
				ON CONFLICT (user_id) DO UPDATE SET ciphertext=EXCLUDED.ciphertext, updated_at=now()`,
				userID, ciphertext)
			return err
		}
	}
	return modelAccessError{http.StatusUnprocessableEntity, "这把 Key 无法使用 deepseek-flash"}
}

func (s *DeepSeekKeys) Remove(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM t_user_deepseek_key WHERE user_id=$1`, userID)
	return err
}

// ModelClient 每次按已登录的账号取 Key，替换或清除会影响下一次模型请求。
func (a *App) ModelClient(ctx context.Context, userID string) (*Client, error) {
	keys := a.DeepSeekKeys
	if keys == nil {
		return a.AI, nil
	}
	if userID == "" {
		return nil, modelAccessError{http.StatusPreconditionRequired, "请登录并在设置中配置 DeepSeek API Key"}
	}
	var ciphertext []byte
	err := keys.db.QueryRowContext(ctx, `SELECT ciphertext FROM t_user_deepseek_key WHERE user_id=$1`, userID).Scan(&ciphertext)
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
