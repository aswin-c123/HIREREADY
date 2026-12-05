package auth

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
)

type Handlers struct {
	Q       *gen.Queries
	limiter *limiter
}

func NewHandlers(q *gen.Queries) *Handlers {
	return &Handlers{Q: q, limiter: newLimiter(10, 15*time.Minute)}
}

// PublicUser is the user as the web app sees it: never the password hash.
type PublicUser struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

func public(u gen.User) PublicUser {
	return PublicUser{ID: u.ID.String(), Email: u.Email, Name: u.Name, Timezone: u.Timezone}
}

type registerReq struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Timezone string `json:"timezone"`
}

func (h *Handlers) Register(c *gin.Context) {
	var r registerReq
	if err := c.ShouldBindJSON(&r); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "invalid", "Invalid request")
		return
	}
	r.Email = strings.TrimSpace(r.Email)
	r.Name = strings.TrimSpace(r.Name)
	if _, err := mail.ParseAddress(r.Email); err != nil || len(r.Email) > 254 {
		httpx.Fail(c, http.StatusBadRequest, "invalid_email", "Enter a valid email address")
		return
	}
	if len(r.Password) < 8 || len(r.Password) > 128 {
		httpx.Fail(c, http.StatusBadRequest, "weak_password", "Use 8 to 128 characters for your password")
		return
	}
	if r.Name == "" || len(r.Name) > 80 {
		httpx.Fail(c, http.StatusBadRequest, "invalid_name", "Enter your name")
		return
	}
	hash, err := HashPassword(r.Password)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, "internal", "Could not create the account")
		return
	}
	u, err := h.Q.CreateUser(c, gen.CreateUserParams{Email: r.Email, Name: r.Name, PasswordHash: &hash, AuthProvider: "credentials"})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		httpx.Fail(c, http.StatusConflict, "email_taken", "An account with this email already exists")
		return
	}
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, "internal", "Could not create the account")
		return
	}
	if tz := validTimezone(r.Timezone); tz != "" {
		_ = h.Q.UpdateUserTimezone(c, gen.UpdateUserTimezoneParams{ID: u.ID, Timezone: tz})
		u.Timezone = tz
	}
	c.JSON(http.StatusCreated, gin.H{"user": public(u)})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handlers) Login(c *gin.Context) {
	var r loginReq
	if err := c.ShouldBindJSON(&r); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "invalid", "Invalid request")
		return
	}
	key := strings.ToLower(strings.TrimSpace(r.Email))
	if !h.limiter.allow(key) {
		httpx.Fail(c, http.StatusTooManyRequests, "rate_limited", "Too many attempts, try again in 15 minutes")
		return
	}
	u, err := h.Q.GetUserByEmail(c, key)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && u.PasswordHash == nil) {
		_, _ = CheckPassword(r.Password, dummyHash) // same work either way: no user enumeration by timing
		httpx.Fail(c, http.StatusUnauthorized, "bad_credentials", "Email or password is wrong")
		return
	}
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, "internal", "Could not sign in")
		return
	}
	ok, err := CheckPassword(r.Password, *u.PasswordHash)
	if err != nil || !ok {
		httpx.Fail(c, http.StatusUnauthorized, "bad_credentials", "Email or password is wrong")
		return
	}
	h.limiter.reset(key)
	c.JSON(http.StatusOK, gin.H{"user": public(u)})
}

func (h *Handlers) Me(c *gin.Context) {
	u, err := h.Q.GetUser(c, httpx.UserID(c))
	if err != nil {
		httpx.Fail(c, http.StatusUnauthorized, "unauthenticated", "Sign in to continue")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": public(u)})
}

func (h *Handlers) UpdateMe(c *gin.Context) {
	var r struct {
		Timezone string `json:"timezone"`
	}
	if err := c.ShouldBindJSON(&r); err != nil || validTimezone(r.Timezone) == "" {
		httpx.Fail(c, http.StatusBadRequest, "invalid_timezone", "Unknown timezone")
		return
	}
	if err := h.Q.UpdateUserTimezone(c, gen.UpdateUserTimezoneParams{ID: httpx.UserID(c), Timezone: r.Timezone}); err != nil {
		httpx.Fail(c, http.StatusInternalServerError, "internal", "Could not save")
		return
	}
	c.Status(http.StatusNoContent)
}

func validTimezone(tz string) string {
	if tz == "" || len(tz) > 64 {
		return ""
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return ""
	}
	return tz
}

var dummyHash, _ = HashPassword("not-a-real-password")

// limiter is a fixed-window counter per key (an email). Enough for one API instance.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*window
}

type window struct {
	start time.Time
	n     int
}

func newLimiter(max int, w time.Duration) *limiter {
	return &limiter{max: max, window: w, hits: map[string]*window{}}
}

func (l *limiter) allow(key string) bool {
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

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}
