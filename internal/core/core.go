package core

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type handlers struct {
	app     *platform.App
	limits  authLimits
	captcha *captchaChallenges
	email   *emailService
}

// Register 注册账号、会话、笔记、健康检查和调用统计接口。
func Register(api *gin.RouterGroup, app *platform.App) {
	h := handlers{app: app, limits: newAuthLimits(), captcha: newCaptchaChallenges(), email: newEmailService(app)}
	platform.GET(api, "/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok"))
	})

	auth := api.Group("/auth")
	platform.GET(auth, "/options", h.profile)
	platform.GET(auth, "/account", h.profile)
	auth.PUT("/account", platform.HTTP(h.updateAccount))
	auth.POST("/reset", platform.HTTP(h.updateAccount))
	auth.POST("/email-code", platform.HTTP(h.sendCode))
	auth.POST("/captcha", platform.HTTP(h.issueCaptcha))
	platform.GET(auth, "/captcha/:id", h.captchaImage)
	auth.POST("/login", platform.HTTP(h.login))
	auth.POST("/register", platform.HTTP(h.register))
	auth.POST("/logout", platform.HTTP(h.logout))
	platform.GET(auth, "/session", h.session)

	settings := api.Group("/settings/ai")
	platform.GET(settings, "", h.aiSettings)
	settings.PUT("/key", platform.HTTP(h.saveDeepSeekKey))
	settings.POST("/key/test", platform.HTTP(h.testDeepSeekKey))
	settings.DELETE("/key", platform.HTTP(h.removeDeepSeekKey))
	api.GET("/ai/browser-model", platform.HTTP(app.ServeBrowserModel))

	conversations := api.Group("/conversations")
	conversations.POST("", platform.HTTP(h.createConversation))
	platform.GET(conversations, "", h.listConversations)
	platform.GET(conversations, "/:conversationId/messages", h.listMessages)

	notes := api.Group("/notes")
	platform.GET(notes, "/folders", h.noteFolders)
	notes.POST("/folders", platform.HTTP(h.changeFolder))
	notes.PUT("/folders/:folderId", platform.HTTP(h.changeFolder))
	notes.DELETE("/folders/:folderId", platform.HTTP(h.changeFolder))
	notes.POST("/:messageId", platform.HTTP(h.fileNote))
	notes.PATCH("/:messageId", platform.HTTP(h.fileNote))
	notes.DELETE("/:messageId", platform.HTTP(h.fileNote))
	platform.GET(notes, "", h.listNotes)
	platform.GET(notes, "/:messageId", h.getNote)
	notes.PUT("/:messageId", platform.HTTP(h.updateNote))
	platform.GET(api, "/metrics/summary", h.metrics)
	platform.GET(api, "/site/links", h.friendLinks)
	api.POST("/site/visit", platform.HTTP(h.recordVisit))
	platform.GET(api, "/site/activity", h.siteActivity)
}

type credentials struct {
	Email, Code, Purpose, NewPassword string
	Username                          string `json:"username"`
	Password                          string `json:"password"`
	CaptchaID                         string `json:"captchaId"`
	CaptchaAnswer                     string `json:"captchaAnswer"`
}

func (h handlers) writeAccount(w http.ResponseWriter, status int, userID, username string) {
	platform.JSON(w, status, struct {
		ID          string `json:"userId"`
		Username    string `json:"username"`
		RequiresKey bool   `json:"requiresKey"`
	}{ID: userID, Username: username, RequiresKey: h.app.DeepSeekKeys != nil})
}

func (h handlers) session(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var username string
	err := h.app.DB.QueryRowContext(r.Context(), `SELECT username FROM t_user WHERE id=$1`, userID).Scan(&username)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		h.app.SignOut(w, r)
		platform.Error(w, http.StatusUnauthorized, "未登录")
	case err != nil:
		platform.InternalError(w, err)
	default:
		h.writeAccount(w, http.StatusOK, userID, username)
	}
}

func (h handlers) login(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	ip := h.clientIP(r)
	if !allowAuth(w, h.limits.loginIP, ip, now) {
		return
	}
	var input credentials
	if !decodeCredentials(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Username) == "" || strings.TrimSpace(input.Password) == "" {
		platform.Error(w, http.StatusBadRequest, "不得为空")
		return
	}
	if utf8.RuneCountInString(input.Username) > 254 || len(input.Password) > 72 {
		platform.Error(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	account := strings.ToLower(strings.TrimSpace(input.Username))
	if input.CaptchaID != "" || input.CaptchaAnswer != "" ||
		h.limits.loginIP.challengeRequired(ip, now) || h.limits.loginAccount.challengeRequired(account, now) {
		if !h.verifyCaptcha(w, input, captchaLogin, ip) {
			return
		}
	}
	if !allowAuth(w, h.limits.loginAccount, account, now) || !h.limits.allowWork(w, now) {
		return
	}
	var userID, hash string
	var err error
	if h.email.enabled() && normalizedEmail(input.Username) != "" {
		err = h.app.DB.QueryRowContext(r.Context(), "SELECT id,password_hash,username FROM t_user WHERE username=$1 OR email=$2 ORDER BY (username=$1) DESC LIMIT 1", input.Username, account).Scan(&userID, &hash, &input.Username)
	} else {
		err = h.app.DB.QueryRowContext(r.Context(), "select id,password_hash from t_user where username = $1", input.Username).Scan(&userID, &hash)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		platform.InternalError(w, err)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		hash = missingUserHash
	}
	passwordErr := bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password))
	if err != nil || passwordErr != nil {
		now = time.Now()
		sourceRequires := h.limits.loginIP.recordLoginFailure(ip, now)
		accountRequires := h.limits.loginAccount.recordLoginFailure(account, now)
		if sourceRequires || accountRequires {
			captchaRequired(w, http.StatusUnauthorized, "用户名或密码错误，请完成图形验证码后重试")
		} else {
			platform.Error(w, http.StatusUnauthorized, "用户名或密码错误")
		}
		return
	}
	h.limits.loginAccount.clearLoginFailures(account)
	h.app.SignIn(w, r, userID)
	h.writeAccount(w, http.StatusOK, userID, input.Username)
}

func (h handlers) register(w http.ResponseWriter, r *http.Request) {
	if h.app.RegistrationClosed {
		platform.Error(w, http.StatusForbidden, "当前未开放注册")
		return
	}
	now := time.Now()
	ip := h.clientIP(r)
	if !allowAuth(w, h.limits.regIP, ip, now) {
		return
	}
	var input credentials
	if !decodeCredentials(w, r, &input) {
		return
	}
	switch {
	case strings.TrimSpace(input.Username) == "":
		platform.Error(w, http.StatusBadRequest, "username 不能为空")
		return
	case platform.TextLen(input.Username) < 2 || platform.TextLen(input.Username) > 50:
		platform.Error(w, http.StatusBadRequest, "用户名需 2~50 个字符")
		return
	case strings.TrimSpace(input.Password) == "":
		platform.Error(w, http.StatusBadRequest, "password 不能为空")
		return
	case platform.TextLen(input.Password) < 6 || platform.TextLen(input.Password) > 72:
		platform.Error(w, http.StatusBadRequest, "密码需 6~72 个字符")
		return
	case len(input.Password) > 72:
		platform.Error(w, http.StatusBadRequest, "密码需 6~72 个字符，最多 72 字节")
		return
	}
	email := normalizedEmail(input.Email)
	if h.email.enabled() {
		if email == "" {
			platform.Error(w, 400, "请输入有效邮箱")
			return
		}
		if !h.email.verify(w, "register:"+email, input.Code) {
			return
		}
	} else if !h.verifyCaptcha(w, input, captchaRegister, ip) {
		return
	}
	if !h.limits.allowWork(w, now) {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	var userID string
	if h.email.enabled() {
		// Pin the shared parameters to text for lower() and the varchar insert targets.
		err = h.app.DB.QueryRowContext(r.Context(), `
			INSERT INTO t_user(username,password_hash,email)
			SELECT $1::text, $2, $3::text
			WHERE NOT EXISTS (
				SELECT 1 FROM t_user WHERE lower(username)=$3 OR email=lower($1)
			)
			ON CONFLICT DO NOTHING RETURNING id`,
			strings.TrimSpace(input.Username), string(hash), email).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			platform.Error(w, 409, "用户名或邮箱已被占用")
			return
		}
	} else {
		err = h.app.DB.QueryRowContext(r.Context(), `
		insert into t_user (username,password_hash) values ($1,$2)
		on conflict (username) do nothing returning id`,
			strings.TrimSpace(input.Username), string(hash)).Scan(&userID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, http.StatusBadRequest, "用户名已被占用")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	h.app.SignIn(w, r, userID)
	h.writeAccount(w, http.StatusCreated, userID, strings.TrimSpace(input.Username))
}

func (h handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.app.SignOut(w, r)
	w.WriteHeader(http.StatusNoContent)
}

type conversation struct {
	ID        string    `json:"conversationId"`
	Mode      string    `json:"mode"`
	Title     *string   `json:"title"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type message struct {
	NoteSaved bool      `json:"noteSaved"`
	ID        int64     `json:"messageId"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
	Type      string    `json:"type"`
}

func (h handlers) createConversation(w http.ResponseWriter, r *http.Request) {
	var input struct{ Mode *string }
	if !platform.Decode(w, r, &input) {
		return
	}
	if input.Mode == nil {
		platform.Error(w, http.StatusBadRequest, "mode 不能为空")
		return
	}
	switch *input.Mode {
	case "FREE_CHAT", "SELF_TEST", "PRACTICE", "REVIEW":
	default:
		platform.Error(w, http.StatusBadRequest, "请求体不合法")
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var id string
	err := h.app.DB.QueryRowContext(r.Context(),
		"insert into t_conversation (user_id,mode) values ($1,$2) returning id", user, *input.Mode).Scan(&id)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	w.Header().Set("Location", "/conversations/"+id)
	platform.JSON(w, http.StatusCreated, map[string]string{"conversationId": id})
}

func (h handlers) listConversations(w http.ResponseWriter, r *http.Request) {
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	rows, err := h.app.DB.QueryContext(r.Context(), `
		select c.id, c.mode, c.updated_at,
		       (select left(m.content,50) from t_message m
		        where m.conversation_id=c.id and m.role='USER' order by m.id limit 1)
		from t_conversation c
		where c.user_id=$1 and c.mode in ('FREE_CHAT','PRACTICE')
		order by c.updated_at desc`, user)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	items := make([]conversation, 0)
	for rows.Next() {
		var row conversation
		if err := rows.Scan(&row.ID, &row.Mode, &row.UpdatedAt, &row.Title); err != nil {
			platform.InternalError(w, err)
			return
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, map[string]any{"conversations": items})
}

func (h handlers) listMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("conversationId")
	if !platform.ValidUUID(id) {
		platform.Error(w, http.StatusBadRequest, "conversationId 不合法")
		return
	}
	user, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var owned bool
	err := h.app.DB.QueryRowContext(r.Context(),
		"select exists(select 1 from t_conversation where id=$1 and user_id=$2)", id, user).Scan(&owned)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if !owned {
		platform.Error(w, http.StatusForbidden, "会话不存在或无权访问")
		return
	}
	rows, err := h.app.DB.QueryContext(r.Context(),
		"select id,role,content,created_at,type,note_saved from t_message where conversation_id=$1 order by id", id)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	defer rows.Close()
	messages := make([]message, 0)
	for rows.Next() {
		var row message
		if err := rows.Scan(&row.ID, &row.Role, &row.Content, &row.CreatedAt, &row.Type, &row.NoteSaved); err != nil {
			platform.InternalError(w, err)
			return
		}
		messages = append(messages, row)
	}
	if err := rows.Err(); err != nil {
		platform.InternalError(w, err)
		return
	}
	platform.JSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func optionalInt(w http.ResponseWriter, r *http.Request, name string, fallback int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		platform.Error(w, http.StatusBadRequest, name+" 不合法")
		return 0, false
	}
	return int(value), true
}
