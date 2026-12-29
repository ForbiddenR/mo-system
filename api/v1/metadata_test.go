package v1

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
	"uuid"

	"go.yaml.in/yaml/v3"
)

type testResource struct {
	TypeMeta `yaml:",inline"`
	Metadata ObjectMeta `json:"metadata" yaml:"metadata"`
}

func TestMetadataSerialization(t *testing.T) {
	created := time.Date(2026, 12, 29, 10, 0, 0, 123456789, time.UTC)
	deleted := created.Add(time.Hour)
	obj := testResource{
		TypeMeta: TypeMeta{APIVersion: "compute/v1", Kind: "Instance"},
		Metadata: ObjectMeta{
			UID: uuid.NewV7(), Name: "vm-001", Namespace: "default",
			Labels:          map[string]string{"app": "mysql"},
			Annotations:     map[string]string{"owner": "database-team"},
			ResourceVersion: 5, Generation: 2,
			CreatedAt: created, UpdatedAt: deleted, DeletionTime: &deleted,
		},
	}
	for _, tc := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{"json", json.Marshal, json.Unmarshal},
		{"yaml", yaml.Marshal, yaml.Unmarshal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.marshal(obj)
			if err != nil {
				t.Fatal(err)
			}
			var wire map[string]any
			if err := tc.unmarshal(data, &wire); err != nil {
				t.Fatal(err)
			}
			if len(wire) != 3 || wire["apiVersion"] != "compute/v1" || wire["kind"] != "Instance" {
				t.Fatalf("expected inline type metadata: %s", data)
			}
			meta, ok := wire["metadata"].(map[string]any)
			if !ok || meta["uid"] != obj.Metadata.UID.String() {
				t.Fatalf("expected UUID string: %s", data)
			}
			for _, key := range []string{"name", "namespace", "labels", "annotations", "resourceVersion", "generation", "createdAt", "updatedAt", "deletionTime"} {
				if _, ok := meta[key]; !ok {
					t.Errorf("missing metadata.%s", key)
				}
			}
			var got testResource
			if err := tc.unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, obj) {
				t.Fatalf("round trip changed metadata: %+v", got)
			}

			node := ObjectMeta{UID: uuid.NewV7(), Name: "node-01", ResourceVersion: 1, Generation: 1, CreatedAt: created, UpdatedAt: created}
			data, err = tc.marshal(node)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := tc.unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"namespace", "labels", "annotations", "deletionTime"} {
				if _, ok := fields[key]; ok {
					t.Errorf("expected %s to be omitted", key)
				}
			}
		})
	}
}
