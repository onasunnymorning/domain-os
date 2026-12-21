package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// UnconnectedRegistrarService reads and sets the rules for registrars that
// are not connected, and reports where they stand (ADR 0028, decision 5).
type UnconnectedRegistrarService interface {
	// Rules returns the rules in force.
	Rules(ctx context.Context) (entities.UnconnectedRegistrarRules, error)
	// SetRules validates and stores the rules, and releases every hold.
	SetRules(ctx context.Context, rules entities.UnconnectedRegistrarRules) (entities.UnconnectedRegistrarRules, error)
	// Standing returns the registrars whose expiry processing is held and
	// the poll queues of registrars that are not connected.
	Standing(ctx context.Context) (*queries.UnconnectedRegistrarStanding, error)
	// WarnPollQueues raises registrar.poll_queue_warning for each
	// registrar that is not connected and whose queue has reached the
	// threshold, and returns them.
	WarnPollQueues(ctx context.Context) ([]queries.RegistrarPollQueueDepth, error)
}
