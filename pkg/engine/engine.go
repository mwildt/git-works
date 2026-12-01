package engine

import (
	"context"
	"uuid"
)

// Workload beschreibt einen zu startenden/stoppenden Workload unabhaengig
// vom verwendeten Backend (GitLab-Pipeline, Docker-Socket, Kubernetes).
// Params enthaelt die typspezifischen Variablen, die das jeweilige Backend
// benoetigt (z.B. Port, Passwort, Action-Parameter).
type Workload struct {
	Id          uuid.UUID
	WorkspaceId uuid.UUID
	Type        string
	Params      map[string]string
}

// Engine kapselt das Starten, Stoppen und den Health-Check von Workloads.
type Engine interface {
	Start(ctx context.Context, workload Workload) error
	Stop(ctx context.Context, workload Workload) error
	Health(ctx context.Context, workload Workload) (bool, error)
	// List ist asynchron: synchrone Backends (Docker, Kubernetes) rufen
	// onListed direkt mit der Liste der laufenden Workloads auf; asynchrone
	// Backends (GitLab) stoessen einen Sync an und liefern das Ergebnis
	// ueber ihren eigenen Antwortkanal (z.B. HTTP-Callback), der Abgleich
	// erfolgt serverseitig.
	List(ctx context.Context, onListed func([]Workload)) error
}
