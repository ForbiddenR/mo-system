package handler

import (
	"context"
	"time"

	"github.com/ForbiddenR/mo-system/internal/apiserver/response"
	"github.com/gin-gonic/gin"
)

type Pinger interface {
	Ping(context.Context) error
}

func Health(c *gin.Context) {
	response.Success(c, gin.H{"status": "ok"})
}

func Ready(db Pinger, timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			response.Fail(c, response.Unavailable)
			return
		}
		response.Success(c, gin.H{"status": "ready"})
	}
}
