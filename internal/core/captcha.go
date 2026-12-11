package core

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"golang.org/x/time/rate"
)

const (
	captchaLogin    = "login"
	captchaRegister = "register"
	captchaTTL      = 3 * time.Minute
	captchaDigits   = 5
	maxCaptchas     = 512
)

type captchaChallenge struct {
	purpose string
	source  string
	answer  [sha256.Size]byte
	expires time.Time
	image   []byte
}

type captchaChallenges struct {
	mu        sync.Mutex
	entries   map[string]captchaChallenge
	nextSweep time.Time
	source    *keyedAuthLimit
	work      *rate.Limiter
}

func newCaptchaChallenges() *captchaChallenges {
	return &captchaChallenges{
		entries: make(map[string]captchaChallenge),
		source:  newKeyedAuthLimit(5, 10*time.Second),
		work:    rate.NewLimiter(4, 8),
	}
}

func (store *captchaChallenges) add(id string, item captchaChallenge, now time.Time) bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	if !now.Before(store.nextSweep) {
		for key, existing := range store.entries {
			if !now.Before(existing.expires) {
				delete(store.entries, key)
			}
		}
		store.nextSweep = now.Add(15 * time.Second)
	}
	if len(store.entries) >= maxCaptchas {
		return false
	}
	store.entries[id] = item
	return true
}

func (store *captchaChallenges) image(id, source string, now time.Time) []byte {
	store.mu.Lock()
	defer store.mu.Unlock()
	item, ok := store.entries[id]
	if !ok || item.source != source || !now.Before(item.expires) {
		return nil
	}
	return item.image
}

func (store *captchaChallenges) verify(id, answer, purpose, source string, now time.Time) bool {
	if len(id) != 32 {
		return false
	}
	store.mu.Lock()
	item, ok := store.entries[id]
	if ok && item.source == source && item.purpose == purpose {
		delete(store.entries, id)
	} else {
		ok = false
	}
	store.mu.Unlock()
	if !ok || !now.Before(item.expires) {
		return false
	}
	answer = strings.TrimSpace(answer)
	if len(answer) != captchaDigits {
		return false
	}
	sum := sha256.Sum256([]byte(answer))
	return subtle.ConstantTimeCompare(item.answer[:], sum[:]) == 1
}

func (h handlers) issueCaptcha(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	now := time.Now()
	source := h.clientIP(r)
	if !allowAuth(w, h.captcha.source, source, now) {
		return
	}
	var input struct {
		Purpose string `json:"purpose"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	if !platform.Decode(w, r, &input) {
		return
	}
	switch input.Purpose {
	case captchaLogin:
	case captchaRegister:
		if h.app.RegistrationClosed {
			platform.Error(w, http.StatusForbidden, "当前未开放注册")
			return
		}
	default:
		platform.Error(w, http.StatusBadRequest, "验证码用途不合法")
		return
	}
	if !h.captcha.work.AllowN(now, 1) {
		authThrottled(w, time.Second)
		return
	}

	number, err := rand.Int(rand.Reader, big.NewInt(100_000))
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	answer := fmt.Sprintf("%0*d", captchaDigits, number.Int64())
	pixels, err := renderCaptcha(answer)
	if err != nil {
		platform.InternalError(w, err)
		return
	}
	var randomID [16]byte
	rand.Read(randomID[:])
	id := hex.EncodeToString(randomID[:])
	if !h.captcha.add(id, captchaChallenge{
		purpose: input.Purpose,
		source:  source,
		answer:  sha256.Sum256([]byte(answer)),
		expires: now.Add(captchaTTL),
		image:   pixels,
	}, now) {
		authThrottled(w, 15*time.Second)
		return
	}
	platform.JSON(w, http.StatusOK, map[string]string{"id": id, "imageUrl": "/api/auth/captcha/" + id})
}

func (h handlers) captchaImage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	data := h.captcha.image(r.PathValue("id"), h.clientIP(r), time.Now())
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	} else {
		w.WriteHeader(http.StatusOK)
	}
}

func (h handlers) verifyCaptcha(w http.ResponseWriter, input credentials, purpose, source string) bool {
	if input.CaptchaID == "" || input.CaptchaAnswer == "" {
		captchaRequired(w, http.StatusForbidden, "请输入图形验证码")
		return false
	}
	if !h.captcha.verify(input.CaptchaID, input.CaptchaAnswer, purpose, source, time.Now()) {
		captchaRequired(w, http.StatusForbidden, "验证码错误或已过期，请换一张")
		return false
	}
	return true
}

func captchaRequired(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Cache-Control", "no-store")
	platform.JSON(w, status, map[string]string{"code": "captcha_required", "message": message})
}
