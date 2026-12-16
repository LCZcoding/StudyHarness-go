package core

import (
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

type emailChallenge struct {
	code   string
	expiry time.Time
	tries  int
}

type emailService struct {
	mu             sync.Mutex
	codes          map[string]emailChallenge
	recipient, ip  *keyedAuthLimit
	sender, secret string
}

func newEmailService(app *platform.App) *emailService {
	return &emailService{codes: make(map[string]emailChallenge), recipient: newKeyedAuthLimit(1, time.Minute), ip: newKeyedAuthLimit(5, time.Minute), sender: app.SMTPUser, secret: app.SMTPPassword}
}
func (s *emailService) enabled() bool { return s != nil && s.sender != "" && s.secret != "" }

func normalizedEmail(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(value)
	if err != nil || a.Address != value || len(value) > 254 || strings.ContainsAny(value, "\r\n <>") {
		return ""
	}
	return value
}

func (s *emailService) deliver(email, code string) error {
	const host = "smtp.qq.com"
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", host+":465", &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.Auth(smtp.PlainAuth("", s.sender, s.secret, host)); err != nil {
		return err
	}
	if err = c.Mail(s.sender); err != nil {
		return err
	}
	if err = c.Rcpt(email); err != nil {
		return err
	}
	out, err := c.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "From: StudyHarness <%s>\r\nTo: %s\r\nSubject: StudyHarness verification code\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n你的 StudyHarness 验证码为 %s，5 分钟内有效。请勿转发。如非本人操作，请忽略。\r\n", s.sender, email, code)
	if err != nil {
		return err
	}
	return out.Close()
}

func (h handlers) sendCode(w http.ResponseWriter, r *http.Request) {
	s := h.email
	if !s.enabled() {
		platform.Error(w, 503, "尚未配置邮件服务")
		return
	}
	var input credentials
	if !decodeCredentials(w, r, &input) {
		return
	}
	email := normalizedEmail(input.Email)
	if email == "" {
		platform.Error(w, 400, "请输入有效邮箱")
		return
	}
	now := time.Now()
	if !allowAuth(w, s.ip, h.clientIP(r), now) || !allowAuth(w, s.recipient, email, now) {
		return
	}
	key := input.Purpose + ":" + email
	switch input.Purpose {
	case "register":
		if h.app.RegistrationClosed {
			platform.Error(w, 403, "当前未开放注册")
			return
		}
	case "bind":
		user, ok := h.app.User(w, r)
		if !ok {
			return
		}
		key += ":" + user
	case "reset":
		var id string
		err := h.app.DB.QueryRowContext(r.Context(), "SELECT id FROM t_user WHERE email=$1", email).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(204)
			return
		}
		if err != nil {
			platform.InternalError(w, err)
			return
		}
		key += ":" + id
	default:
		platform.Error(w, 400, "验证码用途无效")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	code := fmt.Sprintf("%06d", n)
	if err = s.deliver(email, code); err != nil {
		platform.Error(w, 502, "邮件发送失败，请稍后再试")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.codes {
		if !now.Before(v.expiry) {
			delete(s.codes, k)
		}
	}
	s.codes[key] = emailChallenge{code, time.Now().Add(5 * time.Minute), 5}
	w.WriteHeader(204)
}

func (s *emailService) verify(w http.ResponseWriter, key, code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.codes[key]
	delete(s.codes, key)
	if ok && time.Now().Before(v.expiry) {
		if subtle.ConstantTimeCompare([]byte(code), []byte(v.code)) == 1 {
			return true
		}
		v.tries--
		if v.tries > 0 {
			s.codes[key] = v
		}
	}
	platform.Error(w, 400, "邮箱验证码错误或已过期")
	return false
}

func (h handlers) profile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	enabled := h.email.enabled()
	if strings.HasSuffix(r.URL.Path, "/options") {
		platform.JSON(w, 200, map[string]bool{"emailEnabled": enabled})
		return
	}
	id, ok := h.app.User(w, r)
	if !ok {
		return
	}
	var email string
	if enabled {
		if err := h.app.DB.QueryRowContext(r.Context(), "SELECT coalesce(email,'') FROM t_user WHERE id=$1", id).Scan(&email); err != nil {
			platform.InternalError(w, err)
			return
		}
	}
	platform.JSON(w, 200, map[string]any{"emailEnabled": enabled, "email": email})
}

func (h handlers) updateAccount(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decodeCredentials(w, r, &in) {
		return
	}
	now := time.Now()
	if !allowAuth(w, h.limits.loginIP, h.clientIP(r), now) || !h.limits.allowWork(w, now) {
		return
	}
	email := normalizedEmail(in.Email)
	var id, hash string
	db, ctx := h.app.DB, r.Context()
	if (in.Purpose == "reset") != strings.HasSuffix(r.URL.Path, "/reset") {
		platform.Error(w, 400, "操作无效")
		return
	}
	// Validate before consuming a single-use email code.
	if in.Purpose == "password" || in.Purpose == "reset" {
		if strings.TrimSpace(in.NewPassword) == "" || platform.TextLen(in.NewPassword) < 6 || len(in.NewPassword) > 72 {
			platform.Error(w, 400, "密码至少 6 字符，最多 72 字节")
			return
		}
	}
	if in.Purpose == "reset" {
		if !h.email.enabled() || email == "" {
			platform.Error(w, 400, "邮箱不可用")
			return
		}
		err := db.QueryRowContext(ctx, "SELECT id,password_hash FROM t_user WHERE email=$1", email).Scan(&id, &hash)
		if err != nil {
			platform.Error(w, 400, "邮箱验证码错误或已过期")
			return
		}
		if !h.email.verify(w, "reset:"+email+":"+id, in.Code) {
			return
		}
	} else {
		var ok bool
		id, ok = h.app.User(w, r)
		if !ok {
			return
		}
		if err := db.QueryRowContext(ctx, "SELECT password_hash FROM t_user WHERE id=$1", id).Scan(&hash); err != nil {
			platform.InternalError(w, err)
			return
		}
		if len(in.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
			platform.Error(w, 400, "当前密码错误")
			return
		}
	}
	var result sql.Result
	var err error
	switch in.Purpose {
	case "username":
		name := strings.TrimSpace(in.Username)
		if platform.TextLen(name) < 2 || platform.TextLen(name) > 50 {
			platform.Error(w, 400, "用户名需 2～50 个字符")
			return
		}
		query := "UPDATE t_user SET username=$1 WHERE id=$2 AND password_hash=$3"
		if h.email.enabled() {
			query += " AND NOT EXISTS (SELECT 1 FROM t_user WHERE email=lower($1) AND id<>$2)"
		}
		result, err = db.ExecContext(ctx, query, name, id, hash)
	case "bind":
		if !h.email.enabled() || email == "" {
			platform.Error(w, 400, "邮箱不可用")
			return
		}
		if !h.email.verify(w, "bind:"+email+":"+id, in.Code) {
			return
		}
		result, err = db.ExecContext(ctx, "UPDATE t_user SET email=$1 WHERE id=$2 AND password_hash=$3 AND NOT EXISTS (SELECT 1 FROM t_user WHERE lower(username)=$1 AND id<>$2)", email, id, hash)
	case "password", "reset":
		next, e := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
		if e != nil {
			platform.InternalError(w, e)
			return
		}
		if in.Purpose == "reset" {
			result, err = db.ExecContext(ctx, "UPDATE t_user SET password_hash=$1 WHERE id=$2 AND password_hash=$3 AND email=$4", string(next), id, hash, email)
		} else {
			result, err = db.ExecContext(ctx, "UPDATE t_user SET password_hash=$1 WHERE id=$2 AND password_hash=$3", string(next), id, hash)
		}
	default:
		platform.Error(w, 400, "操作无效")
		return
	}
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		platform.Error(w, 409, "用户名或邮箱已被占用")
		return
	}
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	if n, _ := result.RowsAffected(); n != 1 {
		platform.Error(w, 409, "账号信息已变化或邮箱已占用")
		return
	}
	if in.Purpose == "password" || in.Purpose == "reset" {
		h.app.RevokeUser(id)
	}
	w.WriteHeader(204)
}
