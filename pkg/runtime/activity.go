package runtime

import (
	"time"
	"uuid"
)

type WorkloadActivity struct {
	WorkloadId   uuid.UUID
	LastActivity time.Time
}
