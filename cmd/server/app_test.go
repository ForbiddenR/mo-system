package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

type testServer struct {
	stop        chan struct{}
	shutdownErr error
}

func (s *testServer) Start() error {
	<-s.stop
	return nil
}

func (s *testServer) Shutdown(ctx context.Context) error {
	close(s.stop)
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.shutdownErr
}

func TestServeShutdown(t *testing.T) {
	for _, want := range []error{nil, context.DeadlineExceeded} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		server := &testServer{stop: make(chan struct{}), shutdownErr: want}
		err := serve(ctx, server, slog.New(slog.DiscardHandler))
		if !errors.Is(err, want) {
			t.Fatalf("shutdown returned %v, want %v", err, want)
		}
	}
}

func TestMissingConfig(t *testing.T) {
	if err := run(t.Context(), filepath.Join(t.TempDir(), "missing.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing config error, got %v", err)
	}
}
