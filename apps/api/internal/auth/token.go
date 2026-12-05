package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"hireready/api/internal/httpx"
)

const (
	Issuer   = "hireready-web"
	Audience = "hireready-api"
)

// Verify checks an HS256 token minted by apps/web and returns its user id.
func Verify(secret []byte, raw string) (uuid.UUID, error) {
	claims := jwt.RegisteredClaims{}
	tok, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(Issuer), jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(), jwt.WithLeeway(10*time.Second))
	if err != nil || !tok.Valid {
		return uuid.Nil, errors.New("invalid token")
	}
	return uuid.Parse(claims.Subject)
}

// Mint is used by tests and tools; apps/web mints the same shape in TypeScript.
func Mint(secret []byte, user uuid.UUID, ttl time.Duration) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: user.String(), Issuer: Issuer, Audience: jwt.ClaimStrings{Audience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}).SignedString(secret)
}

// Required rejects requests without a valid Bearer token.
func Required(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		raw, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || raw == "" {
			httpx.Fail(c, http.StatusUnauthorized, "unauthenticated", "Sign in to continue")
			return
		}
		id, err := Verify(secret, raw)
		if err != nil {
			httpx.Fail(c, http.StatusUnauthorized, "unauthenticated", "Your session has expired, sign in again")
			return
		}
		httpx.SetUser(c, id)
		c.Next()
	}
}

// Internal allows only server-to-server calls from apps/web (register, login).
func Internal(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		got := c.GetHeader("X-Internal-Auth")
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
			httpx.Fail(c, http.StatusForbidden, "forbidden", "Not allowed")
			return
		}
		c.Next()
	}
}
