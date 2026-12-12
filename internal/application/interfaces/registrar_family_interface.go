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
	// FamilyOf returns the family the registrar is in, nil if it is in
	// none; entities.ErrRegistrarNotFound for an unknown registrar.
	FamilyOf(ctx context.Context, clid string) (*entities.RegistrarFamily, error)
	// Report returns the domains under management by family, for the
	// domains filter keeps.
	Report(ctx context.Context, filter entities.RegistrarFamilyReportFilter) (*entities.RegistrarFamilyReport, error)
	// Suggestions returns what the shipped catalogue of known groups would
	// change here, without what was dismissed.
	Suggestions(ctx context.Context) (*entities.RegistrarFamilySuggestions, error)
	// ApplySuggestions accepts suggestions, in one transaction, and says
	// which were applied and which were not, and why.
	ApplySuggestions(ctx context.Context, cmd commands.ApplyRegistrarFamilySuggestionsCommand) (*entities.RegistrarFamilySuggestionsApplied, error)
	// DismissSuggestions dismisses the named suggestions that are due.
	DismissSuggestions(ctx context.Context, cmd commands.DismissRegistrarFamilySuggestionsCommand) error
	// RestoreSuggestions makes every dismissed suggestion due again.
	RestoreSuggestions(ctx context.Context) error
	// SaveFamily creates or replaces the named family and its members; its
	// EPP policy is kept. Changing the members of a family that has an EPP
	// policy, or deleting it, changes who is limited on EPP, and is
	// entities.ErrRegistrarFamilyLimited unless the command says the caller
	// may do that.
	SaveFamily(ctx context.Context, name string, cmd commands.SaveRegistrarFamilyCommand) (*entities.RegistrarFamily, error)
	DeleteFamily(ctx context.Context, name string, cmd commands.DeleteRegistrarFamilyCommand) error
}
