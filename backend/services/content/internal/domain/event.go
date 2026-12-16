package domain

// Subjects of the events Content emits.
const (
	EventTranscodeRequested = "transcode.requested"
	EventSourceReady        = "source.ready"
	// Approval makes a source visible to viewers and takedown hides it.
	EventSourceApproved = "source.approved"
	EventSourceTakenDown    = "source.taken_down"
)
