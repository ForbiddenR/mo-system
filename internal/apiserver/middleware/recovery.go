package middleware

import (
	"log/slog"
	"runtime/debug"

	"github.com/ForbiddenR/mo-system/internal/apiserver/response"
	"github.com/gin-gonic/gin"
)

func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recover() == nil {
				return
			}
			// Panic values can contain credentials or request data.
			log.ErrorContext(c.Request.Context(), "http handler panic",
				"request_id", c.Writer.Header().Get(response.RequestIDHeader),
				"stack", string(debug.Stack()))
			if c.Writer.Written() {
				c.Abort()
				return
			}
			response.Fail(c, response.InternalError)
		}()
		c.Next()
	}
}
