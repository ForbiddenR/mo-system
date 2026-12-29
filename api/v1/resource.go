package v1

import (
	"errors"
	"fmt"
	"math"
)

const (
	MilliCPUPerCore int64 = 1000
	KiB             int64 = 1 << 10
	MiB             int64 = 1 << 20
	GiB             int64 = 1 << 30
	TiB             int64 = 1 << 40
)

// ResourceList measures CPU time in millicores, storage in bytes and GPUs in whole devices.
type ResourceList struct {
	CPUMilli    int64 `json:"cpuMilli" yaml:"cpuMilli"`
	MemoryBytes int64 `json:"memoryBytes" yaml:"memoryBytes"`
	DiskBytes   int64 `json:"diskBytes" yaml:"diskBytes"`
	GPU         int64 `json:"gpu" yaml:"gpu"`
}

type ResourceRequirements struct {
	Requests ResourceList `json:"requests" yaml:"requests"`
	// A zero limit leaves that resource uncapped by this specification.
	Limits ResourceList `json:"limits" yaml:"limits"`
}

type ResourceStatus struct {
	Capacity    ResourceList `json:"capacity" yaml:"capacity"`
	Allocatable ResourceList `json:"allocatable" yaml:"allocatable"`
	Allocated   ResourceList `json:"allocated" yaml:"allocated"`
	Usage       ResourceList `json:"usage" yaml:"usage"`
}

// Available uses reservations, independent of measured usage.
func (s ResourceStatus) Available() (ResourceList, error) {
	return s.Allocatable.Sub(s.Allocated)
}

// Add returns the component-wise sum or an error if any field overflows.
func (r ResourceList) Add(other ResourceList) (ResourceList, error) {
	return r.combine(other, checkedAdd)
}

// Sub preserves negative balances so callers can detect overcommitment.
func (r ResourceList) Sub(other ResourceList) (ResourceList, error) {
	return r.combine(other, checkedSub)
}

func checkedAdd(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}

func checkedSub(a, b int64) (int64, bool) {
	if (b > 0 && a < math.MinInt64+b) || (b < 0 && a > math.MaxInt64+b) {
		return 0, false
	}
	return a - b, true
}

func (r ResourceList) combine(other ResourceList, op func(int64, int64) (int64, bool)) (ResourceList, error) {
	var ok bool
	if r.CPUMilli, ok = op(r.CPUMilli, other.CPUMilli); !ok {
		return ResourceList{}, errors.New("cpuMilli overflow")
	}
	if r.MemoryBytes, ok = op(r.MemoryBytes, other.MemoryBytes); !ok {
		return ResourceList{}, errors.New("memoryBytes overflow")
	}
	if r.DiskBytes, ok = op(r.DiskBytes, other.DiskBytes); !ok {
		return ResourceList{}, errors.New("diskBytes overflow")
	}
	if r.GPU, ok = op(r.GPU, other.GPU); !ok {
		return ResourceList{}, errors.New("gpu overflow")
	}
	return r, nil
}

// Fits rejects negative requests and requires enough capacity in every dimension.
func (r ResourceList) Fits(request ResourceList) bool {
	return !request.HasNegative() && r.CPUMilli >= request.CPUMilli &&
		r.MemoryBytes >= request.MemoryBytes && r.DiskBytes >= request.DiskBytes && r.GPU >= request.GPU
}

func (r ResourceList) IsZero() bool {
	return r == ResourceList{}
}

func (r ResourceList) HasNegative() bool {
	return r.CPUMilli < 0 || r.MemoryBytes < 0 || r.DiskBytes < 0 || r.GPU < 0
}

func (r ResourceList) Validate() error {
	var errs []error
	if r.CPUMilli < 0 {
		errs = append(errs, errors.New("cpuMilli must be nonnegative"))
	}
	if r.MemoryBytes < 0 {
		errs = append(errs, errors.New("memoryBytes must be nonnegative"))
	}
	if r.DiskBytes < 0 {
		errs = append(errs, errors.New("diskBytes must be nonnegative"))
	}
	if r.GPU < 0 {
		errs = append(errs, errors.New("gpu must be nonnegative"))
	}
	return errors.Join(errs...)
}

func (r ResourceRequirements) Validate() error {
	var errs []error
	if err := r.Requests.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("requests: %w", err))
	}
	if err := r.Limits.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("limits: %w", err))
	}
	check := func(field string, request, limit int64) {
		if limit > 0 && request > limit {
			errs = append(errs, fmt.Errorf("requests.%s exceeds limits.%s", field, field))
		}
	}
	check("cpuMilli", r.Requests.CPUMilli, r.Limits.CPUMilli)
	check("memoryBytes", r.Requests.MemoryBytes, r.Limits.MemoryBytes)
	check("diskBytes", r.Requests.DiskBytes, r.Limits.DiskBytes)
	check("gpu", r.Requests.GPU, r.Limits.GPU)
	return errors.Join(errs...)
}
