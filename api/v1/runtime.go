package v1

type RuntimeType string

const (
	RuntimeKVM         RuntimeType = "kvm"
	RuntimeContainer   RuntimeType = "container"
	RuntimeProcess     RuntimeType = "process"
	RuntimeFirecracker RuntimeType = "firecracker"
)

// RuntimeInfo describes a runtime detected on a node.
type RuntimeInfo struct {
	Type    RuntimeType `json:"type" yaml:"type"`
	Version string      `json:"version" yaml:"version"`
	Ready   bool        `json:"ready" yaml:"ready"`
}
