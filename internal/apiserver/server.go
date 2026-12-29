package apiserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/ForbiddenR/mo-system/internal/apiserver/router"
	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	server          *http.Server
	shutdownTimeout time.Duration
}

// NewServer borrows the logger and database pool. The caller closes them after Shutdown.
func NewServer(cfg config.HTTPConfig, logger *slog.Logger, pool *pgxpool.Pool) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if logger == nil || pool == nil {
		return nil, errors.New("HTTP server requires a logger and database pool")
	}
	gin.SetMode(cfg.Mode)
	log := logger.With("component", "http")
	// Leave time to write a 503 response if the database is unresponsive.
	timeout := min(2*time.Second, cfg.WriteTimeout/2)
	return &Server{
		server: &http.Server{
			Addr:              net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))),
			Handler:           router.New(log, pool, timeout),
			ReadTimeout:       cfg.ReadTimeout,
			ReadHeaderTimeout: cfg.ReadHeaderTimeout,
			WriteTimeout:      cfg.WriteTimeout,
			IdleTimeout:       cfg.IdleTimeout,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
		},
		shutdownTimeout: cfg.ShutdownTimeout,
	}, nil
}

func (s *Server) Start() error {
	err := s.server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.shutdownTimeout)
	defer cancel()
	return s.server.Shutdown(ctx)
}
