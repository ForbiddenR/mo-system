package database

import (
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestNodesMigration(t *testing.T) {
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
	migrate(1)
	check(`SELECT obj_description('public.nodes'::regclass,'pg_class') IS NOT NULL
    AND bool_and(col_description(attrelid,attnum) IS NOT NULL)
    FROM pg_attribute WHERE attrelid='public.nodes'::regclass AND attnum>0 AND NOT attisdropped`)
	check(`SELECT count(*)=5
    AND bool_or(indexname='nodes_pkey')
    AND bool_or(indexname='uk_nodes_name')
    AND bool_or(indexname='idx_nodes_schedulable' AND indexdef LIKE '% WHERE %')
    AND bool_or(indexname='idx_nodes_last_heartbeat_time' AND indexdef LIKE '% WHERE %')
    AND bool_or(indexname='idx_nodes_labels' AND indexdef LIKE '% USING gin (labels)')
    FROM pg_indexes WHERE schemaname='public' AND tablename='nodes'`)
	check(`INSERT INTO public.nodes(uid,name) VALUES ($1,'node-01')
    RETURNING phase='Pending' AND NOT unschedulable AND last_heartbeat_time IS NULL
    AND deletion_time IS NULL AND created_at=updated_at AND resource_version=1 AND generation=1
    AND labels='{}' AND annotations='{}' AND node_info='{}'
    AND addresses='[]' AND runtimes='[]' AND conditions='[]'`, uuid.NewV7().String())
	for _, suffix := range []string{"cpu_milli", "memory_bytes", "disk_bytes", "gpu"} {
		capacity, reserved, usage, allocatable := "capacity_"+suffix, "reserved_"+suffix, "usage_"+suffix, "allocatable_"+suffix
		check("SELECT " + capacity + "=0 AND " + reserved + "=0 AND " + usage + "=0 AND " + allocatable + "=0 FROM public.nodes")
		check("UPDATE public.nodes SET " + capacity + "=8, " + reserved + "=2 RETURNING " + allocatable + "=6")
		check("UPDATE public.nodes SET " + capacity + "=1 RETURNING " + allocatable + "=0")
		for _, col := range []string{capacity, reserved, usage} {
			_, err := pool.Exec(ctx, "UPDATE public.nodes SET "+col+"=-1")
			requireNodeConstraint(t, err, "ck_nodes_"+col)
		}
	}
	for col, value := range map[string]string{
		"uid": "'00000000-0000-0000-0000-000000000000'", "name": `E' \t\n'`, "phase": "'Invalid'",
		"resource_version": "0", "generation": "0", "labels": "'[]'", "annotations": "'[]'", "node_info": "'[]'",
		"addresses": "'{}'", "conditions": "'{}'", "runtimes": "'{}'",
	} {
		_, err := pool.Exec(ctx, "UPDATE public.nodes SET "+col+"="+value)
		requireNodeConstraint(t, err, "ck_nodes_"+col)
	}
	check(`UPDATE public.nodes SET labels='{"region":"cn","gpu":"true"}',phase='Ready'
    RETURNING labels @> '{"region":"cn"}' AND labels ? 'gpu'`)
	check("UPDATE public.nodes SET deletion_time=now() RETURNING deletion_time IS NOT NULL")
	_, err := pool.Exec(ctx, "INSERT INTO public.nodes(uid,name) VALUES ($1,'node-01')", uuid.NewV7().String())
	requireNodeConstraint(t, err, "uk_nodes_name")
	migrate(0)
	check("SELECT to_regclass('public.nodes') IS NULL")
}

func requireNodeConstraint(t *testing.T, err error, want string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != want {
		t.Fatalf("expected constraint %s, got %v", want, err)
	}
}
