package database

import (
	"testing"
	"uuid"
)

const reserveSQL = `INSERT INTO public.allocations
 (uid, namespace, name, instance_uid, instance_name, instance_generation, node_uid, node_name)
 VALUES ($1,'default',$2,$3,'vm',1,$4,'node')`

func TestAllocationsMigration(t *testing.T) {
	ctx, pool, migrate, check := migrationChecks(t)
	migrate(2)
	instance, node := uuid.NewV7().String(), uuid.NewV7().String()
	check("INSERT INTO public.nodes(uid,name) VALUES ($1,'node') RETURNING TRUE", node)
	check(`INSERT INTO public.instances(uid,name,runtime,image,desired_state,restart_policy)
 VALUES ($1,'vm','container','example','Running','Always') RETURNING TRUE`, instance)
	migrate(3)
	check(`SELECT obj_description('public.allocations'::regclass,'pg_class') IS NOT NULL
 AND bool_and(col_description(attrelid,attnum) IS NOT NULL)
 FROM pg_attribute WHERE attrelid='public.allocations'::regclass AND attnum>0 AND NOT attisdropped`)
	check(`SELECT count(*)=6 AND bool_or(indexname='allocations_pkey')
 AND bool_or(indexname='uk_allocations_namespace_name')
 AND bool_or(indexname='uk_allocations_active_instance')
 AND bool_or(indexname='idx_allocations_active_node' AND indexdef LIKE '% WHERE %')
 AND bool_or(indexname='idx_allocations_instance_history')
 AND bool_or(indexname='idx_allocations_node_history')
 FROM pg_indexes WHERE schemaname='public' AND tablename='allocations'`)
	check(reserveSQL+` RETURNING phase='Reserved' AND reserved_at=created_at AND bound_at IS NULL AND released_at IS NULL
 AND cpu_milli=0 AND memory_bytes=0 AND disk_bytes=0 AND gpu=0 AND resource_version=1 AND generation=1
 AND labels='{}' AND annotations='{}' AND reason='' AND message='' AND deletion_time IS NULL`, uuid.NewV7().String(), "first", instance, node)

	const update = "UPDATE public.allocations SET "
	const zero = "'00000000-0000-0000-0000-000000000000'"
	for col, value := range map[string]string{
		"uid": zero, "instance_uid": zero, "node_uid": zero, "namespace": "' '", "name": "''", "instance_name": "''", "node_name": "' '",
		"instance_generation": "0", "generation": "0", "resource_version": "0", "labels": "'[]'", "annotations": "'[]'",
		"phase": "'Invalid'", "cpu_milli": "-1", "memory_bytes": "-1", "disk_bytes": "-1", "gpu": "-1",
	} {
		_, err := pool.Exec(ctx, update+col+"="+value)
		requireConstraint(t, err, "ck_allocations_"+col)
	}
	for assignment, rule := range map[string]string{
		"phase='Bound'": "binding", "bound_at=now()": "binding", "phase='Released'": "release", "released_at=now()": "release",
		"phase='Bound',bound_at=reserved_at-interval '1 second'":                            "time_order",
		"phase='Released',released_at=reserved_at-interval '1 second'":                      "time_order",
		"phase='Released',bound_at=reserved_at+interval '1 second',released_at=reserved_at": "time_order",
	} {
		_, err := pool.Exec(ctx, update+assignment)
		requireConstraint(t, err, "ck_allocations_"+rule)
	}

	check(update + "cpu_milli=500,memory_bytes=1024,disk_bytes=2048,gpu=1 RETURNING TRUE")
	active := func() {
		t.Helper()
		_, err := pool.Exec(ctx, reserveSQL, uuid.NewV7().String(), "second", instance, uuid.NewV7().String())
		requireConstraint(t, err, "uk_allocations_active_instance")
		check(`SELECT sum(cpu_milli)=500 AND sum(memory_bytes)=1024 AND sum(disk_bytes)=2048 AND sum(gpu)=1
 FROM public.allocations WHERE node_uid=$1 AND phase IN ('Reserved','Bound','Releasing')`, node)
	}
	active()
	check(update + "phase='Bound',bound_at=now() RETURNING TRUE")
	active()
	check(update + "phase='Releasing',deletion_time=now() RETURNING TRUE")
	active()
	check(update + "phase='Released',released_at=now() RETURNING TRUE")
	_, err := pool.Exec(ctx, reserveSQL, uuid.NewV7().String(), "first", instance, node)
	requireConstraint(t, err, "uk_allocations_namespace_name")
	check(reserveSQL+" RETURNING TRUE", uuid.NewV7().String(), "second", instance, node)
	check(update + "disk_bytes=64,phase='Releasing' WHERE name='second' RETURNING TRUE")
	check(`SELECT sum(disk_bytes)=64 AND sum(cpu_milli)=0 FROM public.allocations
 WHERE node_uid=$1 AND phase IN ('Reserved','Bound','Releasing')`, node)
	check(update + "phase='Released',released_at=now() WHERE name='second' RETURNING bound_at IS NULL")
	check("DELETE FROM public.instances WHERE uid=$1 RETURNING TRUE", instance)
	check("DELETE FROM public.nodes WHERE uid=$1 RETURNING TRUE", node)
	check(`SELECT count(*)=2 AND bool_and(instance_name='vm' AND node_name='node' AND phase='Released')
 FROM public.allocations WHERE instance_uid=$1 AND node_uid=$2`, instance, node)
	migrate(2)
	check(`SELECT to_regclass('public.allocations') IS NULL AND to_regclass('public.nodes') IS NOT NULL
 AND to_regclass('public.instances') IS NOT NULL`)
	migrate(3)
	check("SELECT count(*)=0 FROM public.allocations")
	migrate(0)
}

func TestConcurrentAllocations(t *testing.T) {
	ctx, pool, migrate, check := migrationChecks(t)
	migrate(3)
	instance := uuid.NewV7().String()
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, name := range []string{"first", "second"} {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer conn.Release()
			select {
			case <-ctx.Done():
				results <- ctx.Err()
				return
			case <-start:
			}
			_, err := conn.Exec(ctx, reserveSQL, uuid.NewV7().String(), name, instance, uuid.NewV7().String())
			results <- err
		}()
	}
	close(start)
	successes := 0
	for range 2 {
		if err := <-results; err != nil {
			requireConstraint(t, err, "uk_allocations_active_instance")
		} else {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful reservations: %d", successes)
	}
	check("SELECT count(*)=1 FROM public.allocations WHERE instance_uid=$1", instance)
}
