package v1

import "errors"

// VirtualMachineSpec is shared by KVM and Firecracker. Requests set the guest memory.
type VirtualMachineSpec struct {
	VCPUs        int32  `json:"vcpus" yaml:"vcpus"`
	CPUModel     string `json:"cpuModel,omitempty" yaml:"cpuModel,omitempty"`
	Architecture string `json:"architecture,omitempty" yaml:"architecture,omitempty"`
	Firmware     string `json:"firmware,omitempty" yaml:"firmware,omitempty"`
}

func (s InstanceSpec) validateVM() error {
	var errs []error
	if s.VM == nil {
		errs = append(errs, errors.New("spec.vm is required"))
	} else if s.VM.VCPUs <= 0 {
		errs = append(errs, errors.New("spec.vm.vcpus must be positive"))
	}
	memory := s.Resources.Requests.MemoryBytes
	if memory <= 0 {
		errs = append(errs, errors.New("spec.resources.requests.memoryBytes must be positive for a VM"))
	}
	if s.Resources.Limits.MemoryBytes != memory {
		errs = append(errs, errors.New("spec.resources.limits.memoryBytes must equal requests.memoryBytes for a VM"))
	}
	return errors.Join(errs...)
}
