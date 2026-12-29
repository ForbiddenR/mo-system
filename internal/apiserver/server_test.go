package apiserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNewServer(t *testing.T) {
	cfg := config.DefaultServerConfig().Server
	cfg.Host = "::1"
	log := slog.New(slog.DiscardHandler)
	if _, err := NewServer(cfg, log, nil); err == nil {
		t.Fatal("accepted nil pool")
	}
	opts, err := pgxpool.ParseConfig("postgresql://localhost/postgres?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	opts.MinConns = 0
	pool, err := pgxpool.NewWithConfig(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s, err := NewServer(cfg, log, pool)
	if err != nil {
		t.Fatal(err)
	}
	h := s.server
	if h.Addr != "[::1]:8080" || h.Handler == nil || h.ReadTimeout != cfg.ReadTimeout || h.ReadHeaderTimeout != cfg.ReadHeaderTimeout || h.WriteTimeout != cfg.WriteTimeout || h.IdleTimeout != cfg.IdleTimeout || s.shutdownTimeout != cfg.ShutdownTimeout {
		t.Fatal("incorrect HTTP server configuration")
	}
	if err := s.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatalf("closed server: %v", err)
	}
}

func TestShutdownDrainsRequests(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	h := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		}
	})}
	s := &Server{server: h, shutdownTimeout: 3 * time.Second}
	defer h.Close()
	served := make(chan error, 1)
	go func() { served <- h.Serve(listener) }()
	result := make(chan error, 1)
	go func() {
		client := http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get("http://" + listener.Addr().String())
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				err = errors.New("bad status")
			}
		}
		result <- err
	}()
	select {
	case <-started:
	case err := <-result:
		t.Fatalf("request never arrived: %v", err)
	case <-time.After(6 * time.Second):
		t.Fatal("request timed out")
	}
	stopped := make(chan error, 1)
	go func() { stopped <- s.Shutdown(context.Background()) }()
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		t.Fatal(err)
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}
