package httpx

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Limiter is a fixed-window counter per key. In memory, so enough for one API instance.
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*window
}

type window struct {
	start time.Time
	n     int
}

func NewLimiter(max int, w time.Duration) *Limiter {
	return &Limiter{max: max, window: w, hits: map[string]*window{}}
}

// Allow counts one hit for key and reports whether it is within the limit.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	w := l.hits[key]
	if w == nil || now.Sub(w.start) > l.window {
		if len(l.hits) > 10000 {
			l.hits = map[string]*window{}
		}
		l.hits[key] = &window{start: now, n: 1}
		return true
	}
	w.n++
	return w.n <= l.max
}

func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}

// PerUser limits an authenticated route by user. Use it behind the auth middleware.
func PerUser(l *Limiter, message string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.Allow(UserID(c).String()) {
			Fail(c, http.StatusTooManyRequests, "rate_limited", message)
			return
		}
		c.Next()
	}
}
