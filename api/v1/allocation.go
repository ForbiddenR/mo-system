package v1

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// Allocation records the resources reserved for one instance on one node.
type Allocation struct {
	TypeMeta `yaml:",inline"`
	Metadata ObjectMeta       `json:"metadata" yaml:"metadata"`
	Spec     AllocationSpec   `json:"spec" yaml:"spec"`
	Status   AllocationStatus `json:"status" yaml:"status"`
}

type AllocationSpec struct {
	InstanceUID        uuid.UUID `json:"instanceUID" yaml:"instanceUID"`
	InstanceName       string    `json:"instanceName" yaml:"instanceName"`
	InstanceGeneration int64     `json:"instanceGeneration" yaml:"instanceGeneration"`
	NodeUID            uuid.UUID `json:"nodeUID" yaml:"nodeUID"`
	NodeName           string    `json:"nodeName" yaml:"nodeName"`
	// Resources can differ from the instance request during resize or after a stop.
	Resources ResourceList `json:"resources" yaml:"resources"`
}

type AllocationStatus struct {
	Phase      AllocationPhase `json:"phase" yaml:"phase"`
	ReservedAt *time.Time      `json:"reservedAt,omitempty" yaml:"reservedAt,omitempty"`
	BoundAt    *time.Time      `json:"boundAt,omitempty" yaml:"boundAt,omitempty"`
	ReleasedAt *time.Time      `json:"releasedAt,omitempty" yaml:"releasedAt,omitempty"`
	Reason     string          `json:"reason,omitempty" yaml:"reason,omitempty"`
	Message    string          `json:"message,omitempty" yaml:"message,omitempty"`
}

type AllocationPhase string

const (
	AllocationReserved  AllocationPhase = "Reserved"
	AllocationBound     AllocationPhase = "Bound"
	AllocationReleasing AllocationPhase = "Releasing"
	AllocationReleased  AllocationPhase = "Released"
)

func (s AllocationSpec) Validate() error {
	var errs []error
	if s.InstanceUID == uuid.Nil() {
		errs = append(errs, errors.New("spec.instanceUID must not be nil"))
	}
	if strings.TrimSpace(s.InstanceName) == "" {
		errs = append(errs, errors.New("spec.instanceName is required"))
	}
	if s.InstanceGeneration <= 0 {
		errs = append(errs, errors.New("spec.instanceGeneration must be positive"))
	}
	if s.NodeUID == uuid.Nil() {
		errs = append(errs, errors.New("spec.nodeUID must not be nil"))
	}
	if strings.TrimSpace(s.NodeName) == "" {
		errs = append(errs, errors.New("spec.nodeName is required"))
	}
	if err := s.Resources.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("spec.resources: %w", err))
	}
	return errors.Join(errs...)
}

func (a Allocation) Validate() error {
	err := a.Spec.Validate()
	if !a.IsActive() && !a.IsReleased() {
		return errors.Join(err, fmt.Errorf("unknown status.phase %q", a.Status.Phase))
	}
	return err
}

// IsActive includes reservations awaiting confirmed release.
func (a Allocation) IsActive() bool {
	return a.Status.Phase == AllocationReserved || a.IsBound() || a.IsReleasing()
}

func (a Allocation) IsBound() bool     { return a.Status.Phase == AllocationBound }
func (a Allocation) IsReleasing() bool { return a.Status.Phase == AllocationReleasing }
func (a Allocation) IsReleased() bool  { return a.Status.Phase == AllocationReleased }

func (a Allocation) BelongsToInstance(uid uuid.UUID) bool {
	return uid != uuid.Nil() && a.Spec.InstanceUID == uid
}

func (a Allocation) BelongsToNode(uid uuid.UUID) bool {
	return uid != uuid.Nil() && a.Spec.NodeUID == uid
}

// SumAllocations computes the authoritative resource total for a prefiltered
// set of allocations. Callers must select a single node for node accounting.
func SumAllocations(allocations []Allocation) (ResourceList, error) {
	var total ResourceList
	for i := range allocations {
		a := &allocations[i]
		if a.IsReleased() {
			continue
		}
		if !a.IsActive() {
			return ResourceList{}, fmt.Errorf("allocations[%d]: unknown status.phase %q", i, a.Status.Phase)
		}
		if err := a.Spec.Resources.Validate(); err != nil {
			return ResourceList{}, fmt.Errorf("allocations[%d].spec.resources: %w", i, err)
		}
		next, err := total.Add(a.Spec.Resources)
		if err != nil {
			return ResourceList{}, fmt.Errorf("allocations[%d]: %w", i, err)
		}
		total = next
	}
	return total, nil
}
