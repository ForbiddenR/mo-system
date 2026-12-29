package middleware

import (
	"uuid"

	"github.com/ForbiddenR/mo-system/internal/apiserver/response"
	"github.com/gin-gonic/gin"
)

// RequestID generates a UUIDv7 independently of untrusted client headers.
func RequestID(c *gin.Context) {
	c.Header(response.RequestIDHeader, uuid.NewV7().String())
	c.Next()
}
