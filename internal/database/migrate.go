package database

import (
	"context"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/ForbiddenR/mo-system/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/tern/v2/migrate"
)

const versionTable = "public.schema_migrations"

type SchemaVersion struct {
	Current int32
	Latest  int32
}

// Validate the sequence before tern uses the migration numbers as array indices.
func latestVersion(files fs.FS) (int32, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return 0, err
	}
	seen := make(map[int]bool)
	for _, entry := range entries {
		path := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(path, ".sql") {
			continue
		}
		prefix, name, _ := strings.Cut(strings.TrimSuffix(path, ".sql"), "_")
		n, err := strconv.Atoi(prefix)
		if err != nil || n < 1 || prefix != fmt.Sprintf("%03d", n) || name == "" {
			return 0, fmt.Errorf("invalid migration filename %q, expected 001_name.sql", path)
		}
		if seen[n] {
			return 0, fmt.Errorf("duplicate migration %d", n)
		}
		seen[n] = true
	}
	for n := 1; n <= len(seen); n++ {
		if !seen[n] {
			return 0, fmt.Errorf("missing migration %d", n)
		}
	}
	return int32(len(seen)), nil
}

// Read-only callers must not initialize tern, which can create or alter its table.
func readVersion(ctx context.Context, db DBTX, files fs.FS) (SchemaVersion, error) {
	var v SchemaVersion
	latest, err := latestVersion(files)
	if err != nil {
		return v, err
	}
	v.Latest = latest
	var exists bool
	if err := db.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", versionTable).Scan(&exists); err != nil {
		return v, err
	}
	if !exists {
		return v, nil
	}
	// The scalar subquery rejects multiple rows; NULL fails the non-null scan.
	if err := db.QueryRow(ctx, "SELECT (SELECT version FROM "+versionTable+")").Scan(&v.Current); err != nil {
		return v, err
	}
	if v.Current < 0 {
		return v, fmt.Errorf("invalid database version %d", v.Current)
	}
	return v, nil
}

func CheckSchema(ctx context.Context, db DBTX) error {
	v, err := readVersion(ctx, db, migrations.Files)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if v.Current < v.Latest {
		return fmt.Errorf("database version %d is behind server version %d; run mo-migrate up", v.Current, v.Latest)
	}
	if v.Current > v.Latest {
		return fmt.Errorf("database version %d is newer than server version %d; use a compatible server", v.Current, v.Latest)
	}
	return nil
}

// Migrate uses a dedicated session so cancellation cannot leave a pooled connection locked.
func Migrate(ctx context.Context, cfg config.DatabaseConfig, command string, target int32) (SchemaVersion, error) {
	return runMigrations(ctx, cfg, migrations.Files, command, target)
}

func runMigrations(ctx context.Context, cfg config.DatabaseConfig, files fs.FS, command string, target int32) (SchemaVersion, error) {
	opts, err := poolConfig(cfg)
	if err != nil {
		return SchemaVersion{}, err
	}
	conn, err := pgx.ConnectConfig(ctx, opts.ConnConfig)
	if err != nil {
		return SchemaVersion{}, fmt.Errorf("connect to postgres: %w", err)
	}
	defer conn.Close(context.Background())
	if command != "status" {
		// Serialize relative target selection (down) as well as execution.
		// Closing this dedicated session releases the advisory lock.
		if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended('mo-system:migrate', 0))"); err != nil {
			return SchemaVersion{}, err
		}
	}
	v, err := readVersion(ctx, conn, files)
	if err != nil || command == "status" {
		return v, err
	}
	if v.Current > v.Latest {
		return v, fmt.Errorf("database version %d exceeds latest embedded version %d", v.Current, v.Latest)
	}
	switch command {
	case "up":
		target = v.Latest
	case "down":
		if v.Current == 0 {
			return v, fmt.Errorf("already at version 0")
		}
		target = v.Current - 1
	case "goto":
		if target < 0 || target > v.Latest {
			return v, fmt.Errorf("target version must be between 0 and %d", v.Latest)
		}
	default:
		return v, fmt.Errorf("unknown migration command %q", command)
	}
	if target == v.Current {
		return v, nil
	}
	m, err := migrate.NewMigrator(ctx, conn, versionTable)
	if err != nil {
		return v, err
	}
	if err := m.LoadMigrations(files); err != nil {
		return v, err
	}
	if err := m.MigrateTo(ctx, target); err != nil {
		return v, err
	}
	v.Current = target
	return v, nil
}
