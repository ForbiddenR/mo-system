package v1

import (
	"errors"
	"strings"
	"uuid"
)

// ObjectReference preserves the resource identity even after deletion.
type ObjectReference struct {
	APIVersion string    `json:"apiVersion" yaml:"apiVersion"`
	Kind       string    `json:"kind" yaml:"kind"`
	UID        uuid.UUID `json:"uid" yaml:"uid"`
	Name       string    `json:"name" yaml:"name"`
	Namespace  string    `json:"namespace,omitempty" yaml:"namespace,omitempty"`
}

func (r ObjectReference) Validate() error {
	return r.validate("")
}

func (r ObjectReference) validate(prefix string) error {
	var errs []error
	if strings.TrimSpace(r.APIVersion) == "" {
		errs = append(errs, errors.New(prefix+"apiVersion is required"))
	}
	if strings.TrimSpace(r.Kind) == "" {
		errs = append(errs, errors.New(prefix+"kind is required"))
	}
	if r.UID == uuid.Nil() {
		errs = append(errs, errors.New(prefix+"uid must not be nil"))
	}
	if strings.TrimSpace(r.Name) == "" {
		errs = append(errs, errors.New(prefix+"name is required"))
	}
	return errors.Join(errs...)
}
