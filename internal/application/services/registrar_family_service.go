package services

import (
	"context"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// RegistrarFamilyService manages registrar families (entities.RegistrarFamily,
// ADR 0025). Every change is one repository transaction with its outbox
// event, which records the actor and the family before and after.
type RegistrarFamilyService struct {
	repo       repositories.RegistrarFamilyRepository
	registrars repositories.RegistrarRepository
	now        func() time.Time
}

// NewRegistrarFamilyService returns the service. registrars checks that a
// family's members exist.
func NewRegistrarFamilyService(repo repositories.RegistrarFamilyRepository, registrars repositories.RegistrarRepository) *RegistrarFamilyService {
	return &RegistrarFamilyService{repo: repo, registrars: registrars, now: time.Now}
}

// ListFamilies returns every registrar family.
func (s *RegistrarFamilyService) ListFamilies(ctx context.Context) ([]*entities.RegistrarFamily, error) {
	return s.repo.ListFamilies(ctx)
}

// GetFamily returns a registrar family.
func (s *RegistrarFamilyService) GetFamily(ctx context.Context, name string) (*entities.RegistrarFamily, error) {
	return s.repo.GetFamily(ctx, name)
}

// SaveFamily creates or replaces the named family. Its members must be
// registrars, in no other family. Its EPP policy is kept: a new family has
// none.
func (s *RegistrarFamilyService) SaveFamily(ctx context.Context, name string, cmd commands.SaveRegistrarFamilyCommand) (*entities.RegistrarFamily, error) {
	f, err := entities.NewRegistrarFamily(name, cmd.DisplayName, cmd.Description, cmd.Members)
	if err != nil {
		return nil, err
	}
	for _, m := range f.Members {
		if _, err := s.registrars.GetByClID(ctx, m.String(), false); err != nil {
			return nil, fmt.Errorf("family member %s: %w", m, err)
		}
	}
	f.UpdatedAt, f.UpdatedBy = saveTime(s.now()), actorOf(ctx)
	err = s.repo.SaveFamily(ctx, f, func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error) {
		if cmd.CreateOnly && before != nil {
			return nil, fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyExists, name)
		}
		if cmd.ExpectedUpdatedAt != nil && (before == nil || !before.UpdatedAt.Equal(*cmd.ExpectedUpdatedAt)) {
			return nil, fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyChanged, name)
		}
		return []entities.DomainEvent{changeEvent(ctx, entities.EventRegistrarFamilySaved, name, fmt.Sprintf("Registrar family %s saved", name), f, before, f)}, nil
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

// DeleteFamily deletes a family; its members belong to none.
func (s *RegistrarFamilyService) DeleteFamily(ctx context.Context, name string) error {
	return s.repo.DeleteFamily(ctx, name, func(before *entities.RegistrarFamily) []entities.DomainEvent {
		return []entities.DomainEvent{changeEvent(ctx, entities.EventRegistrarFamilyDeleted, name, fmt.Sprintf("Registrar family %s deleted", name), before, before, nil)}
	})
}
