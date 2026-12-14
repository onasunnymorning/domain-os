package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// PhaseService is the interface for the phase service
type PhaseService interface {
	CreatePhase(ctx context.Context, cmd *commands.CreatePhaseCommand) (*entities.Phase, error)
	GetPhaseByTLDAndName(ctx context.Context, tld, name string) (*entities.Phase, error)
	DeletePhaseByTLDAndName(ctx context.Context, scope entities.RegistryScope, tld, name string) error
	ListPhasesByTLD(ctx context.Context, tld string, pageSize int, pageCursor string) ([]*entities.Phase, error)
	ListActivePhasesByTLD(ctx context.Context, tld string, pageSize int, pageCursor string) ([]*entities.Phase, error)
	ListActiveGAPhases(ctx context.Context, pageSize int, pageCursor string) ([]*entities.Phase, error)
	EndPhase(ctx context.Context, cmd *commands.EndPhaseCommand) (*entities.Phase, error)
	// ChangePhase reads a phase, applies change and saves it as one write:
	// no other write to the TLD's phases happens in between. change's
	// error is returned as it is and nothing is saved.
	ChangePhase(ctx context.Context, tld, name string, change func(*entities.Phase) error) (*entities.Phase, error)
	// SetLifecyclePolicy names the lifecycle policy a phase follows (ADR
	// 0023), within scope: a TLD outside it is entities.ErrTLDNotFound.
	SetLifecyclePolicy(ctx context.Context, scope entities.RegistryScope, cmd *commands.SetPhaseLifecyclePolicyCommand) (*entities.Phase, error)
	// SetLaunchSettings replaces a launch phase's launch settings (ADR
	// 0024), within scope: a TLD outside it is entities.ErrTLDNotFound.
	SetLaunchSettings(ctx context.Context, scope entities.RegistryScope, cmd *commands.SetLaunchSettingsCommand) (*entities.Phase, error)
}
