package database

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/jackc/pgx/v5"
)

func TestPoolConfig(t *testing.T) {
	cfg := config.DefaultServerConfig().Database
	cfg.Host = "::1"
	cfg.Username = "user+name@example"
	cfg.Database = "db name/&="
	cfg.Password = "sensitive:@/%"
	cfg.Port = 6543
	cfg.MaxConns = 7
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 2 * time.Hour
	cfg.MaxConnIdleTime = 15 * time.Minute
	cfg.HealthCheckPeriod = 17 * time.Second
	cfg.ConnectTimeout = 250 * time.Millisecond
	opts, err := poolConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	conn := opts.ConnConfig
	if conn.Host != cfg.Host || conn.Port != cfg.Port || conn.User != cfg.Username || conn.Database != cfg.Database || conn.Password != cfg.Password || conn.TLSConfig != nil {
		t.Fatal("connection settings did not round trip")
	}
	if strings.Contains(conn.ConnString(), "sensitive") {
		t.Fatal("password included in connection string")
	}
	if opts.MaxConns != cfg.MaxConns || opts.MinConns != cfg.MinConns || opts.MaxConnLifetime != cfg.MaxConnLifetime || opts.MaxConnIdleTime != cfg.MaxConnIdleTime || opts.HealthCheckPeriod != cfg.HealthCheckPeriod || conn.ConnectTimeout != cfg.ConnectTimeout {
		t.Fatal("pool parameters not applied")
	}
	cfg.Host = "db.example.org"
	cfg.SSLMode = "verify-full"
	opts, err = poolConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	tls := opts.ConnConfig.TLSConfig
	if tls == nil || tls.ServerName != cfg.Host || tls.InsecureSkipVerify {
		t.Fatal("invalid TLS settings")
	}
}

func TestNewPostgresFailure(t *testing.T) {
	cfg := config.DefaultServerConfig().Database
	cfg.MinConns = 0
	cfg.Host = t.TempDir()
	cfg.Password = "private-test-value"
	pool, err := NewPostgres(t.Context(), cfg)
	if pool != nil || err == nil || !strings.Contains(err.Error(), "ping postgres") || strings.Contains(err.Error(), cfg.Password) {
		t.Fatal("expected safe startup ping failure on missing socket")
	}
	cfg.HealthCheckPeriod = 0
	if pool, err := NewPostgres(t.Context(), cfg); pool != nil || err == nil || !strings.Contains(err.Error(), "database.health_check_period") {
		t.Fatal("expected configuration validation error")
	}
}

// Set MO_TEST_PG_SOCKET to the socket directory of a disposable PostgreSQL cluster.
func TestPostgresTransactions(t *testing.T) {
	socket := os.Getenv("MO_TEST_PG_SOCKET")
	if socket == "" {
		t.Skip("MO_TEST_PG_SOCKET not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cfg := config.DefaultServerConfig().Database
	cfg.Host = socket
	cfg.Database = "postgres"
	// Keep the temporary table on a single session.
	cfg.MinConns, cfg.MaxConns = 0, 1
	pool, err := NewPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "CREATE TEMP TABLE mo_tx_test (id integer)"); err != nil {
		t.Fatal(err)
	}
	if err := WithTx(ctx, pool, func(ctx context.Context) error {
		_, err := Executor(ctx, pool).Exec(ctx, "INSERT INTO mo_tx_test VALUES ($1)", 1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	abort := errors.New("rollback requested")
	err = WithTx(ctx, pool, func(ctx context.Context) error {
		if _, err := Executor(ctx, pool).Exec(ctx, "INSERT INTO mo_tx_test VALUES (2)"); err != nil {
			return err
		}
		return WithTx(ctx, pool, func(inner context.Context) error {
			if Executor(inner, pool) != Executor(ctx, pool) {
				return errors.New("nested call changed transaction")
			}
			if _, err := Executor(inner, pool).Exec(inner, "INSERT INTO mo_tx_test VALUES (3)"); err != nil {
				return err
			}
			return abort
		})
	})
	if !errors.Is(err, abort) {
		t.Fatalf("rollback error: %v", err)
	}
	opts := pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadOnly}
	var iso, readOnly string
	var count int
	err = WithTxOptions(ctx, pool, opts, func(ctx context.Context) error {
		return Executor(ctx, pool).QueryRow(ctx, "SELECT current_setting('transaction_isolation'), current_setting('transaction_read_only'), count(*) FROM mo_tx_test").Scan(&iso, &readOnly, &count)
	})
	if err != nil {
		t.Fatal(err)
	}
	if iso != "serializable" || readOnly != "on" || count != 1 {
		t.Fatalf("isolation=%s readOnly=%s rows=%d", iso, readOnly, count)
	}
}
