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

func newTestEvent() Event {
	occurred := time.Date(2026, 12, 29, 10, 0, 0, 123, time.UTC)
	created := occurred.Add(time.Second)
	return Event{
		TypeMeta: TypeMeta{APIVersion: "compute/v1", Kind: "Event"},
		Metadata: ObjectMeta{UID: uuid.NewV7(), Name: "vm-001-scheduled", Namespace: "default", CreatedAt: created, UpdatedAt: created},
		Type:     EventNormal, Reason: ReasonScheduled, Message: "Instance default/vm-001 scheduled to node-01",
		Regarding: ObjectReference{APIVersion: "compute/v1", Kind: "Instance", UID: uuid.NewV7(), Name: "vm-001", Namespace: "default"},
		Related:   &ObjectReference{APIVersion: "compute/v1", Kind: "Node", UID: uuid.NewV7(), Name: "node-01"},
		Source:    EventSource{Component: ComponentScheduler, Host: "server-01"},
		EventTime: occurred,
	}
}

func TestEventTypes(t *testing.T) {
	e := newTestEvent()
	for _, kind := range []EventType{EventNormal, EventWarning, EventError, "Unknown"} {
		e.Type = kind
		if e.IsNormal() != (kind == EventNormal) || e.IsWarning() != (kind == EventWarning) || e.IsError() != (kind == EventError) {
			t.Errorf("incorrect predicates for %q", kind)
		}
		if err := e.Validate(); (err != nil) != (kind == "Unknown") {
			t.Errorf("type %q: %v", kind, err)
		}
	}
}

func TestEventReferences(t *testing.T) {
	e := newTestEvent()
	if err := e.Related.Validate(); err != nil {
		t.Fatal(err)
	}
	node := e.Related.UID
	if !e.RelatesTo(e.Regarding.UID) || !e.RelatesTo(node) || e.RelatesTo(e.Metadata.UID) {
		t.Fatal("incorrect UID match")
	}
	e.Related = nil
	if e.RelatesTo(node) || !e.RelatesTo(e.Regarding.UID) || (Event{}).RelatesTo(uuid.Nil()) {
		t.Fatal("incorrect match with missing reference")
	}
	e.Source.Host = ""
	e.Reason = "CustomReason"
	for _, c := range []EventComponent{ComponentAPIServer, ComponentScheduler, ComponentController, ComponentAgent, ComponentRuntime} {
		e.Source.Component = c
		if err := e.Validate(); err != nil {
			t.Errorf("component %q: %v", c, err)
		}
	}
}

func TestInvalidEvent(t *testing.T) {
	bad := ObjectReference{APIVersion: " ", Kind: "\t", Name: "  "}
	if err := bad.Validate(); err == nil {
		t.Fatal("empty reference accepted")
	}
	e := Event{Type: "Debug", Reason: " ", Message: "\n", Regarding: bad, Related: &bad, Source: EventSource{Component: "unknown"}}
	err := e.Validate()
	if err == nil {
		t.Fatal("invalid event accepted")
	}
	for _, field := range []string{"type", "reason", "message", "source.component", "eventTime",
		"regarding.apiVersion", "regarding.kind", "regarding.uid", "regarding.name",
		"related.apiVersion", "related.kind", "related.uid", "related.name"} {
		if !strings.Contains(err.Error(), field) {
			t.Errorf("missing %s in %v", field, err)
		}
	}
}

func TestEventSerialization(t *testing.T) {
	for _, tc := range []struct {
		name   string
		encode func(any) ([]byte, error)
		decode func([]byte, any) error
	}{
		{"json", json.Marshal, json.Unmarshal},
		{"yaml", yaml.Marshal, yaml.Unmarshal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEvent()
			for _, optional := range []bool{true, false} {
				if !optional {
					e.Related = nil
					e.Source.Host = ""
				}
				data, err := tc.encode(e)
				if err != nil {
					t.Fatal(err)
				}
				var got Event
				if err := tc.decode(data, &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, e) {
					t.Fatalf("round trip changed event: %+v", got)
				}
				var wire map[string]any
				if err := tc.decode(data, &wire); err != nil {
					t.Fatal(err)
				}
				if wire["apiVersion"] != "compute/v1" || wire["kind"] != "Event" || wire["type"] != "Normal" || wire["reason"] != "Scheduled" || wire["eventTime"] == nil {
					t.Fatal("unexpected event fields")
				}
				ref := wire["regarding"].(map[string]any)
				if ref["uid"] != e.Regarding.UID.String() || ref["namespace"] != "default" {
					t.Fatal("incorrect primary reference")
				}
				source := wire["source"].(map[string]any)
				if source["component"] != "scheduler" {
					t.Fatal("incorrect event source")
				}
				if _, ok := source["host"]; ok != optional {
					t.Error("unexpected host presence")
				}
				if _, ok := wire["related"]; ok != optional {
					t.Error("unexpected related presence")
				}
				if optional {
					node := wire["related"].(map[string]any)
					if _, ok := node["namespace"]; ok {
						t.Error("unexpected namespace on cluster-scoped node")
					}
				}
			}
		})
	}
}
