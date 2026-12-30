package repository

import (
	"time"

	v1 "github.com/ForbiddenR/mo-system/api/v1"
)

func dbTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

func dbTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	value := dbTime(*t)
	return &value
}

// Use nonNilMap and nonNilSlice for JSONB columns that require an object or array.
func nonNilMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return make(map[K]V)
	}
	return m
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// resourceScanDest expects cpu_milli, memory_bytes, disk_bytes, gpu in that order.
func resourceScanDest(r *v1.ResourceList) []any {
	return []any{&r.CPUMilli, &r.MemoryBytes, &r.DiskBytes, &r.GPU}
}
