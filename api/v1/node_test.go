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

func TestNodeReadiness(t *testing.T) {
	n := Node{}
	for _, phase := range []NodePhase{"", NodePending, NodeNotReady, NodeUnknown, NodeReady} {
		n.Status.Phase = phase
		want := phase == NodeReady
		if n.IsReady() != want || n.IsSchedulable() != want {
			t.Errorf("unexpected readiness for %q", phase)
		}
	}
	n.Status.Phase = NodeReady
	for _, status := range []ConditionStatus{ConditionTrue, ConditionFalse, ConditionUnknown} {
		ready := NodeCondition{Type: NodeConditionReady, Status: status}
		n.Status.Conditions = []NodeCondition{{Type: NodeConditionMemoryPressure, Status: ConditionFalse}, ready}
		if got, ok := n.GetCondition(NodeConditionReady); !ok || got != ready {
			t.Fatal("missing Ready condition")
		}
		if _, ok := n.GetCondition(NodeConditionDiskPressure); ok {
			t.Fatal("unexpected DiskPressure condition")
		}
		want := status == ConditionTrue
		if n.IsReady() != want || n.IsSchedulable() != want {
			t.Errorf("unexpected readiness for Ready=%s", status)
		}
	}
}

func TestNodeSchedulingConstraints(t *testing.T) {
	n := Node{Status: NodeStatus{Phase: NodeReady}}
	n.Spec.Unschedulable = true
	if !n.IsReady() || n.IsSchedulable() {
		t.Fatal("maintenance should only block scheduling")
	}
	n.Spec.Unschedulable = false
	now := time.Now().UTC()
	n.Metadata.DeletionTime = &now
	if n.IsSchedulable() {
		t.Fatal("deleting node allowed")
	}
	n.Metadata.DeletionTime = nil
	for _, kind := range []NodeConditionType{NodeConditionMemoryPressure, NodeConditionDiskPressure, NodeConditionPIDPressure, NodeConditionNetworkUnavailable} {
		for _, status := range []ConditionStatus{ConditionTrue, ConditionFalse, ConditionUnknown} {
			n.Status.Conditions = []NodeCondition{{Type: kind, Status: status}}
			if n.IsSchedulable() != (status != ConditionTrue) {
				t.Errorf("unexpected scheduling for %s=%s", kind, status)
			}
		}
	}
}

func TestNodeRuntimes(t *testing.T) {
	n := Node{Status: NodeStatus{Runtimes: []RuntimeInfo{
		{Type: RuntimeFirecracker, Ready: false},
		{Type: RuntimeKVM, Ready: true},
		{Type: RuntimeContainer, Ready: true},
	}}}
	if !n.SupportsRuntime(RuntimeKVM) || !n.SupportsRuntime(RuntimeContainer) || n.SupportsRuntime(RuntimeProcess) || n.SupportsRuntime(RuntimeFirecracker) {
		t.Fatal("incorrect runtime support")
	}
}

func TestNodeResources(t *testing.T) {
	n := Node{Spec: NodeSpec{Reserved: ResourceList{CPUMilli: 2000}}}
	if err := n.Spec.Validate(); err != nil {
		t.Fatal(err)
	}
	n.Status.Resources = ResourceStatus{
		Capacity:    ResourceList{CPUMilli: 32000},
		Allocatable: ResourceList{CPUMilli: 30000},
		Allocated:   ResourceList{CPUMilli: 20000},
		Usage:       ResourceList{CPUMilli: 8000},
	}
	if got, err := n.Available(); err != nil || got.CPUMilli != 10000 {
		t.Fatalf("available=%v err=%v", got, err)
	}
	n.Status.Resources.Allocated.CPUMilli = math.MinInt64
	if _, err := n.Available(); err == nil {
		t.Fatal("expected overflow error")
	}
	n.Spec.Reserved.MemoryBytes = -1
	if err := n.Spec.Validate(); err == nil || !strings.Contains(err.Error(), "spec.reserved") {
		t.Fatal("negative reservation accepted")
	}
}

func TestNodeSerialization(t *testing.T) {
	ts := time.Date(2026, 12, 29, 0, 0, 0, 123, time.UTC)
	node := Node{
		TypeMeta: TypeMeta{APIVersion: "compute/v1", Kind: "Node"},
		Metadata: ObjectMeta{UID: uuid.NewV7(), Name: "node-01", CreatedAt: ts, UpdatedAt: ts},
		Spec:     NodeSpec{Reserved: ResourceList{CPUMilli: 1000}},
		Status: NodeStatus{
			Phase:             NodeReady,
			Addresses:         []NodeAddress{{Type: NodeHostName, Address: "node-01"}, {Type: NodeInternalIP, Address: "10.0.0.1"}, {Type: NodeExternalIP, Address: "192.0.2.1"}},
			NodeInfo:          NodeSystemInfo{Architecture: "amd64", OperatingSystem: "linux", BootID: "boot-1", AgentVersion: "v0.1.0"},
			Resources:         ResourceStatus{Capacity: ResourceList{CPUMilli: 4000}, Allocatable: ResourceList{CPUMilli: 3000}},
			Runtimes:          []RuntimeInfo{{Type: RuntimeKVM, Version: "9.0.0", Ready: true}},
			Conditions:        []NodeCondition{{Type: NodeConditionReady, Status: ConditionTrue, Reason: "AgentReady", LastTransitionTime: ts}},
			LastHeartbeatTime: &ts,
		},
	}
	for _, tc := range []struct {
		name   string
		encode func(any) ([]byte, error)
		decode func([]byte, any) error
	}{
		{"json", json.Marshal, json.Unmarshal},
		{"yaml", yaml.Marshal, yaml.Unmarshal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.encode(node)
			if err != nil {
				t.Fatal(err)
			}
			var got Node
			if err := tc.decode(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, node) {
				t.Fatalf("round trip changed node: %+v", got)
			}
			var wire map[string]any
			if err := tc.decode(data, &wire); err != nil {
				t.Fatal(err)
			}
			if wire["apiVersion"] != "compute/v1" || wire["kind"] != "Node" {
				t.Fatal("type metadata not inline")
			}
			if _, ok := wire["metadata"].(map[string]any)["namespace"]; ok {
				t.Fatal("unexpected namespace")
			}
			status := wire["status"].(map[string]any)
			for _, field := range []string{"phase", "addresses", "nodeInfo", "resources", "runtimes", "conditions", "lastHeartbeatTime"} {
				if _, ok := status[field]; !ok {
					t.Errorf("missing status.%s", field)
				}
			}
			empty, err := tc.encode(NodeStatus{})
			if err != nil || strings.Contains(string(empty), "lastHeartbeatTime") {
				t.Fatalf("empty heartbeat must be omitted: %s %v", empty, err)
			}
		})
	}
}
