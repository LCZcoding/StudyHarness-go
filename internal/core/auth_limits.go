package core

import (
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"golang.org/x/time/rate"
)

// Use a normal bcrypt workload for an unknown username too.
const missingUserHash = "$2a$10$7EqJtq98hPqEX7fNZaFWoO5uIArLjgmihnmV8b/36.cKAXKgPJLa."

const (
	authBucketTTL     = 10 * time.Minute
	maxAuthKeys       = 4096
	loginCaptchaAfter = 3
)

type authLimits struct {
	loginIP, loginAccount, regIP *keyedAuthLimit
	work                         *rate.Limiter
}

func newAuthLimits() authLimits {
	return authLimits{
		loginIP:      newKeyedAuthLimit(10, 6*time.Second),
		loginAccount: newKeyedAuthLimit(5, 30*time.Second),
		regIP:        newKeyedAuthLimit(3, time.Minute),
		work:         rate.NewLimiter(4, 4),
	}
}

type authBucket struct {
	limiter     *rate.Limiter
	lastUsed    time.Time
	failures    int
	failedUntil time.Time
}

type keyedAuthLimit struct {
	mu       sync.Mutex
	buckets  map[string]*authBucket
	burst    int
	interval time.Duration
	sweepAt  time.Time
}

func (limit *keyedAuthLimit) challengeRequired(key string, now time.Time) bool {
	limit.mu.Lock()
	defer limit.mu.Unlock()
	bucket := limit.buckets[key]
	return bucket != nil && now.Before(bucket.failedUntil) && bucket.failures >= loginCaptchaAfter
}

func (limit *keyedAuthLimit) recordLoginFailure(key string, now time.Time) bool {
	limit.mu.Lock()
	defer limit.mu.Unlock()
	bucket := limit.buckets[key]
	if bucket == nil {
		return false
	}
	if !now.Before(bucket.failedUntil) {
		bucket.failures = 0
	}
	bucket.failures++
	bucket.failedUntil = now.Add(authBucketTTL)
	bucket.lastUsed = now
	return bucket.failures >= loginCaptchaAfter
}

func (limit *keyedAuthLimit) clearLoginFailures(key string) {
	limit.mu.Lock()
	defer limit.mu.Unlock()
	if bucket := limit.buckets[key]; bucket != nil {
		bucket.failures = 0
	}
}

func newKeyedAuthLimit(burst int, interval time.Duration) *keyedAuthLimit {
	return &keyedAuthLimit{buckets: make(map[string]*authBucket), burst: burst, interval: interval}
}

func (limit *keyedAuthLimit) allow(key string, now time.Time) (bool, time.Duration) {
	limit.mu.Lock()
	defer limit.mu.Unlock()

	if !now.Before(limit.sweepAt) {
		for key, bucket := range limit.buckets {
			if now.Sub(bucket.lastUsed) >= authBucketTTL {
				delete(limit.buckets, key)
			}
		}
		limit.sweepAt = now.Add(time.Minute)
	}
	bucket := limit.buckets[key]
	if bucket == nil {
		if len(limit.buckets) >= maxAuthKeys {
			return false, time.Minute
		}
		bucket = &authBucket{limiter: rate.NewLimiter(rate.Every(limit.interval), limit.burst)}
		limit.buckets[key] = bucket
	}
	if !bucket.limiter.AllowN(now, 1) {
		return false, limit.interval
	}
	bucket.lastUsed = now
	return true, 0
}

func allowAuth(w http.ResponseWriter, limit *keyedAuthLimit, key string, now time.Time) bool {
	allowed, retry := limit.allow(key, now)
	if !allowed {
		authThrottled(w, retry)
	}
	return allowed
}

func (limits authLimits) allowWork(w http.ResponseWriter, now time.Time) bool {
	if !limits.work.AllowN(now, 1) {
		authThrottled(w, time.Second)
		return false
	}
	return true
}

func authThrottled(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)))
	platform.Error(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后重试")
}

func decodeCredentials(w http.ResponseWriter, r *http.Request, input *credentials) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	return platform.Decode(w, r, input)
}

func (h handlers) clientIP(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	address := peer.Addr().Unmap().WithZone("")
	if address == h.app.HTTPSProxyIP.Unmap() {
		values := r.Header.Values("X-Real-IP")
		if len(values) == 1 {
			forwarded, err := netip.ParseAddr(strings.TrimSpace(values[0]))
			if err == nil && forwarded.Zone() == "" {
				address = forwarded.Unmap()
			}
		}
	}
	// Privacy addresses within an IPv6 subnet share the same limit.
	if address.Is6() {
		return netip.PrefixFrom(address, 64).Masked().String()
	}
	return address.String()
}
