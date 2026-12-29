package v1

// EventReason is an extensible machine-readable identifier.
type EventReason string

const (
	ReasonNodeRegistered       EventReason = "NodeRegistered"
	ReasonNodeReady            EventReason = "NodeReady"
	ReasonNodeNotReady         EventReason = "NodeNotReady"
	ReasonNodeHeartbeatTimeout EventReason = "NodeHeartbeatTimeout"
	ReasonNodeRemoved          EventReason = "NodeRemoved"

	ReasonInstanceCreated   EventReason = "InstanceCreated"
	ReasonInstanceStarted   EventReason = "InstanceStarted"
	ReasonInstanceStopped   EventReason = "InstanceStopped"
	ReasonInstanceRestarted EventReason = "InstanceRestarted"
	ReasonInstanceDeleted   EventReason = "InstanceDeleted"
	ReasonInstanceFailed    EventReason = "InstanceFailed"

	ReasonScheduled             EventReason = "Scheduled"
	ReasonFailedScheduling      EventReason = "FailedScheduling"
	ReasonInsufficientResources EventReason = "InsufficientResources"

	ReasonResourceReserved EventReason = "ResourceReserved"
	ReasonResourceBound    EventReason = "ResourceBound"
	ReasonResourceReleased EventReason = "ResourceReleased"
)
