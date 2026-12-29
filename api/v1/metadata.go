package v1

import (
	"time"
	"uuid"
)

// TypeMeta identifies the API version and kind of a resource.
// Embed it with yaml:",inline" to keep both fields at the document root.
type TypeMeta struct {
	APIVersion string `json:"apiVersion" yaml:"apiVersion"`
	Kind       string `json:"kind" yaml:"kind"`
}

// ObjectMeta holds resource identity, versioning and lifecycle timestamps.
// The server assigns a UUIDv7 at creation and records timestamps in UTC.
type ObjectMeta struct {
	UID  uuid.UUID `json:"uid" yaml:"uid"`
	Name string    `json:"name" yaml:"name"`
	// Namespace is empty for cluster-scoped resources.
	Namespace   string            `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Labels      map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty" yaml:"annotations,omitempty"`

	// ResourceVersion advances on every persisted change.
	ResourceVersion int64 `json:"resourceVersion" yaml:"resourceVersion"`
	// Generation advances only when the desired specification changes.
	Generation int64 `json:"generation" yaml:"generation"`

	CreatedAt time.Time `json:"createdAt" yaml:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" yaml:"updatedAt"`
	// DeletionTime marks a deletion request while cleanup is pending.
	DeletionTime *time.Time `json:"deletionTime,omitempty" yaml:"deletionTime,omitempty"`
}
