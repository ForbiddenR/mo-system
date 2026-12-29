package v1

import (
	"errors"
	"strings"
	"time"
	"uuid"
)

// Event records an occurrence affecting a resource. Messages must omit secrets.
type Event struct {
	TypeMeta  `yaml:",inline"`
	Metadata  ObjectMeta       `json:"metadata" yaml:"metadata"`
	Type      EventType        `json:"type" yaml:"type"`
	Reason    EventReason      `json:"reason" yaml:"reason"`
	Message   string           `json:"message" yaml:"message"`
	Regarding ObjectReference  `json:"regarding" yaml:"regarding"`
	Related   *ObjectReference `json:"related,omitempty" yaml:"related,omitempty"`
	Source    EventSource      `json:"source" yaml:"source"`
	// EventTime records when the source observed the event, before server persistence.
	EventTime time.Time `json:"eventTime" yaml:"eventTime"`
}

type EventType string

const (
	EventNormal  EventType = "Normal"
	EventWarning EventType = "Warning"
	EventError   EventType = "Error"
)

type EventSource struct {
	Component EventComponent `json:"component" yaml:"component"`
	Host      string         `json:"host,omitempty" yaml:"host,omitempty"`
}

type EventComponent string

const (
	ComponentAPIServer  EventComponent = "apiserver"
	ComponentScheduler  EventComponent = "scheduler"
	ComponentController EventComponent = "controller"
	ComponentAgent      EventComponent = "agent"
	ComponentRuntime    EventComponent = "runtime"
)

func (e Event) IsNormal() bool  { return e.Type == EventNormal }
func (e Event) IsWarning() bool { return e.Type == EventWarning }
func (e Event) IsError() bool   { return e.Type == EventError }

func (e Event) RelatesTo(uid uuid.UUID) bool {
	return uid != uuid.Nil() && (e.Regarding.UID == uid || (e.Related != nil && e.Related.UID == uid))
}

func (e Event) Validate() error {
	var errs []error
	switch e.Type {
	case EventNormal, EventWarning, EventError:
	default:
		errs = append(errs, errors.New("type must be Normal, Warning or Error"))
	}
	if strings.TrimSpace(string(e.Reason)) == "" {
		errs = append(errs, errors.New("reason is required"))
	}
	if strings.TrimSpace(e.Message) == "" {
		errs = append(errs, errors.New("message is required"))
	}
	errs = append(errs, e.Regarding.validate("regarding."))
	if e.Related != nil {
		errs = append(errs, e.Related.validate("related."))
	}
	switch e.Source.Component {
	case ComponentAPIServer, ComponentScheduler, ComponentController, ComponentAgent, ComponentRuntime:
	default:
		errs = append(errs, errors.New("source.component must be apiserver, scheduler, controller, agent or runtime"))
	}
	if e.EventTime.IsZero() {
		errs = append(errs, errors.New("eventTime is required"))
	}
	return errors.Join(errs...)
}
