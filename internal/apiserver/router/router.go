package router

import (
	"log/slog"
	"time"

	"github.com/ForbiddenR/mo-system/internal/apiserver/handler"
	"github.com/ForbiddenR/mo-system/internal/apiserver/middleware"
	"github.com/ForbiddenR/mo-system/internal/apiserver/response"
	"github.com/gin-gonic/gin"
)

func New(log *slog.Logger, db handler.Pinger, probeTimeout time.Duration) *gin.Engine {
	r := gin.New()
	r.RedirectTrailingSlash = false
	r.HandleMethodNotAllowed = true
	r.Use(middleware.RequestID, middleware.AccessLogger(log), middleware.Recovery(log))
	r.NoRoute(func(c *gin.Context) { response.Fail(c, response.NotFound) })
	r.NoMethod(func(c *gin.Context) { response.Fail(c, response.MethodNotAllowed) })
	r.GET("/healthz", handler.Health)
	r.GET("/readyz", handler.Ready(db, probeTimeout))
	return r
}
