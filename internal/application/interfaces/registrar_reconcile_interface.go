package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RegistrarReconcileService reconciles the registrars with the directory
// of IANA registrars and reads the termination cases that opens (ADR 0028).
type RegistrarReconcileService interface {
	// Reconcile runs the job once. The result is never nil.
	Reconcile(ctx context.Context) (*queries.RegistrarReconcileResult, error)
	// ListTerminationCases returns the cases, newest first; openOnly
	// leaves out the closed ones.
	ListTerminationCases(ctx context.Context, openOnly bool) ([]*entities.RegistrarTerminationCase, error)
}
