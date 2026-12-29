// Package database provides the PostgreSQL pool and transaction helpers.
package database

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPostgres returns a pool after a successful startup ping. The caller owns Close.
func NewPostgres(ctx context.Context, cfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	opts, err := poolConfig(cfg)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

func poolConfig(cfg config.DatabaseConfig) (*pgxpool.Config, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	// Parse the host and SSL mode together so pgx builds the correct TLS settings.
	// Assign the password separately to keep it out of the connection string.
	params := url.Values{
		"host":    {cfg.Host},
		"port":    {strconv.Itoa(int(cfg.Port))},
		"user":    {cfg.Username},
		"dbname":  {cfg.Database},
		"sslmode": {cfg.SSLMode},
	}
	// PostgreSQL URIs treat + as a literal character, not a space.
	query := strings.ReplaceAll(params.Encode(), "+", "%20")
	opts, err := pgxpool.ParseConfig("postgresql:///?" + query)
	if err != nil {
		return nil, fmt.Errorf("parse postgres configuration: %w", err)
	}
	opts.ConnConfig.Password = cfg.Password
	opts.ConnConfig.ConnectTimeout = cfg.ConnectTimeout
	opts.MaxConns = cfg.MaxConns
	opts.MinConns = cfg.MinConns
	opts.MaxConnLifetime = cfg.MaxConnLifetime
	opts.MaxConnIdleTime = cfg.MaxConnIdleTime
	opts.HealthCheckPeriod = cfg.HealthCheckPeriod
	return opts, nil
}
