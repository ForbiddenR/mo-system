package middleware

import (
	"log/slog"
	"time"

	"github.com/ForbiddenR/mo-system/internal/apiserver/response"
	"github.com/gin-gonic/gin"
)

func AccessLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		path := c.FullPath()
		if path == "" {
			path = "unmatched"
		}
		log.InfoContext(c.Request.Context(), "http request",
			"request_id", c.Writer.Header().Get(response.RequestIDHeader),
			"method", c.Request.Method, "path", path, "status", c.Writer.Status(),
			"duration_us", time.Since(start).Microseconds())
	}
}
