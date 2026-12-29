package v1

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestResourceAccounting(t *testing.T) {
	total := ResourceList{CPUMilli: 4 * MilliCPUPerCore, MemoryBytes: 8 * GiB, DiskBytes: TiB, GPU: 2}
	used := ResourceList{CPUMilli: 1500, MemoryBytes: 512 * MiB, DiskBytes: KiB, GPU: 1}
	status := ResourceStatus{Capacity: total, Allocatable: total, Allocated: used, Usage: total}
	left, err := status.Available()
	want := ResourceList{CPUMilli: 2500, MemoryBytes: 7680 * MiB, DiskBytes: 1024*GiB - 1024, GPU: 1}
	if err != nil || left != want {
		t.Fatalf("available = %+v, %v", left, err)
	}
	sum, err := left.Add(used)
	if err != nil || sum != total || left != want || status.Allocated != used {
		t.Fatalf("sum = %+v, %v", sum, err)
	}
	if !left.Fits(used) || !left.Fits(left) || !left.Fits(ResourceList{}) || left.IsZero() {
		t.Fatal("valid request rejected")
	}
	zero, err := total.Sub(total)
	if err != nil || !zero.IsZero() || zero.HasNegative() {
		t.Fatal("expected zero balance")
	}
	status.Allocated = ResourceList{GPU: 3}
	deficit, err := status.Available()
	if err != nil || deficit.GPU != -1 || !deficit.HasNegative() || deficit.Fits(ResourceList{}) {
		t.Fatalf("deficit = %+v, %v", deficit, err)
	}
}

func TestResourceDimensions(t *testing.T) {
	for _, tc := range []struct {
		field string
		value func(int64) ResourceList
	}{
		{"cpuMilli", func(n int64) ResourceList { return ResourceList{CPUMilli: n} }},
		{"memoryBytes", func(n int64) ResourceList { return ResourceList{MemoryBytes: n} }},
		{"diskBytes", func(n int64) ResourceList { return ResourceList{DiskBytes: n} }},
		{"gpu", func(n int64) ResourceList { return ResourceList{GPU: n} }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			one, two, neg := tc.value(1), tc.value(2), tc.value(-1)
			if one.Fits(two) || one.Fits(neg) || !neg.HasNegative() || neg.Validate() == nil {
				t.Fatal("invalid quantity accepted")
			}
			for _, req := range []ResourceRequirements{{}, {Requests: one}, {Requests: one, Limits: one}, {Requests: one, Limits: two}} {
				if err := req.Validate(); err != nil {
					t.Fatal(err)
				}
			}
			for _, req := range []ResourceRequirements{{Requests: neg}, {Limits: neg}, {Requests: two, Limits: one}} {
				if err := req.Validate(); err == nil || !strings.Contains(err.Error(), tc.field) {
					t.Errorf("invalid requirements: %+v, err=%v", req, err)
				}
			}
			maxVal, minVal := tc.value(math.MaxInt64), tc.value(math.MinInt64)
			overflow := func(got ResourceList, err error) {
				t.Helper()
				if !got.IsZero() || err == nil || !strings.Contains(err.Error(), tc.field) {
					t.Fatalf("expected overflow, got %+v, %v", got, err)
				}
			}
			overflow(maxVal.Add(one))
			overflow(minVal.Add(neg))
			overflow(maxVal.Sub(neg))
			overflow(minVal.Sub(one))
			overflow(ResourceStatus{Allocatable: one, Allocated: minVal}.Available())
			if got, err := minVal.Sub(minVal); err != nil || !got.IsZero() {
				t.Fatal("MinInt64 subtraction failed")
			}
			if got, err := maxVal.Add(minVal); err != nil || got != neg {
				t.Fatal("boundary sum failed")
			}
		})
	}
}

func TestResourceSerialization(t *testing.T) {
	type spec struct {
		Resources ResourceRequirements `json:"resources" yaml:"resources"`
		Status    ResourceStatus       `json:"status" yaml:"status"`
	}
	list := ResourceList{CPUMilli: 2000, MemoryBytes: 4 * GiB, DiskBytes: 100 * GiB, GPU: 1}
	want := spec{Resources: ResourceRequirements{Requests: list, Limits: list}, Status: ResourceStatus{Capacity: list, Allocatable: list, Allocated: list, Usage: list}}
	for _, tc := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{"json", json.Marshal, json.Unmarshal},
		{"yaml", yaml.Marshal, yaml.Unmarshal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			var got spec
			if err := tc.unmarshal(data, &got); err != nil || got != want {
				t.Fatalf("round trip = %+v, %v", got, err)
			}
			var wire map[string]map[string]map[string]int64
			if err := tc.unmarshal(data, &wire); err != nil {
				t.Fatal(err)
			}
			for section, keys := range map[string][]string{"resources": {"requests", "limits"}, "status": {"capacity", "allocatable", "allocated", "usage"}} {
				for _, key := range keys {
					v := wire[section][key]
					if v["cpuMilli"] != 2000 || v["memoryBytes"] != 4*GiB || v["diskBytes"] != 100*GiB || v["gpu"] != 1 {
						t.Errorf("unexpected %s.%s: %v", section, key, v)
					}
				}
			}
		})
	}
}
