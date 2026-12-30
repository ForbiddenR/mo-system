package database

import (
	"testing"
	"uuid"
)

func TestInstancesMigration(t *testing.T) {
	ctx, pool, migrate, check := migrationChecks(t)
	reject := func(constraint, sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		requireConstraint(t, err, constraint)
	}
	migrate(1)
	node := uuid.NewV7().String()
	check("INSERT INTO public.nodes(uid,name) VALUES ($1,'node-01') RETURNING TRUE", node)
	migrate(2)
	check(`SELECT obj_description('public.instances'::regclass,'pg_class') IS NOT NULL
    AND bool_and(col_description(attrelid,attnum) IS NOT NULL)
    FROM pg_attribute WHERE attrelid='public.instances'::regclass AND attnum>0 AND NOT attisdropped`)
	check(`SELECT count(*)=6 AND bool_or(indexname='instances_pkey')
    AND bool_or(indexname='uk_instances_namespace_name')
    AND bool_or(indexname='idx_instances_node_uid')
    AND bool_or(indexname='idx_instances_phase')
    AND bool_or(indexname='idx_instances_schedulable' AND indexdef LIKE '%(created_at, uid) WHERE %')
    AND bool_or(indexname='idx_instances_labels' AND indexdef LIKE '% USING gin (labels)')
    FROM pg_indexes WHERE schemaname='public' AND tablename='instances'`)

	const insert = `INSERT INTO public.instances(uid,name,runtime,image,desired_state,restart_policy)
    VALUES ($1,'app','container','example','Running','Always')`
	check(insert+` RETURNING namespace='default' AND phase='Pending' AND node_uid IS NULL AND node_name IS NULL
    AND resource_version=1 AND generation=1 AND observed_generation=0 AND restart_count=0
    AND labels='{}' AND annotations='{}' AND node_selector='{}' AND runtime_config='{}'
    AND addresses='[]' AND conditions='[]' AND reason='' AND message=''
    AND runtime_id IS NULL AND started_at IS NULL AND finished_at IS NULL AND exit_code IS NULL
    AND deletion_time IS NULL AND created_at=updated_at`, uuid.NewV7().String())
	reject("uk_instances_namespace_name", insert, uuid.NewV7().String())

	const update = "UPDATE public.instances SET "
	for col, value := range map[string]string{
		"uid": "'00000000-0000-0000-0000-000000000000'", "namespace": "' '", "name": "''",
		"resource_version": "0", "generation": "0", "observed_generation": "2", "restart_count": "-1",
		"phase": "'Invalid'", "runtime": "'Invalid'", "desired_state": "'Invalid'", "restart_policy": "'Invalid'", "image": "' '",
		"labels": "'[]'", "annotations": "'[]'", "runtime_config": "'[]'", "node_selector": "'[]'", "conditions": "'{}'", "addresses": "'{}'",
	} {
		reject("ck_instances_"+col, update+col+"="+value)
	}
	for _, suffix := range []string{"cpu_milli", "memory_bytes", "disk_bytes", "gpu"} {
		request, limit, usage := "request_"+suffix, "limit_"+suffix, "usage_"+suffix
		check("SELECT " + request + "=0 AND " + limit + "=0 AND " + usage + "=0 FROM public.instances")
		for _, col := range []string{request, limit, usage} {
			reject("ck_instances_"+col, update+col+"=-1")
		}
		check(update + request + "=2 RETURNING " + limit + "=0")
		reject("ck_instances_"+limit, update+limit+"=1")
	}
	for _, runtime := range []string{"kvm", "firecracker"} {
		reject("ck_instances_vm_memory", update+"runtime=$1,request_memory_bytes=0,limit_memory_bytes=0", runtime)
		reject("ck_instances_vm_memory", update+"runtime=$1,limit_memory_bytes=3", runtime)
		check(update+`runtime=$1, runtime_config='{"vcpus":2}', limit_memory_bytes=request_memory_bytes RETURNING TRUE`, runtime)
	}
	reject("ck_instances_binding", update+"node_uid=$1", node)
	reject("ck_instances_binding", update+"node_name='node-01'")
	reject("ck_instances_binding", update+"node_uid=$1,node_name=' '", node)
	const bind = update + "node_uid=$1,node_name='node-01'"
	reject("fk_instances_nodes", bind, uuid.NewV7().String())
	check(bind+" RETURNING TRUE", node)
	reject("fk_instances_nodes", "DELETE FROM public.nodes WHERE uid=$1", node)
	check(update + "node_uid=NULL,node_name=NULL RETURNING TRUE")
	check(`INSERT INTO public.instances(uid,namespace,name,runtime,desired_state,restart_policy,runtime_config)
    VALUES ($1,'other','app','process','Stopped','Never','{"command":"example"}') RETURNING image=''`, uuid.NewV7().String())
	migrate(1)
	check("SELECT to_regclass('public.instances') IS NULL AND EXISTS (SELECT FROM public.nodes WHERE uid=$1)", node)
	migrate(2)
	check("SELECT count(*)=0 FROM public.instances")
	migrate(0)
}
