package v1

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// Instance is a namespaced unit of scheduling.
type Instance struct {
	TypeMeta `yaml:",inline"`
	Metadata ObjectMeta     `json:"metadata" yaml:"metadata"`
	Spec     InstanceSpec   `json:"spec" yaml:"spec"`
	Status   InstanceStatus `json:"status" yaml:"status"`
}

type InstanceSpec struct {
	Runtime       RuntimeType          `json:"runtime" yaml:"runtime"`
	DesiredState  InstanceDesiredState `json:"desiredState" yaml:"desiredState"`
	Image         string               `json:"image,omitempty" yaml:"image,omitempty"`
	Resources     ResourceRequirements `json:"resources" yaml:"resources"`
	NodeSelector  map[string]string    `json:"nodeSelector,omitempty" yaml:"nodeSelector,omitempty"`
	RestartPolicy RestartPolicy        `json:"restartPolicy" yaml:"restartPolicy"`
	VM            *VirtualMachineSpec  `json:"vm,omitempty" yaml:"vm,omitempty"`
	Container     *ContainerSpec       `json:"container,omitempty" yaml:"container,omitempty"`
	Process       *ProcessSpec         `json:"process,omitempty" yaml:"process,omitempty"`
}

type InstanceDesiredState string

const (
	InstanceDesiredRunning InstanceDesiredState = "Running"
	InstanceDesiredStopped InstanceDesiredState = "Stopped"
)

type RestartPolicy string

const (
	RestartAlways    RestartPolicy = "Always"
	RestartOnFailure RestartPolicy = "OnFailure"
	RestartNever     RestartPolicy = "Never"
)

type InstanceStatus struct {
	Phase              InstancePhase       `json:"phase" yaml:"phase"`
	NodeName           string              `json:"nodeName,omitempty" yaml:"nodeName,omitempty"`
	NodeUID            *uuid.UUID          `json:"nodeUID,omitempty" yaml:"nodeUID,omitempty"`
	RuntimeID          string              `json:"runtimeID,omitempty" yaml:"runtimeID,omitempty"`
	Addresses          []InstanceAddress   `json:"addresses,omitempty" yaml:"addresses,omitempty"`
	Usage              ResourceList        `json:"usage" yaml:"usage"`
	Conditions         []InstanceCondition `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	ObservedGeneration int64               `json:"observedGeneration" yaml:"observedGeneration"`
	RestartCount       int32               `json:"restartCount" yaml:"restartCount"`
	StartedAt          *time.Time          `json:"startedAt,omitempty" yaml:"startedAt,omitempty"`
	FinishedAt         *time.Time          `json:"finishedAt,omitempty" yaml:"finishedAt,omitempty"`
	ExitCode           *int32              `json:"exitCode,omitempty" yaml:"exitCode,omitempty"`
	Reason             string              `json:"reason,omitempty" yaml:"reason,omitempty"`
	Message            string              `json:"message,omitempty" yaml:"message,omitempty"`
}

type InstancePhase string

const (
	InstancePending   InstancePhase = "Pending"
	InstanceScheduled InstancePhase = "Scheduled"
	InstanceCreating  InstancePhase = "Creating"
	InstanceStarting  InstancePhase = "Starting"
	InstanceRunning   InstancePhase = "Running"
	InstanceStopping  InstancePhase = "Stopping"
	InstanceStopped   InstancePhase = "Stopped"
	InstanceSucceeded InstancePhase = "Succeeded"
	InstanceFailed    InstancePhase = "Failed"
	InstanceDeleting  InstancePhase = "Deleting"
	InstanceUnknown   InstancePhase = "Unknown"
)

type InstanceCondition struct {
	Type               InstanceConditionType `json:"type" yaml:"type"`
	Status             ConditionStatus       `json:"status" yaml:"status"`
	Reason             string                `json:"reason,omitempty" yaml:"reason,omitempty"`
	Message            string                `json:"message,omitempty" yaml:"message,omitempty"`
	LastTransitionTime time.Time             `json:"lastTransitionTime" yaml:"lastTransitionTime"`
}

type InstanceConditionType string

const (
	InstanceConditionScheduled   InstanceConditionType = "Scheduled"
	InstanceConditionInitialized InstanceConditionType = "Initialized"
	InstanceConditionReady       InstanceConditionType = "Ready"
)

type InstanceAddress struct {
	Interface string `json:"interface,omitempty" yaml:"interface,omitempty"`
	IP        string `json:"ip" yaml:"ip"`
}

func (s InstanceSpec) Validate() error {
	var errs []error
	if s.DesiredState != InstanceDesiredRunning && s.DesiredState != InstanceDesiredStopped {
		errs = append(errs, errors.New("spec.desiredState must be Running or Stopped"))
	}
	switch s.RestartPolicy {
	case RestartAlways, RestartOnFailure, RestartNever:
	default:
		errs = append(errs, errors.New("spec.restartPolicy must be Always, OnFailure or Never"))
	}
	if err := s.Resources.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("spec.resources: %w", err))
	}
	isVM := s.Runtime == RuntimeKVM || s.Runtime == RuntimeFirecracker
	if isVM || s.Runtime == RuntimeContainer {
		if strings.TrimSpace(s.Image) == "" {
			errs = append(errs, errors.New("spec.image is required"))
		}
	} else if s.Runtime != RuntimeProcess {
		errs = append(errs, errors.New("spec.runtime must be kvm, firecracker, container or process"))
	}
	if isVM {
		if err := s.validateVM(); err != nil {
			errs = append(errs, err)
		}
	} else if s.VM != nil {
		errs = append(errs, errors.New("spec.vm requires kvm or firecracker runtime"))
	}
	if s.Container != nil && s.Runtime != RuntimeContainer {
		errs = append(errs, errors.New("spec.container requires container runtime"))
	}
	if s.Runtime == RuntimeProcess {
		if s.Process == nil || strings.TrimSpace(s.Process.Command) == "" {
			errs = append(errs, errors.New("spec.process.command is required"))
		}
	} else if s.Process != nil {
		errs = append(errs, errors.New("spec.process requires process runtime"))
	}
	return errors.Join(errs...)
}

func (i Instance) IsRunning() bool { return i.Status.Phase == InstanceRunning }
func (i Instance) IsStopped() bool { return i.Status.Phase == InstanceStopped }

// IsScheduled follows the binding through subsequent lifecycle phases.
func (i Instance) IsScheduled() bool {
	return i.Status.NodeName != "" || (i.Status.NodeUID != nil && *i.Status.NodeUID != uuid.Nil())
}

func (i Instance) IsDeleting() bool {
	return i.Metadata.DeletionTime != nil || i.Status.Phase == InstanceDeleting
}

func (i Instance) GetCondition(t InstanceConditionType) (InstanceCondition, bool) {
	for _, c := range i.Status.Conditions {
		if c.Type == t {
			return c, true
		}
	}
	return InstanceCondition{}, false
}

func (i Instance) IsReady() bool {
	ready, ok := i.GetCondition(InstanceConditionReady)
	return i.IsRunning() && !i.IsDeleting() && ok && ready.Status == ConditionTrue
}

// IsReconciled reports whether the current nonzero generation has been processed.
// The phase and conditions describe the outcome, including failures.
func (i Instance) IsReconciled() bool {
	return i.Metadata.Generation > 0 && i.Metadata.Generation == i.Status.ObservedGeneration
}
