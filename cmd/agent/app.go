package main

import (
	"context"
	"fmt"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/ForbiddenR/mo-system/internal/logger"
)

func run(ctx context.Context, configPath string) error {
	cfg, err := config.LoadAgent(configPath)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	log, closer, err := logger.New(cfg.Log)
	if err != nil {
		return fmt.Errorf("initialize logger: %w", err)
	}
	log = log.With("component", "agent", "node_name", cfg.Agent.Name)
	log.Info("starting agent")
	log.Info("agent started", "server_address", cfg.Server.Address)

	<-ctx.Done()

	log.Info("shutting down agent")
	log.Info("agent stopped")
	if err := closer.Close(); err != nil {
		return fmt.Errorf("close logger: %w", err)
	}
	return nil
}
