package database

import (
	"testing"
	"uuid"
)

func TestEventsMigration(t *testing.T) {
	ctx, pool, migrate, check := migrationChecks(t)
	migrate(3)
	instance, node := uuid.NewV7().String(), uuid.NewV7().String()
	check("INSERT INTO public.nodes(uid,name) VALUES ($1,'node') RETURNING TRUE", node)
	check(`INSERT INTO public.instances(uid,name,runtime,image,desired_state,restart_policy)
 VALUES ($1,'vm','container','example','Running','Always') RETURNING TRUE`, instance)
	migrate(4)
	check(`SELECT obj_description('public.events'::regclass,'pg_class') IS NOT NULL
 AND bool_and(col_description(attrelid,attnum) IS NOT NULL)
 FROM pg_attribute WHERE attrelid='public.events'::regclass AND attnum>0 AND NOT attisdropped`)
	check(`SELECT count(*)=6 AND bool_or(indexname='events_pkey')
 AND bool_or(indexname='idx_events_event_time')
 AND bool_or(indexname='idx_events_namespace')
 AND bool_or(indexname='idx_events_regarding')
 AND bool_or(indexname='idx_events_related' AND indexdef LIKE '% WHERE (related_uid IS NOT NULL)')
 AND bool_or(indexname='idx_events_created_at')
 FROM pg_indexes WHERE schemaname='public' AND tablename='events'`)

	const scheduled = `INSERT INTO public.events
 (uid,namespace,name,type,reason,message,event_time,source_component,
 regarding_api_version,regarding_kind,regarding_uid,regarding_name,regarding_namespace,
 related_api_version,related_kind,related_uid,related_name,related_namespace)
 VALUES ($1,'default','observed','Normal','Scheduled',$2,'2025-01-01 00:00:00Z','scheduler',
 'compute/v1','Instance',$3,'vm','default','compute/v1','Node',$4,'node','')
 ON CONFLICT (uid) DO NOTHING`
	first := uuid.NewV7().String()
	for i, msg := range []string{"scheduled", "retry"} {
		tag, err := pool.Exec(ctx, scheduled, first, msg, instance, node)
		if err != nil || tag.RowsAffected() != int64(1-i) {
			t.Fatalf("insert %d: %v %v", i, tag, err)
		}
	}
	check(`SELECT message='scheduled' AND labels='{}' AND annotations='{}' AND source_host=''
 AND created_at<>event_time FROM public.events WHERE uid=$1`, first)

	const zero = "'00000000-0000-0000-0000-000000000000'"
	for col, value := range map[string]string{
		"uid": zero, "name": "' '", "type": "'Unknown'", "reason": "''", "message": "' '", "source_component": "'invalid'",
		"labels": "'[]'", "annotations": "'null'", "regarding_namespace": "'other'", "regarding_api_version": "''",
		"regarding_kind": "''", "regarding_uid": zero, "regarding_name": "''", "related_api_version": "''",
		"related_kind": "''", "related_uid": zero, "related_name": "''", "related_namespace": "' '",
	} {
		_, err := pool.Exec(ctx, "UPDATE public.events SET "+col+"="+value)
		requireConstraint(t, err, "ck_events_"+col)
	}
	for _, col := range []string{"related_api_version", "related_kind", "related_uid", "related_name", "related_namespace"} {
		_, err := pool.Exec(ctx, "UPDATE public.events SET "+col+"=NULL")
		requireConstraint(t, err, "ck_events_related")
	}

	const nodeEvent = `INSERT INTO public.events
 (uid,name,type,reason,message,event_time,source_component,regarding_api_version,regarding_kind,regarding_uid,regarding_name)
 VALUES ($1,'observed',$2,'CustomReason','observed',$3::text::timestamptz,'agent','compute/v1','Node',$4,'node')
 RETURNING namespace='' AND regarding_namespace='' AND related_uid IS NULL`
	second, late := uuid.NewV7().String(), uuid.NewV7().String()
	check(nodeEvent, second, "Warning", "2025-01-01 00:00:00Z", node)
	check(nodeEvent, late, "Error", "2024-12-31 23:00:00Z", node)
	check("DELETE FROM public.instances WHERE uid=$1 RETURNING TRUE", instance)
	check("DELETE FROM public.nodes WHERE uid=$1 RETURNING TRUE", node)
	check(`SELECT regarding_name='vm' AND related_name='node' AND related_namespace=''
 FROM public.events WHERE regarding_uid=$1 AND related_uid=$2`, instance, node)
	check(`SELECT array_agg(uid ORDER BY event_time DESC,uid DESC)=
 ARRAY[GREATEST($2::uuid,$3::uuid),LEAST($2::uuid,$3::uuid),$4::uuid]
 FROM public.events WHERE regarding_uid=$1 OR related_uid=$1`, node, first, second, late)
	migrate(3)
	check(`SELECT to_regclass('public.events') IS NULL AND to_regclass('public.allocations') IS NOT NULL
 AND to_regclass('public.nodes') IS NOT NULL AND to_regclass('public.instances') IS NOT NULL`)
	migrate(4)
	check("SELECT count(*)=0 FROM public.events")
	migrate(0)
}
