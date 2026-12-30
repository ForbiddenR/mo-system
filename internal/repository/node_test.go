package repository

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
	"uuid"

	v1 "github.com/ForbiddenR/mo-system/api/v1"
	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/ForbiddenR/mo-system/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func repositoryDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	socket := os.Getenv("MO_TEST_PG_SOCKET")
	if socket == "" {
		t.Skip("MO_TEST_PG_SOCKET not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cfg := config.DefaultServerConfig().Database
	cfg.Host, cfg.Database, cfg.MinConns = socket, "postgres", 0
	admin, err := database.NewPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	cfg.Database = "mo_repo_" + uuid.NewV7().String()
	name := pgx.Identifier{cfg.Database}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	if _, err := database.Migrate(ctx, cfg, "up", 0); err != nil {
		t.Fatal(err)
	}
	pool, err := database.NewPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return ctx, pool
}

func TestNodeCreateNil(t *testing.T) {
	if _, err := NewNodeRepository(nil).Create(t.Context(), nil); !errors.Is(err, ErrConstraintViolation) {
		t.Fatal(err)
	}
}

func TestNodeRepository(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	nodes := NewNodeRepository(pool)
	uid := uuid.NewV7()
	stamp := time.Date(2026, 1, 1, 1, 2, 3, 123456789, time.FixedZone("UTC+8", 8*3600))
	input := &v1.Node{
		Metadata: v1.ObjectMeta{UID: uid, Name: "node-01", Labels: map[string]string{"region": "cn"}, Annotations: map[string]string{"owner": "ops"},
			ResourceVersion: 9, Generation: 7, CreatedAt: stamp, UpdatedAt: stamp, DeletionTime: &stamp},
		Spec: v1.NodeSpec{Unschedulable: true, Reserved: v1.ResourceList{CPUMilli: 500, MemoryBytes: v1.GiB, DiskBytes: 2 * v1.GiB, GPU: 3}},
		Status: v1.NodeStatus{
			Phase: v1.NodeReady, LastHeartbeatTime: &stamp,
			Addresses:  []v1.NodeAddress{{Type: v1.NodeHostName, Address: "host"}},
			NodeInfo:   v1.NodeSystemInfo{Architecture: "amd64"},
			Runtimes:   []v1.RuntimeInfo{{Type: v1.RuntimeKVM, Ready: true}},
			Conditions: []v1.NodeCondition{{Type: v1.NodeConditionReady, Status: v1.ConditionUnknown, LastTransitionTime: stamp}},
			Resources: v1.ResourceStatus{
				Capacity:    v1.ResourceList{CPUMilli: 4000, MemoryBytes: 8 * v1.GiB, DiskBytes: 50 * v1.GiB, GPU: 1},
				Usage:       v1.ResourceList{CPUMilli: 100, MemoryBytes: 200, DiskBytes: 300, GPU: 1},
				Allocatable: v1.ResourceList{GPU: 99}, Allocated: v1.ResourceList{GPU: 88},
			},
		},
	}
	created, err := nodes.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if input.Status.Conditions[0].LastTransitionTime != stamp || input.Status.Phase != v1.NodeReady {
		t.Fatal("mutated input")
	}
	if created.Metadata.CreatedAt.IsZero() || created.Metadata.CreatedAt == stamp || created.Metadata.CreatedAt.Location() != time.UTC {
		t.Fatal("invalid creation time")
	}
	want := *input
	want.TypeMeta = v1.TypeMeta{APIVersion: "compute/v1", Kind: "Node"}
	want.Metadata.ResourceVersion, want.Metadata.Generation = 1, 1
	want.Metadata.CreatedAt, want.Metadata.UpdatedAt = created.Metadata.CreatedAt, created.Metadata.CreatedAt
	want.Metadata.DeletionTime = nil
	want.Status.Phase = v1.NodePending
	want.Status.LastHeartbeatTime = dbTimePtr(&stamp)
	want.Status.Conditions = []v1.NodeCondition{{Type: v1.NodeConditionReady, Status: v1.ConditionUnknown, LastTransitionTime: dbTime(stamp)}}
	want.Status.Resources.Allocatable = v1.ResourceList{CPUMilli: 3500, MemoryBytes: 7 * v1.GiB, DiskBytes: 48 * v1.GiB}
	want.Status.Resources.Allocated = v1.ResourceList{}
	if !reflect.DeepEqual(created, &want) {
		t.Fatalf("created %+v, want %+v", created, want)
	}
	if got, err := nodes.GetByUID(ctx, uid); err != nil || !reflect.DeepEqual(got, created) {
		t.Fatalf("by UID: %+v %v", got, err)
	}
	other := &v1.Node{Metadata: v1.ObjectMeta{UID: uuid.NewV7(), Name: "node-01"}}
	if _, err := nodes.Create(ctx, other); !errors.Is(err, ErrAlreadyExists) {
		t.Fatal(err)
	}
	other.Metadata.Name = "node-02"
	empty, err := nodes.Create(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Metadata.Labels == nil || empty.Metadata.Annotations == nil || empty.Status.Addresses == nil || empty.Status.Runtimes == nil || empty.Status.Conditions == nil || empty.Status.LastHeartbeatTime != nil {
		t.Fatalf("defaults: %+v", empty)
	}
	if _, err := nodes.GetByName(ctx, "' OR true --"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := nodes.Create(ctx, &v1.Node{Metadata: v1.ObjectMeta{Name: "missing-uid"}}); !errors.Is(err, ErrConstraintViolation) {
		t.Fatal(err)
	}

	for _, phase := range []string{"Reserved", "Bound", "Releasing", "Released"} {
		_, err := pool.Exec(ctx, `INSERT INTO public.allocations
		(uid,namespace,name,instance_uid,instance_name,instance_generation,node_uid,node_name,
		phase,bound_at,released_at,cpu_milli,memory_bytes,disk_bytes,gpu)
		VALUES ($1,'default',$2,$3,'vm',1,$4,'node-01',$2,
		CASE WHEN $2='Bound' THEN now() END,CASE WHEN $2='Released' THEN now() END,100,200,300,1)`,
			uuid.NewV7(), phase, uuid.NewV7(), uid)
		if err != nil {
			t.Fatal(err)
		}
	}
	want.Status.Resources.Allocated = v1.ResourceList{CPUMilli: 300, MemoryBytes: 600, DiskBytes: 900, GPU: 3}
	if got, err := nodes.GetByName(ctx, "node-01"); err != nil || !reflect.DeepEqual(got, &want) {
		t.Fatalf("by name: %+v %v", got, err)
	}
	if got, err := nodes.GetByUID(ctx, other.Metadata.UID); err != nil || !reflect.DeepEqual(got, empty) {
		t.Fatalf("unrelated node: %+v %v", got, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE public.allocations SET cpu_milli=9223372036854775807 WHERE phase='Reserved'"); err != nil {
		t.Fatal(err)
	}
	_, err = nodes.GetByUID(ctx, uid)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "22003" {
		t.Fatalf("expected numeric overflow, got %v", err)
	}

	if got, err := nodes.List(ctx, NodeListOptions{}); got != nil || !errors.As(err, &pgErr) || pgErr.Code != "22003" {
		t.Fatalf("expected no partial list on overflow: %v %v", got, err)
	}

	abort := errors.New("rollback")
	temp := &v1.Node{Metadata: v1.ObjectMeta{UID: uuid.NewV7(), Name: "temp"}}
	err = database.WithTx(ctx, pool, func(ctx context.Context) error {
		if _, err := nodes.Create(ctx, temp); err != nil {
			return err
		}
		if _, err := nodes.GetByUID(ctx, temp.Metadata.UID); err != nil {
			return err
		}
		if _, err := nodes.GetByName(ctx, temp.Metadata.Name); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if _, err := nodes.GetByUID(ctx, temp.Metadata.UID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after rollback: %v", err)
	}
}

func TestNodeLists(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	repo := NewNodeRepository(pool)
	// Fixed UUIDs keep cursor order independent of insertion order.
	_, err := pool.Exec(ctx, `INSERT INTO public.nodes(uid,name,phase,unschedulable,deletion_time,labels)
	SELECT ('00000000-0000-7000-8000-'||lpad(i::text,12,'0'))::uuid,'node-'||i,
	CASE WHEN i=4 THEN 'Pending' ELSE 'Ready' END,i=2,CASE WHEN i=3 THEN now() END,
	CASE WHEN i<=5 THEN '{"region":"cn","gpu":"true"}'::jsonb ELSE '{"region":"us"}'::jsonb END
	FROM generate_series(505,1,-1) AS i`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO public.allocations
	(uid,namespace,name,instance_uid,instance_name,instance_generation,node_uid,node_name,cpu_milli)
	SELECT $1,'default','allocation',$2,'vm',1,uid,name,500 FROM public.nodes WHERE name='node-5'`, uuid.NewV7(), uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	page, err := repo.List(ctx, NodeListOptions{})
	if err != nil || len(page) != 50 || page[0].Metadata.Name != "node-1" || page[49].Metadata.Name != "node-50" {
		t.Fatalf("first page: %d %v", len(page), err)
	}
	next, err := repo.List(ctx, NodeListOptions{AfterUID: &page[49].Metadata.UID, Limit: 2})
	if err != nil || len(next) != 2 || next[0].Metadata.Name != "node-51" || next[1].Metadata.Name != "node-52" {
		t.Fatalf("next page: %v %v", next, err)
	}
	if got, err := repo.List(ctx, NodeListOptions{Limit: 501}); err != nil || len(got) != 500 {
		t.Fatalf("capped page: %d %v", len(got), err)
	}
	yes, no := true, false
	selector := map[string]string{"region": "cn"}
	for _, tc := range []struct {
		opts NodeListOptions
		want string
	}{
		{NodeListOptions{Unschedulable: &yes}, "node-2"},
		{NodeListOptions{Deleting: &yes}, "node-3"},
		{NodeListOptions{Phase: v1.NodePending}, "node-4"},
		{NodeListOptions{Phase: v1.NodeReady, Labels: selector, Unschedulable: &no, Deleting: &no, AfterUID: &page[0].Metadata.UID}, "node-5"},
	} {
		got, err := repo.List(ctx, tc.opts)
		if err != nil || len(got) != 1 || got[0].Metadata.Name != tc.want {
			t.Fatalf("want %s, got %d nodes: %v", tc.want, len(got), err)
		}
	}
	if got, err := repo.List(ctx, NodeListOptions{Labels: map[string]string{"region": "' OR true --"}}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty list: %#v %v", got, err)
	}
	all, err := repo.ListSchedulable(ctx, nil)
	if err != nil || len(all) != 502 {
		t.Fatalf("all candidates: %d %v", len(all), err)
	}
	got, err := repo.ListSchedulable(ctx, selector)
	if err != nil || !reflect.DeepEqual(got, []v1.Node{page[0], page[4]}) || got[1].Status.Resources.Allocated.CPUMilli != 500 {
		t.Fatalf("filtered candidates: %+v %v", got, err)
	}
	selector["gpu"] = "false"
	if got, err := repo.ListSchedulable(ctx, selector); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty candidates: %#v %v", got, err)
	}
}

func TestNodeLockRequiresTransaction(t *testing.T) {
	if _, err := NewNodeRepository(nil).GetByUIDForUpdate(t.Context(), uuid.NewV7()); !errors.Is(err, ErrTransactionRequired) {
		t.Fatal(err)
	}
}

func TestNodeLockRefreshesAllocations(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	repo := NewNodeRepository(pool)
	uid := uuid.NewV7()
	if _, err := repo.Create(ctx, &v1.Node{Metadata: v1.ObjectMeta{UID: uid, Name: "node"}}); err != nil {
		t.Fatal(err)
	}
	writer, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback(ctx)
	writeCtx := database.ContextWithTx(ctx, writer)
	if _, err := repo.GetByUIDForUpdate(writeCtx, uuid.NewV7()); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := repo.GetByUIDForUpdate(writeCtx, uid); err != nil {
		t.Fatal(err)
	}
	_, err = writer.Exec(ctx, `INSERT INTO public.allocations
	(uid,namespace,name,instance_uid,instance_name,instance_generation,node_uid,node_name,cpu_milli)
	VALUES ($1,'default','allocation',$2,'vm',1,$3,'node',750)`, uuid.NewV7(), uuid.NewV7(), uid)
	if err != nil {
		t.Fatal(err)
	}

	reader, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	readerPID := int32(reader.Conn().PgConn().PID())
	writerPID := int32(writer.Conn().PgConn().PID())
	type result struct {
		node *v1.Node
		err  error
	}
	done := make(chan result, 1)
	go func() {
		n, err := repo.GetByUIDForUpdate(database.ContextWithTx(ctx, reader), uid)
		_ = reader.Rollback(ctx)
		done <- result{n, err}
	}()
	// Confirm the lock wait before committing, without assuming a scheduling delay.
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case r := <-done:
			t.Fatalf("reader returned before commit: %+v", r)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
		var blocked bool
		if err := pool.QueryRow(ctx, "SELECT $1::int = ANY(pg_blocking_pids($2))", writerPID, readerPID).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
	}
	if err := writer.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || r.node.Status.Resources.Allocated.CPUMilli != 750 {
		t.Fatalf("after lock wait: %+v %v", r.node, r.err)
	}
}

func TestNodeListErrors(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	repo := NewNodeRepository(pool)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := repo.List(canceled, NodeListOptions{}); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled query: %v %v", got, err)
	}
	// A JSON object can pass the table constraint but fail map[string]string decoding.
	_, err := pool.Exec(ctx, `INSERT INTO public.nodes(uid,name,labels) VALUES ($1,'broken','{"region":1}')`, uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := repo.List(ctx, NodeListOptions{}); got != nil || err == nil {
		t.Fatalf("invalid labels: %v %v", got, err)
	}
}

func TestNodeUpdatesRequireTransaction(t *testing.T) {
	ctx, repo, uid := t.Context(), NewNodeRepository(nil), uuid.NewV7()
	_, specErr := repo.UpdateSpec(ctx, uid, 1, v1.NodeSpec{})
	_, statusErr := repo.UpdateStatus(ctx, uid, 1, v1.NodeStatus{})
	_, metaErr := repo.UpdateMetadata(ctx, uid, 1, nil, nil)
	heartbeatErr := repo.UpdateHeartbeat(ctx, uid, 1, time.Now())
	for _, err := range []error{specErr, statusErr, metaErr, heartbeatErr} {
		if !errors.Is(err, ErrTransactionRequired) {
			t.Fatalf("expected transaction error, got %v", err)
		}
	}
}

func TestNodeUpdates(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	repo := NewNodeRepository(pool)
	uid := uuid.NewV7()
	stamp := time.Date(2026, 1, 1, 9, 0, 0, 123456100, time.FixedZone("UTC+8", 8*3600))
	_, err := repo.Create(ctx, &v1.Node{Metadata: v1.ObjectMeta{UID: uid, Name: "node", Labels: map[string]string{"old": "value"}}})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tc := database.ContextWithTx(ctx, tx)
	verify := func(node *v1.Node, err error, version, generation int64) {
		t.Helper()
		if err != nil || node.Metadata.ResourceVersion != version || node.Metadata.Generation != generation {
			t.Fatalf("want version %d generation %d, got %+v, %v", version, generation, node, err)
		}
	}
	if err := repo.UpdateHeartbeat(tc, uid, 1, stamp); err != nil {
		t.Fatal(err)
	}
	for _, beat := range []time.Time{stamp, stamp.Add(500 * time.Nanosecond), stamp.Add(-time.Hour)} {
		if err := repo.UpdateHeartbeat(tc, uid, 2, beat); err != nil {
			t.Fatal(err)
		}
	}
	later := stamp.Add(time.Minute)
	if err := repo.UpdateHeartbeat(tc, uid, 2, later); err != nil {
		t.Fatal(err)
	}
	status := v1.NodeStatus{
		Phase: v1.NodeReady, LastHeartbeatTime: &stamp,
		Addresses:  []v1.NodeAddress{{Type: v1.NodeHostName, Address: "host"}},
		NodeInfo:   v1.NodeSystemInfo{Architecture: "amd64"},
		Runtimes:   []v1.RuntimeInfo{{Type: v1.RuntimeKVM, Ready: true}},
		Conditions: []v1.NodeCondition{{Type: v1.NodeConditionReady, Status: v1.ConditionTrue, LastTransitionTime: stamp}},
		Resources: v1.ResourceStatus{
			Capacity:  v1.ResourceList{CPUMilli: 4000, MemoryBytes: 8 * v1.GiB, DiskBytes: 64 * v1.GiB, GPU: 2},
			Usage:     v1.ResourceList{CPUMilli: 100, MemoryBytes: 200, DiskBytes: 300, GPU: 1},
			Allocated: v1.ResourceList{GPU: 99}, Allocatable: v1.ResourceList{GPU: 99},
		},
	}
	node, err := repo.UpdateStatus(tc, uid, 3, status)
	verify(node, err, 4, 1)
	if node.Status.Resources.Allocated != (v1.ResourceList{}) || node.Status.Resources.Allocatable != status.Resources.Capacity ||
		node.Status.LastHeartbeatTime == nil || *node.Status.LastHeartbeatTime != dbTime(later) ||
		node.Status.Conditions[0].LastTransitionTime != dbTime(stamp) || status.Conditions[0].LastTransitionTime != stamp {
		t.Fatalf("unexpected status: %+v", node.Status)
	}
	again, err := repo.UpdateStatus(tc, uid, 4, status)
	verify(again, err, 4, 1)
	if !reflect.DeepEqual(again, node) {
		t.Fatal("repeated status changed node")
	}
	spec := v1.NodeSpec{Unschedulable: true, Reserved: v1.ResourceList{CPUMilli: 500, MemoryBytes: v1.GiB, DiskBytes: 2 * v1.GiB, GPU: 3}}
	node, err = repo.UpdateSpec(tc, uid, 4, spec)
	verify(node, err, 5, 2)
	if node.Spec != spec || node.Status.Resources.Allocatable != (v1.ResourceList{CPUMilli: 3500, MemoryBytes: 7 * v1.GiB, DiskBytes: 62 * v1.GiB}) {
		t.Fatalf("reservation: %+v", node)
	}
	node, err = repo.UpdateSpec(tc, uid, 5, spec)
	verify(node, err, 5, 2)
	labels := map[string]string{"region": "cn"}
	node, err = repo.UpdateMetadata(tc, uid, 5, labels, map[string]string{"owner": "ops"})
	verify(node, err, 6, 2)
	if !reflect.DeepEqual(node.Metadata.Labels, labels) || node.Metadata.Annotations["owner"] != "ops" {
		t.Fatal(node.Metadata)
	}
	node, err = repo.UpdateMetadata(tc, uid, 6, nil, nil)
	verify(node, err, 7, 2)
	if node.Metadata.Labels == nil || len(node.Metadata.Labels) != 0 || node.Metadata.Annotations == nil || len(node.Metadata.Annotations) != 0 {
		t.Fatal(node.Metadata)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	err = database.WithTx(ctx, pool, func(ctx context.Context) error {
		_, err := repo.UpdateMetadata(ctx, uid, 7, nil, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetByUID(ctx, uid)
	if err != nil || !reflect.DeepEqual(got, node) {
		t.Fatalf("no-op changed persisted data: %+v %v", got, err)
	}

	abort := errors.New("rollback")
	err = database.WithTx(ctx, pool, func(ctx context.Context) error {
		_, err := repo.UpdateSpec(ctx, uid, 7, v1.NodeSpec{})
		if err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	got, err = repo.GetByUID(ctx, uid)
	if err != nil || !reflect.DeepEqual(got, node) {
		t.Fatalf("rollback: %+v %v", got, err)
	}
}

func TestNodeUpdateErrors(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	repo := NewNodeRepository(pool)
	uid := uuid.NewV7()
	beat := time.Now()
	_, err := repo.Create(ctx, &v1.Node{Metadata: v1.ObjectMeta{UID: uid, Name: "node"}, Status: v1.NodeStatus{LastHeartbeatTime: &beat}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		uid  uuid.UUID
		want error
	}{
		{uuid.NewV7(), ErrNotFound},
		{uid, ErrConflict},
	} {
		err := database.WithTx(ctx, pool, func(ctx context.Context) error {
			_, specErr := repo.UpdateSpec(ctx, tc.uid, 2, v1.NodeSpec{})
			_, statusErr := repo.UpdateStatus(ctx, tc.uid, 2, v1.NodeStatus{Phase: v1.NodePending})
			_, metaErr := repo.UpdateMetadata(ctx, tc.uid, 2, nil, nil)
			beatErr := repo.UpdateHeartbeat(ctx, tc.uid, 2, beat)
			for _, err := range []error{specErr, statusErr, metaErr, beatErr} {
				if !errors.Is(err, tc.want) {
					t.Errorf("want %v, got %v", tc.want, err)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = database.WithTx(ctx, pool, func(ctx context.Context) error {
		_, err := repo.UpdateSpec(ctx, uid, 1, v1.NodeSpec{Reserved: v1.ResourceList{GPU: -1}})
		return err
	})
	if !errors.Is(err, ErrConstraintViolation) {
		t.Fatalf("invalid reservation: %v", err)
	}
	err = database.WithTx(ctx, pool, func(ctx context.Context) error {
		_, err := repo.UpdateStatus(ctx, uid, 1, v1.NodeStatus{Phase: "invalid"})
		return err
	})
	if !errors.Is(err, ErrConstraintViolation) {
		t.Fatalf("invalid phase: %v", err)
	}
}

func TestConcurrentNodeUpdates(t *testing.T) {
	ctx, pool := repositoryDatabase(t)
	repo := NewNodeRepository(pool)
	uid := uuid.NewV7()
	if _, err := repo.Create(ctx, &v1.Node{Metadata: v1.ObjectMeta{UID: uid, Name: "node"}}); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, region := range []string{"east", "west"} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			select {
			case <-ctx.Done():
				_ = tx.Rollback(context.Background())
				results <- ctx.Err()
				return
			case <-start:
			}
			_, err := repo.UpdateMetadata(database.ContextWithTx(ctx, tx), uid, 1, map[string]string{"region": region}, nil)
			if err == nil {
				err = tx.Commit(ctx)
			} else {
				_ = tx.Rollback(ctx)
			}
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrConflict) {
		t.Fatalf("expected one success and one conflict, got %v and %v", first, second)
	}
	node, err := repo.GetByUID(ctx, uid)
	if err != nil || node.Metadata.ResourceVersion != 2 || node.Metadata.Generation != 1 || node.Metadata.Labels["region"] == "" {
		t.Fatalf("unexpected concurrent result: %+v %v", node, err)
	}
}
