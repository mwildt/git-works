package opencode

import "uuid"

type (
	WorkloadUpstreamFailedEvent struct {
		WorkloadId uuid.UUID
		Url        string
	}
)
