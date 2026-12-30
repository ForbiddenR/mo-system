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
