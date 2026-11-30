package vscode

import "uuid"

type (
	WorkloadUpstreamFailedEvent struct {
		WorkloadId uuid.UUID
		Url        string
	}
)
