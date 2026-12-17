package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	RequestIDKey = "X-Request-ID"
	UserIDKey    = "user_id"
	RoleKey      = "user_role"
)

// RequestIDMiddleware propagates the client's X-Request-ID when it is a canonical UUID and
// generates a new one otherwise, so unvalidated input never reaches logs or responses.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader(RequestIDKey)
		if !isCanonicalUUID(rid) {
			rid = uuid.NewString()
		}

		c.Set(RequestIDKey, rid)
		c.Header(RequestIDKey, rid)
		c.Next()
	}
}

// isCanonicalUUID accepts only the 36-character hyphenated form; uuid.Parse alone would also
// accept the urn:uuid:, braced and bare-hex variants.
func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	_, err := uuid.Parse(s)
	return err == nil
}
