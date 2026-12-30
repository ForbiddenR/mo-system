package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"testing/fstest"
	"time"
	"uuid"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMigrationNumbers(t *testing.T) {
	for _, names := range [][]string{{"000_bad.sql"}, {"002_gap.sql"}, {"001_a.sql", "001_b.sql"}, {"init.sql"}, {"001_.sql"}, {"1_a.sql"}} {
		files := fstest.MapFS{}
		for _, name := range names {
			files[name] = &fstest.MapFile{}
		}
		if _, err := latestVersion(files); err == nil {
			t.Errorf("accepted %v", names)
		}
	}
	if n, err := latestVersion(fstest.MapFS{"embed.go": {}}); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func migrationDatabase(t *testing.T) (context.Context, config.DatabaseConfig, *pgxpool.Pool) {
	t.Helper()
	socket := os.Getenv("MO_TEST_PG_SOCKET")
	if socket == "" {
		t.Skip("MO_TEST_PG_SOCKET not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cfg := config.DefaultServerConfig().Database
	cfg.Host, cfg.Database, cfg.MinConns = socket, "postgres", 0
	admin, err := NewPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	cfg.Database = "mo_test_" + uuid.NewV7().String()
	name := pgx.Identifier{cfg.Database}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	pool, err := NewPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return ctx, cfg, pool
}

func TestPostgresMigrations(t *testing.T) {
	ctx, cfg, pool := migrationDatabase(t)
	files := fstest.MapFS{
		"001_probe.sql": {Data: []byte("CREATE TABLE probe (id integer);\n---- create above / drop below ----\nDROP TABLE probe;")},
		"002_add.sql":   {Data: []byte("INSERT INTO probe VALUES (1);\n---- create above / drop below ----\nDELETE FROM probe;")},
	}
	check := func(cmd string, target, current int32) {
		t.Helper()
		v, err := runMigrations(ctx, cfg, files, cmd, target)
		if err != nil || v.Current != current || v.Latest != int32(len(files)) {
			t.Fatalf("%s %d: %+v %v", cmd, target, v, err)
		}
	}
	check("status", 0, 0)
	var exists bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('public.schema_migrations') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("status modified schema", err)
	}
	for _, cmd := range []string{"down", "goto"} {
		if _, err := runMigrations(ctx, cfg, files, cmd, 3); err == nil {
			t.Errorf("accepted invalid %s", cmd)
		}
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := runMigrations(ctx, cfg, files, "up", 0); results <- err }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	check("up", 0, 2)
	count := func(want int) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM probe").Scan(&n); err != nil || n != want {
			t.Fatalf("rows=%d want=%d err=%v", n, want, err)
		}
	}
	count(1)
	check("down", 0, 1)
	count(0)
	check("goto", 2, 2)
	count(1)
	files["003_fail.sql"] = &fstest.MapFile{Data: []byte("INSERT INTO probe VALUES (2); SELECT 1/0;")}
	if _, err := runMigrations(ctx, cfg, files, "up", 0); err == nil {
		t.Fatal("expected failure")
	}
	check("status", 0, 2)
	count(1)
	if _, err := runMigrations(ctx, cfg, fstest.MapFS{}, "up", 0); err == nil {
		t.Fatal("old build accepted newer schema")
	}
	check("goto", 0, 0)
	if err := pool.QueryRow(ctx, "SELECT to_regclass('public.probe') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("rollback failed", err)
	}
}

func migrationChecks(t *testing.T) (context.Context, *pgxpool.Pool, func(int32), func(string, ...any)) {
	t.Helper()
	ctx, cfg, pool := migrationDatabase(t)
	migrate := func(target int32) {
		t.Helper()
		v, err := Migrate(ctx, cfg, "goto", target)
		if err != nil || v.Current != target {
			t.Fatalf("goto %d: %+v %v", target, v, err)
		}
	}
	check := func(query string, args ...any) {
		t.Helper()
		var ok bool
		if err := pool.QueryRow(ctx, query, args...).Scan(&ok); err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", query, ok, err)
		}
	}
	return ctx, pool, migrate, check
}

func requireConstraint(t *testing.T, err error, want string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != want {
		t.Fatalf("expected constraint %s, got %v", want, err)
	}
}
