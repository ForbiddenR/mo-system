package v1

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.yaml.in/yaml/v3"
)

func newTestAllocation() Allocation {
	return Allocation{
		TypeMeta: TypeMeta{APIVersion: "compute/v1", Kind: "Allocation"},
		Metadata: ObjectMeta{UID: uuid.NewV7(), Name: "allocation-vm-001", Namespace: "default", Generation: 1},
		Spec: AllocationSpec{
			InstanceUID: uuid.NewV7(), InstanceName: "vm-001", InstanceGeneration: 3,
			NodeUID: uuid.NewV7(), NodeName: "node-01",
		},
		Status: AllocationStatus{Phase: AllocationBound},
	}
}

func TestAllocationValidation(t *testing.T) {
	a := newTestAllocation()
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	if !a.BelongsToInstance(a.Spec.InstanceUID) || !a.BelongsToNode(a.Spec.NodeUID) ||
		a.BelongsToInstance(a.Spec.NodeUID) || a.BelongsToNode(a.Spec.InstanceUID) {
		t.Fatal("ownership must match the corresponding UID")
	}
	var invalid Allocation
	if invalid.BelongsToNode(uuid.Nil()) || invalid.BelongsToInstance(uuid.Nil()) {
		t.Fatal("nil UID matched")
	}
	invalid.Spec.InstanceName = "  "
	invalid.Spec.NodeName = "\t"
	invalid.Spec.Resources.GPU = -1
	err := invalid.Validate()
	for _, field := range []string{"spec.instanceUID", "spec.instanceName", "spec.instanceGeneration", "spec.nodeUID", "spec.nodeName", "spec.resources", "status.phase"} {
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("missing %s in %v", field, err)
		}
	}
}

func TestAllocationPhases(t *testing.T) {
	a := newTestAllocation()
	for _, phase := range []AllocationPhase{AllocationReserved, AllocationBound, AllocationReleasing, AllocationReleased} {
		a.Status.Phase = phase
		if err := a.Validate(); err != nil {
			t.Fatal(err)
		}
		if a.IsActive() != (phase != AllocationReleased) || a.IsBound() != (phase == AllocationBound) ||
			a.IsReleasing() != (phase == AllocationReleasing) || a.IsReleased() != (phase == AllocationReleased) {
			t.Errorf("incorrect predicates for %s", phase)
		}
	}
	a.Status.Phase = "unexpected"
	if a.Validate() == nil || a.IsActive() || a.IsReleased() {
		t.Fatal("unknown phase accepted")
	}
}

func TestSumAllocations(t *testing.T) {
	if got, err := SumAllocations(nil); err != nil || !got.IsZero() {
		t.Fatal("expected zero for empty input")
	}
	node := uuid.NewV7()
	record := func(phase AllocationPhase, r ResourceList) Allocation {
		a := newTestAllocation()
		a.Spec.NodeUID = node
		a.Spec.Resources = r
		a.Status.Phase = phase
		return a
	}
	entries := []Allocation{
		record(AllocationReserved, ResourceList{CPUMilli: 2000, MemoryBytes: 4 * GiB}),
		record(AllocationBound, ResourceList{DiskBytes: 100 * GiB}),
		record(AllocationReleasing, ResourceList{CPUMilli: 1000, MemoryBytes: GiB, GPU: 1}),
		record(AllocationReleased, ResourceList{CPUMilli: math.MaxInt64, DiskBytes: TiB, GPU: 2}),
	}
	want := ResourceList{CPUMilli: 3000, MemoryBytes: 5 * GiB, DiskBytes: 100 * GiB, GPU: 1}
	if got, err := SumAllocations(entries); err != nil || got != want {
		t.Fatalf("total=%+v, %v", got, err)
	}
	entries[2].Status.Phase = AllocationReleased
	want = ResourceList{CPUMilli: 2000, MemoryBytes: 4 * GiB, DiskBytes: 100 * GiB}
	if got, err := SumAllocations(entries); err != nil || got != want {
		t.Fatalf("after release=%+v, %v", got, err)
	}
	for _, bad := range []Allocation{
		record("unexpected", ResourceList{}),
		record(AllocationBound, ResourceList{CPUMilli: -1}),
		record(AllocationReserved, ResourceList{CPUMilli: math.MaxInt64}),
	} {
		if got, err := SumAllocations([]Allocation{entries[0], bad}); err == nil || !got.IsZero() {
			t.Errorf("expected failure without partial total, got %+v, %v", got, err)
		}
	}
}

func TestAllocationSerialization(t *testing.T) {
	a := newTestAllocation()
	ts := time.Date(2026, 12, 29, 10, 0, 0, 123, time.UTC)
	bound := ts.Add(time.Second)
	released := ts.Add(time.Hour)
	a.Metadata.CreatedAt = ts
	a.Metadata.UpdatedAt = bound
	a.Spec.Resources = ResourceList{CPUMilli: 4000, MemoryBytes: 8 * GiB}
	a.Status.ReservedAt = &ts
	a.Status.BoundAt = &bound
	for _, tc := range []struct {
		name   string
		encode func(any) ([]byte, error)
		decode func([]byte, any) error
	}{
		{"json", json.Marshal, json.Unmarshal},
		{"yaml", yaml.Marshal, yaml.Unmarshal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := a
			for _, phase := range []AllocationPhase{AllocationBound, AllocationReleased} {
				if phase == AllocationReleased {
					want.Status.Phase = phase
					want.Status.ReleasedAt = &released
					want.Status.Reason = "Deleted"
					want.Status.Message = "cleanup complete"
					want.Metadata.UpdatedAt = released
				}
				data, err := tc.encode(want)
				if err != nil {
					t.Fatal(err)
				}
				var got Allocation
				if err := tc.decode(data, &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("round trip changed allocation: %+v", got)
				}
				var wire map[string]any
				if err := tc.decode(data, &wire); err != nil {
					t.Fatal(err)
				}
				if wire["apiVersion"] != "compute/v1" || wire["kind"] != "Allocation" {
					t.Fatal("missing inline type metadata")
				}
				spec := wire["spec"].(map[string]any)
				if spec["instanceUID"] != a.Spec.InstanceUID.String() || spec["nodeUID"] != a.Spec.NodeUID.String() || spec["instanceGeneration"] == nil {
					t.Fatal("incorrect allocation references")
				}
				status := wire["status"].(map[string]any)
				for _, key := range []string{"releasedAt", "reason", "message"} {
					if _, ok := status[key]; ok != want.IsReleased() {
						t.Errorf("unexpected presence of %s", key)
					}
				}
			}
		})
	}
}
