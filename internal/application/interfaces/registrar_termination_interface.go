package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarTerminationService records where a terminated registrar's gTLD
// domains are to land (ADR 0028, decision 8, step 3).
type RegistrarTerminationService interface {
	// SetDestination records the gaining registrar or registrars of the
	// case and returns the case as stored. It moves no domain.
	SetDestination(ctx context.Context, caseID int64, cmd *commands.SetTerminationDestinationCommand) (*entities.RegistrarTerminationCase, error)
}
