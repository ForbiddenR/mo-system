package v1

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.yaml.in/yaml/v3"
)

func vmSpec() InstanceSpec {
	return InstanceSpec{
		Runtime: RuntimeKVM, DesiredState: InstanceDesiredRunning, RestartPolicy: RestartAlways,
		Image: "ubuntu-24.04", NodeSelector: map[string]string{"region": "shanghai"},
		Resources: ResourceRequirements{
			Requests: ResourceList{CPUMilli: 2000, MemoryBytes: 8 * GiB},
			Limits:   ResourceList{CPUMilli: 2000, MemoryBytes: 8 * GiB},
		},
		VM: &VirtualMachineSpec{VCPUs: 4, Architecture: "amd64", Firmware: "uefi", CPUModel: "host-passthrough"},
	}
}

func TestInstanceSpecValidation(t *testing.T) {
	for _, tc := range []struct {
		field  string
		change func(*InstanceSpec)
	}{
		{"spec.runtime", func(s *InstanceSpec) { s.Runtime = "invalid" }},
		{"spec.desiredState", func(s *InstanceSpec) { s.DesiredState = "" }},
		{"spec.restartPolicy", func(s *InstanceSpec) { s.RestartPolicy = "retry" }},
		{"spec.resources", func(s *InstanceSpec) { s.Resources.Requests.CPUMilli = 3000 }},
		{"spec.image", func(s *InstanceSpec) { s.Image = " " }},
		{"spec.image", func(s *InstanceSpec) { s.Runtime = RuntimeContainer; s.VM = nil; s.Image = "" }},
		{"spec.vm", func(s *InstanceSpec) { s.Runtime = RuntimeFirecracker; s.VM = nil }},
		{"spec.vm.vcpus", func(s *InstanceSpec) { s.VM.VCPUs = 0 }},
		{"spec.resources.requests.memoryBytes", func(s *InstanceSpec) { s.Resources = ResourceRequirements{} }},
		{"spec.resources.limits.memoryBytes", func(s *InstanceSpec) { s.Resources.Limits.MemoryBytes = 0 }},
		{"spec.resources.limits.memoryBytes", func(s *InstanceSpec) { s.Resources.Limits.MemoryBytes = 16 * GiB }},
		{"spec.vm", func(s *InstanceSpec) { s.Runtime = RuntimeContainer }},
		{"spec.container", func(s *InstanceSpec) { s.Container = &ContainerSpec{} }},
		{"spec.process", func(s *InstanceSpec) { s.Process = &ProcessSpec{Command: "echo"} }},
		{"spec.process.command", func(s *InstanceSpec) { s.Runtime = RuntimeProcess; s.VM = nil }},
		{"spec.process.command", func(s *InstanceSpec) { s.Runtime = RuntimeProcess; s.VM = nil; s.Process = &ProcessSpec{Command: " "} }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			s := vmSpec()
			tc.change(&s)
			if err := s.Validate(); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("expected %s error, got %v", tc.field, err)
			}
		})
	}
	imageOnly := InstanceSpec{Runtime: RuntimeContainer, Image: "nginx", DesiredState: InstanceDesiredRunning, RestartPolicy: RestartAlways}
	if err := imageOnly.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestInstanceState(t *testing.T) {
	var i Instance
	if i.IsScheduled() || i.IsReady() || i.IsRunning() || i.IsStopped() || i.IsReconciled() || i.IsDeleting() {
		t.Fatal("unexpected zero state")
	}
	i.Metadata.Generation = 2
	i.Status = InstanceStatus{Phase: InstanceRunning, NodeName: "node-01", ObservedGeneration: 1}
	if !i.IsScheduled() || i.IsReconciled() || !i.IsRunning() || i.IsReady() {
		t.Fatal("unexpected running state")
	}
	i.Status.NodeName = ""
	uid := uuid.NewV7()
	i.Status.NodeUID = &uid
	i.Status.ObservedGeneration = 2
	if !i.IsScheduled() || !i.IsReconciled() {
		t.Fatal("missing binding or generation")
	}
	i.Status.Conditions = []InstanceCondition{{Type: InstanceConditionScheduled, Status: ConditionTrue}, {Type: InstanceConditionReady}}
	for _, status := range []ConditionStatus{ConditionFalse, ConditionUnknown, ConditionTrue} {
		i.Status.Conditions[1].Status = status
		if i.IsReady() != (status == ConditionTrue) {
			t.Fatalf("unexpected readiness for %s", status)
		}
	}
	now := time.Now()
	i.Metadata.DeletionTime = &now
	if !i.IsDeleting() || i.IsReady() {
		t.Fatal("deletion request ignored")
	}
	i.Metadata.DeletionTime = nil
	i.Status.Phase = InstanceDeleting
	if !i.IsDeleting() {
		t.Fatal("missing deletion phase")
	}
	i.Status.Phase = InstanceStopped
	if !i.IsStopped() || i.IsRunning() || i.IsReady() {
		t.Fatal("unexpected stopped state")
	}
	i.Status.Phase = InstanceFailed
	if !i.IsReconciled() || i.IsReady() {
		t.Fatal("processed generation and readiness must be independent")
	}
}

func TestInstanceSerialization(t *testing.T) {
	fc := vmSpec()
	fc.Runtime = RuntimeFirecracker
	fc.VM = &VirtualMachineSpec{VCPUs: 2}
	container := InstanceSpec{Runtime: RuntimeContainer, Image: "nginx", DesiredState: InstanceDesiredRunning, RestartPolicy: RestartOnFailure,
		Container: &ContainerSpec{Command: []string{"nginx"}, Args: []string{"-g", "daemon off;"}, Env: map[string]string{"TZ": "UTC"}, WorkingDir: "/tmp", User: "www"}}
	proc := InstanceSpec{Runtime: RuntimeProcess, DesiredState: InstanceDesiredStopped, RestartPolicy: RestartNever,
		Process: &ProcessSpec{Command: "echo", Args: []string{"ok"}, Env: map[string]string{"LANG": "C"}, WorkingDir: "/tmp", User: "worker"}}
	ts := time.Date(2026, 12, 29, 0, 0, 0, 123, time.UTC)
	uid := uuid.NewV7()
	code := int32(0)
	for _, spec := range []InstanceSpec{vmSpec(), fc, container, proc} {
		if err := spec.Validate(); err != nil {
			t.Fatal(err)
		}
		want := Instance{
			TypeMeta: TypeMeta{APIVersion: "compute/v1", Kind: "Instance"},
			Metadata: ObjectMeta{UID: uuid.NewV7(), Name: "example", Namespace: "default", Generation: 1, CreatedAt: ts, UpdatedAt: ts},
			Spec:     spec,
			Status: InstanceStatus{Phase: InstanceStopped, NodeName: "node-01", NodeUID: &uid, RuntimeID: "runtime-1", ExitCode: &code, StartedAt: &ts, FinishedAt: &ts,
				Addresses:          []InstanceAddress{{Interface: "eth0", IP: "192.0.2.1"}, {Interface: "eth0", IP: "2001:db8::1"}},
				Conditions:         []InstanceCondition{{Type: InstanceConditionInitialized, Status: ConditionTrue, LastTransitionTime: ts}},
				ObservedGeneration: 1, RestartCount: 2},
		}
		for _, tc := range []struct {
			format string
			encode func(any) ([]byte, error)
			decode func([]byte, any) error
		}{
			{"json", json.Marshal, json.Unmarshal},
			{"yaml", yaml.Marshal, yaml.Unmarshal},
		} {
			t.Run(string(spec.Runtime)+"/"+tc.format, func(t *testing.T) {
				data, err := tc.encode(want)
				if err != nil {
					t.Fatal(err)
				}
				var got Instance
				if err := tc.decode(data, &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatal("instance changed during round trip")
				}
				var wire map[string]any
				if err := tc.decode(data, &wire); err != nil {
					t.Fatal(err)
				}
				if wire["apiVersion"] != "compute/v1" || wire["kind"] != "Instance" {
					t.Fatal("missing inline type metadata")
				}
				raw := wire["spec"].(map[string]any)
				for key, present := range map[string]bool{"vm": spec.VM != nil, "container": spec.Container != nil, "process": spec.Process != nil} {
					if _, ok := raw[key]; ok != present {
						t.Errorf("unexpected presence of %s", key)
					}
				}
				if vm, ok := raw["vm"].(map[string]any); ok && vm["memoryBytes"] != nil {
					t.Error("duplicated VM memory")
				}
				empty, err := tc.encode(InstanceStatus{})
				if err != nil || strings.Contains(string(empty), "exitCode") {
					t.Fatal("unset exit code should be omitted")
				}
			})
		}
	}
}
