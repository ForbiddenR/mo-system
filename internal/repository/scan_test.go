package repository

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"
	"uuid"

	v1 "github.com/ForbiddenR/mo-system/api/v1"
	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/ForbiddenR/mo-system/internal/database"
)

func TestDBTime(t *testing.T) {
	input := time.Date(2026, 4, 2, 1, 2, 3, 123456789, time.FixedZone("UTC+8", 8*3600))
	want := time.Date(2026, 4, 1, 17, 2, 3, 123456000, time.UTC)
	if got := dbTime(input); got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := dbTimePtr(&input); got == nil || got == &input || *got != want {
		t.Fatalf("unexpected time pointer: %v", got)
	}
	if dbTimePtr(nil) != nil {
		t.Fatal("nil timestamp became non-null")
	}
}

func TestNonNilCollections(t *testing.T) {
	var labels map[string]string
	var addresses []v1.NodeAddress
	if m := nonNilMap(labels); m == nil || len(m) != 0 {
		t.Fatalf("expected empty map, got %#v", m)
	}
	if s := nonNilSlice(addresses); s == nil || len(s) != 0 {
		t.Fatalf("expected empty slice, got %#v", s)
	}
	labels = map[string]string{"region": "cn"}
	addresses = []v1.NodeAddress{{Type: v1.NodeInternalIP, Address: "192.0.2.1"}}
	if !reflect.DeepEqual(nonNilMap(labels), labels) || !reflect.DeepEqual(nonNilSlice(addresses), addresses) {
		t.Fatal("non-empty collection changed")
	}
}

func TestResourceScanDest(t *testing.T) {
	var r v1.ResourceList
	dest := resourceScanDest(&r)
	if len(dest) != 4 {
		t.Fatalf("got %d scan targets", len(dest))
	}
	for i, target := range dest {
		*target.(*int64) = int64(i + 1)
	}
	if r != (v1.ResourceList{CPUMilli: 1, MemoryBytes: 2, DiskBytes: 3, GPU: 4}) {
		t.Fatalf("unexpected field order: %+v", r)
	}
}

func TestPostgresScan(t *testing.T) {
	socket := os.Getenv("MO_TEST_PG_SOCKET")
	if socket == "" {
		t.Skip("MO_TEST_PG_SOCKET not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cfg := config.DefaultServerConfig().Database
	cfg.Host, cfg.Database, cfg.MinConns = socket, "postgres", 0
	pool, err := database.NewPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	t.Run("UUID and nullable fields", func(t *testing.T) {
		uid, node := uuid.NewV7(), uuid.NewV7()
		stamp := time.Date(2026, 4, 2, 1, 2, 3, 123456789, time.FixedZone("UTC+8", 8*3600))
		var got uuid.UUID
		var nodeUID *uuid.UUID
		var updated *time.Time
		var exit *int32
		var name *string
		const query = "SELECT $1::uuid, $2::uuid, $3::timestamptz, $4::integer, $5::text"
		err := pool.QueryRow(ctx, query, uid, &node, dbTimePtr(&stamp), int32(0), "").Scan(&got, &nodeUID, &updated, &exit, &name)
		if err != nil {
			t.Fatal(err)
		}
		if got != uid || nodeUID == nil || *nodeUID != node || updated == nil || dbTime(*updated) != dbTime(stamp) || exit == nil || *exit != 0 || name == nil || *name != "" {
			t.Fatal("UUID, timestamp or non-null zero value failed to round trip")
		}
		err = pool.QueryRow(ctx, query, uid, (*uuid.UUID)(nil), dbTimePtr(nil), (*int32)(nil), (*string)(nil)).Scan(&got, &nodeUID, &updated, &exit, &name)
		if err != nil {
			t.Fatal(err)
		}
		if nodeUID != nil || updated != nil || exit != nil || name != nil {
			t.Fatal("SQL NULL did not clear pointers")
		}
	})

	t.Run("JSONB", func(t *testing.T) {
		labels := map[string]string{"region": "cn"}
		addresses := []v1.NodeAddress{{Type: v1.NodeHostName, Address: "node-01"}}
		var gotLabels map[string]string
		var gotAddresses []v1.NodeAddress
		const query = "SELECT $1::jsonb, $2::jsonb"
		if err := pool.QueryRow(ctx, query, labels, addresses).Scan(&gotLabels, &gotAddresses); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gotLabels, labels) || !reflect.DeepEqual(gotAddresses, addresses) {
			t.Fatal("JSONB round trip failed")
		}
		if err := pool.QueryRow(ctx, query, nonNilMap[string, string](nil), nonNilSlice[v1.NodeAddress](nil)).Scan(&gotLabels, &gotAddresses); err != nil {
			t.Fatal(err)
		}
		if gotLabels == nil || len(gotLabels) != 0 || gotAddresses == nil || len(gotAddresses) != 0 {
			t.Fatal("expected empty JSON object and array")
		}
	})

	t.Run("resources", func(t *testing.T) {
		want := v1.ResourceList{CPUMilli: 1500, MemoryBytes: 8 * v1.GiB, DiskBytes: 100 * v1.GiB, GPU: 2}
		var got v1.ResourceList
		row := pool.QueryRow(ctx, "SELECT $1::bigint, $2::bigint, $3::bigint, $4::bigint", want.CPUMilli, want.MemoryBytes, want.DiskBytes, want.GPU)
		if err := row.Scan(resourceScanDest(&got)...); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}
