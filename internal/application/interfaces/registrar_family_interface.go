package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarFamilyService is the admin API's view of registrar families (ADR
// 0025). A family's EPP policy is assigned through EPPPolicyService.
type RegistrarFamilyService interface {
	ListFamilies(ctx context.Context) ([]*entities.RegistrarFamily, error)
	GetFamily(ctx context.Context, name string) (*entities.RegistrarFamily, error)
	// SaveFamily creates or replaces the named family and its members; its
	// EPP policy is kept.
	SaveFamily(ctx context.Context, name string, cmd commands.SaveRegistrarFamilyCommand) (*entities.RegistrarFamily, error)
	DeleteFamily(ctx context.Context, name string) error
}
