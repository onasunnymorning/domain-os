package services

import (
	"context"
	"fmt"
	"slices"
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
	catalogue  *entities.RegistrarFamilyCatalogue
	now        func() time.Time
}

// NewRegistrarFamilyService returns the service. registrars checks that a
// family's members exist. catalogue is the shipped list of known groups
// that suggestions come from; nil suggests nothing.
func NewRegistrarFamilyService(repo repositories.RegistrarFamilyRepository, registrars repositories.RegistrarRepository, catalogue *entities.RegistrarFamilyCatalogue) *RegistrarFamilyService {
	if catalogue == nil {
		catalogue = &entities.RegistrarFamilyCatalogue{}
	}
	return &RegistrarFamilyService{repo: repo, registrars: registrars, catalogue: catalogue, now: time.Now}
}

// ListFamilies returns every registrar family.
func (s *RegistrarFamilyService) ListFamilies(ctx context.Context) ([]*entities.RegistrarFamily, error) {
	return s.repo.ListFamilies(ctx)
}

// GetFamily returns a registrar family.
func (s *RegistrarFamilyService) GetFamily(ctx context.Context, name string) (*entities.RegistrarFamily, error) {
	return s.repo.GetFamily(ctx, name)
}

// FamilyOf returns the family the registrar is in, nil if it is in none.
func (s *RegistrarFamilyService) FamilyOf(ctx context.Context, clid string) (*entities.RegistrarFamily, error) {
	if _, err := s.registrars.GetByClID(ctx, clid, false); err != nil {
		return nil, err
	}
	return s.repo.GetFamilyOf(ctx, entities.ClIDType(clid))
}

// SaveFamily creates or replaces the named family. Its members must be
// registrars, in no other family. Its EPP policy is kept: a new family has
// none. The members of a family that has one are limited together, so
// changing them needs cmd.MayChangeEPPLimits.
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
		if before != nil && before.EPPPolicy != "" && !cmd.MayChangeEPPLimits && !before.SameMembers(f.Members) {
			return nil, fmt.Errorf("%w: %s has the policy %s", entities.ErrRegistrarFamilyLimited, name, before.EPPPolicy)
		}
		return []entities.DomainEvent{changeEvent(ctx, entities.EventRegistrarFamilySaved, name, fmt.Sprintf("Registrar family %s saved", name), f, before, f)}, nil
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

// DeleteFamily deletes a family; its members belong to none. Deleting a
// family that has an EPP policy lifts its limits, so it needs
// cmd.MayChangeEPPLimits.
func (s *RegistrarFamilyService) DeleteFamily(ctx context.Context, name string, cmd commands.DeleteRegistrarFamilyCommand) error {
	return s.repo.DeleteFamily(ctx, name, func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error) {
		if before.EPPPolicy != "" && !cmd.MayChangeEPPLimits {
			return nil, fmt.Errorf("%w: %s has the policy %s", entities.ErrRegistrarFamilyLimited, name, before.EPPPolicy)
		}
		return []entities.DomainEvent{changeEvent(ctx, entities.EventRegistrarFamilyDeleted, name, fmt.Sprintf("Registrar family %s deleted", name), before, before, nil)}, nil
	})
}

// Suggestions returns what the catalogue would change here, without what
// was dismissed.
func (s *RegistrarFamilyService) Suggestions(ctx context.Context) (*entities.RegistrarFamilySuggestions, error) {
	st, err := s.repo.FamilySuggestionState(ctx, s.catalogue.IANAIDs())
	if err != nil {
		return nil, err
	}
	out := &entities.RegistrarFamilySuggestions{
		CatalogueAsOf: s.catalogue.AsOf,
		Suggestions:   s.catalogue.Suggest(st),
		Dismissed:     s.catalogue.DismissedCount(st),
	}
	if out.Suggestions == nil {
		out.Suggestions = []entities.RegistrarFamilySuggestion{}
	}
	return out, nil
}

// Why a suggestion that was asked for is not applied.
const (
	suggestionNotDue        = "it is no longer suggested: the families or the registrars changed, or it was dismissed"
	suggestionNeedsEPPAdmin = "it changes the members of a family that has an EPP policy, which needs the permission to change EPP limits"
)

// ApplySuggestions accepts the named suggestions, or all, as they are due at
// the moment of the change: one that no longer is, is skipped, not failed.
// So is one that changes who is in a family that has an EPP policy, without
// cmd.MayChangeEPPLimits. Everything applied is one transaction, with an
// event for each family it changes.
func (s *RegistrarFamilyService) ApplySuggestions(ctx context.Context, cmd commands.ApplyRegistrarFamilySuggestionsCommand) (*entities.RegistrarFamilySuggestionsApplied, error) {
	if cmd.All == (len(cmd.IDs) > 0) {
		return nil, fmt.Errorf("%w: name the suggestions to apply (ids), or all of them (all), not both", entities.ErrInvalidRegistrarFamily)
	}
	out := &entities.RegistrarFamilySuggestionsApplied{}
	at, by := saveTime(s.now()), actorOf(ctx)
	err := s.repo.ChangeFamilies(ctx, s.catalogue.IANAIDs(), func(st *entities.RegistrarFamilySuggestionState) ([]*entities.RegistrarFamily, []entities.DomainEvent, error) {
		out.Applied, out.Skipped = []entities.RegistrarFamilySuggestion{}, []entities.RegistrarFamilySuggestionSkipped{}
		due := s.catalogue.Suggest(st)
		wanted := due
		if !cmd.All {
			byID := map[string]entities.RegistrarFamilySuggestion{}
			for _, sg := range due {
				byID[sg.ID] = sg
			}
			wanted = nil
			seen := map[string]bool{}
			for _, id := range cmd.IDs {
				if seen[id] {
					continue
				}
				seen[id] = true
				sg, ok := byID[id]
				if !ok {
					out.Skipped = append(out.Skipped, entities.RegistrarFamilySuggestionSkipped{ID: id, Reason: suggestionNotDue})
					continue
				}
				wanted = append(wanted, sg)
			}
		}
		for _, sg := range wanted {
			if sg.ChangesEPPLimits && !cmd.MayChangeEPPLimits {
				out.Skipped = append(out.Skipped, entities.RegistrarFamilySuggestionSkipped{ID: sg.ID, Reason: suggestionNeedsEPPAdmin})
				continue
			}
			out.Applied = append(out.Applied, sg)
		}
		before := map[string]*entities.RegistrarFamily{}
		for _, f := range st.Families {
			before[f.Name] = f
		}
		changed := entities.ApplyRegistrarFamilySuggestions(st.Families, out.Applied)
		events := make([]entities.DomainEvent, len(changed))
		for i, f := range changed {
			f.UpdatedAt, f.UpdatedBy = at, by
			// A typed nil would be a non-nil interface in the event.
			var was interface{}
			if b := before[f.Name]; b != nil {
				was = b
			}
			events[i] = changeEvent(ctx, entities.EventRegistrarFamilySaved, f.Name, fmt.Sprintf("Registrar family %s saved from the catalogue of %s", f.Name, s.catalogue.AsOf), f, was, f)
		}
		return changed, events, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DismissSuggestions dismisses the named suggestions that are due, so they
// are not offered again. An ID that names none is ignored: nothing is kept
// for what was never suggested.
func (s *RegistrarFamilyService) DismissSuggestions(ctx context.Context, cmd commands.DismissRegistrarFamilySuggestionsCommand) error {
	if len(cmd.IDs) == 0 {
		return fmt.Errorf("%w: name the suggestions to dismiss (ids)", entities.ErrInvalidRegistrarFamily)
	}
	st, err := s.repo.FamilySuggestionState(ctx, s.catalogue.IANAIDs())
	if err != nil {
		return err
	}
	var ids []string
	for _, sg := range s.catalogue.Suggest(st) {
		if slices.Contains(cmd.IDs, sg.ID) {
			ids = append(ids, sg.ID)
		}
	}
	return s.repo.DismissFamilySuggestions(ctx, ids, saveTime(s.now()), actorOf(ctx))
}

// RestoreSuggestions makes every dismissed suggestion due again.
func (s *RegistrarFamilyService) RestoreSuggestions(ctx context.Context) error {
	return s.repo.RestoreFamilySuggestions(ctx)
}

// Report returns the domains under management by family, with the
// registrars in no family as one line. Families are platform-wide and so is
// the report: it counts every tenant's domains, as the domain count does.
func (s *RegistrarFamilyService) Report(ctx context.Context, filter entities.RegistrarFamilyReportFilter) (*entities.RegistrarFamilyReport, error) {
	if !filter.CreatedAfter.IsZero() && !filter.CreatedBefore.IsZero() && !filter.CreatedAfter.Before(filter.CreatedBefore) {
		return nil, fmt.Errorf("%w: created_after must be before created_before", entities.ErrInvalidRegistrarFamily)
	}
	// The counts first: a family made between the two reads is then listed
	// with no domains, rather than its domains counted as unaffiliated.
	counts, err := s.repo.FamilyDomainCounts(ctx, filter)
	if err != nil {
		return nil, err
	}
	families, err := s.repo.ListFamilies(ctx)
	if err != nil {
		return nil, err
	}
	return entities.NewRegistrarFamilyReport(filter, families, counts), nil
}
