package v1

import (
	"fmt"
	"time"
)

// Node is a cluster-scoped compute host.
type Node struct {
	TypeMeta `yaml:",inline"`
	Metadata ObjectMeta `json:"metadata" yaml:"metadata"`
	Spec     NodeSpec   `json:"spec" yaml:"spec"`
	Status   NodeStatus `json:"status" yaml:"status"`
}

type NodeSpec struct {
	Unschedulable bool         `json:"unschedulable" yaml:"unschedulable"`
	Reserved      ResourceList `json:"reserved" yaml:"reserved"`
}

func (s NodeSpec) Validate() error {
	if err := s.Reserved.Validate(); err != nil {
		return fmt.Errorf("spec.reserved: %w", err)
	}
	return nil
}

type NodeStatus struct {
	Phase             NodePhase       `json:"phase" yaml:"phase"`
	Addresses         []NodeAddress   `json:"addresses" yaml:"addresses"`
	NodeInfo          NodeSystemInfo  `json:"nodeInfo" yaml:"nodeInfo"`
	Resources         ResourceStatus  `json:"resources" yaml:"resources"`
	Runtimes          []RuntimeInfo   `json:"runtimes" yaml:"runtimes"`
	Conditions        []NodeCondition `json:"conditions" yaml:"conditions"`
	LastHeartbeatTime *time.Time      `json:"lastHeartbeatTime,omitempty" yaml:"lastHeartbeatTime,omitempty"`
}

type NodePhase string

const (
	NodePending  NodePhase = "Pending"
	NodeReady    NodePhase = "Ready"
	NodeNotReady NodePhase = "NotReady"
	NodeUnknown  NodePhase = "Unknown"
)

type NodeAddress struct {
	Type    NodeAddressType `json:"type" yaml:"type"`
	Address string          `json:"address" yaml:"address"`
}

type NodeAddressType string

const (
	NodeHostName   NodeAddressType = "Hostname"
	NodeInternalIP NodeAddressType = "InternalIP"
	NodeExternalIP NodeAddressType = "ExternalIP"
)

type NodeSystemInfo struct {
	MachineID       string `json:"machineID" yaml:"machineID"`
	SystemUUID      string `json:"systemUUID" yaml:"systemUUID"`
	BootID          string `json:"bootID" yaml:"bootID"`
	Architecture    string `json:"architecture" yaml:"architecture"`
	OperatingSystem string `json:"operatingSystem" yaml:"operatingSystem"`
	OSImage         string `json:"osImage" yaml:"osImage"`
	KernelVersion   string `json:"kernelVersion" yaml:"kernelVersion"`
	AgentVersion    string `json:"agentVersion" yaml:"agentVersion"`
}

type NodeCondition struct {
	Type               NodeConditionType `json:"type" yaml:"type"`
	Status             ConditionStatus   `json:"status" yaml:"status"`
	Reason             string            `json:"reason" yaml:"reason"`
	Message            string            `json:"message" yaml:"message"`
	LastTransitionTime time.Time         `json:"lastTransitionTime" yaml:"lastTransitionTime"`
}

type NodeConditionType string

const (
	NodeConditionReady              NodeConditionType = "Ready"
	NodeConditionMemoryPressure     NodeConditionType = "MemoryPressure"
	NodeConditionDiskPressure       NodeConditionType = "DiskPressure"
	NodeConditionPIDPressure        NodeConditionType = "PIDPressure"
	NodeConditionNetworkUnavailable NodeConditionType = "NetworkUnavailable"
)

func (n Node) GetCondition(t NodeConditionType) (NodeCondition, bool) {
	for _, condition := range n.Status.Conditions {
		if condition.Type == t {
			return condition, true
		}
	}
	return NodeCondition{}, false
}

// IsReady requires a Ready phase and rejects a conflicting Ready condition.
func (n Node) IsReady() bool {
	if n.Status.Phase != NodeReady {
		return false
	}
	ready, ok := n.GetCondition(NodeConditionReady)
	return !ok || ready.Status == ConditionTrue
}

// IsSchedulable checks node-wide constraints before workload-specific resource and runtime checks.
func (n Node) IsSchedulable() bool {
	if n.Spec.Unschedulable || n.Metadata.DeletionTime != nil || !n.IsReady() {
		return false
	}
	for _, condition := range n.Status.Conditions {
		switch condition.Type {
		case NodeConditionMemoryPressure, NodeConditionDiskPressure, NodeConditionPIDPressure, NodeConditionNetworkUnavailable:
			if condition.Status == ConditionTrue {
				return false
			}
		}
	}
	return true
}

func (n Node) SupportsRuntime(t RuntimeType) bool {
	for _, runtime := range n.Status.Runtimes {
		if runtime.Type == t && runtime.Ready {
			return true
		}
	}
	return false
}

// Available uses Allocatable, which already excludes the host reservation.
func (n Node) Available() (ResourceList, error) {
	return n.Status.Resources.Available()
}
