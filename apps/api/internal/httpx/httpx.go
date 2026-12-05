// Package httpx holds small helpers shared by the HTTP handlers.
package httpx

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Fail writes a JSON error with a stable machine code and a human message.
func Fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

const userKey = "user_id"

func SetUser(c *gin.Context, id uuid.UUID) { c.Set(userKey, id) }

// UserID returns the authenticated user; only call it behind the auth middleware.
func UserID(c *gin.Context) uuid.UUID {
	v, _ := c.Get(userKey)
	id, _ := v.(uuid.UUID)
	return id
}
