package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ForbiddenR/mo-system/internal/apiserver"
	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/ForbiddenR/mo-system/internal/database"
	"github.com/ForbiddenR/mo-system/internal/logger"
)

func run(ctx context.Context, configPath string) (err error) {
	cfg, err := config.LoadServer(configPath)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	log, closer, err := logger.New(cfg.Log)
	if err != nil {
		return fmt.Errorf("initialize logger: %w", err)
	}
	defer func() {
		if closeErr := closer.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close logger: %w", closeErr))
		}
	}()

	pool, err := database.NewPostgres(ctx, cfg.Database)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil
		}
		return fmt.Errorf("initialize database: %w", err)
	}
	defer pool.Close()
	checkCtx, cancel := context.WithTimeout(ctx, cfg.Database.ConnectTimeout)
	err = database.CheckSchema(checkCtx, pool)
	cancel()
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil
		}
		return fmt.Errorf("check database schema: %w", err)
	}

	server, err := apiserver.NewServer(cfg.Server, log, pool)
	if err != nil {
		return fmt.Errorf("initialize HTTP server: %w", err)
	}
	log.Info("starting HTTP server", "host", cfg.Server.Host, "port", cfg.Server.Port)
	return serve(ctx, server, log)
}

type httpServer interface {
	Start() error
	Shutdown(context.Context) error
}

func serve(ctx context.Context, server httpServer, log *slog.Logger) error {
	done := make(chan error, 1)
	go func() { done <- server.Start() }()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		log.Info("shutting down HTTP server")
	}

	// The signal context is already cancelled. Shutdown applies its own timeout.
	shutdownErr := server.Shutdown(context.WithoutCancel(ctx))
	if shutdownErr != nil {
		log.Error("HTTP shutdown failed", "error", shutdownErr)
		return fmt.Errorf("shutdown HTTP server: %w", shutdownErr)
	}
	if err := <-done; err != nil {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	log.Info("HTTP server stopped")
	return nil
}
