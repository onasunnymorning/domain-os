package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RefreshRegistrarLookup asks the public services about one registrar and
// stores what they say (ADR 0027, "What is asked about one registrar"). It
// asks, in order and never less than a second apart:
//
//  1. the RDAP service of the registry that holds the registrar's own
//     domain, for that domain's sponsoring registrar. The domain is worked
//     out from the website ICANN lists for the registrar, and the service
//     is the one IANA's bootstrap file names for the domain's TLD;
//  2. the registrar's own RDAP service, as IANA's list names it, for the
//     same domain, unless the registry said another registrar sponsors it;
//  3. the registry WHOIS service, for its record of the registrar by the
//     name IANA's list gives it.
//
// What each answer is worth is decided by entities.NewRegistrarLookupAnswer;
// this only asks and records. A service that fails does not fail the
// lookup, and the answer it gave before stands. The error is for a request
// that could not be attempted at all: an ID that is not one, a registrar
// IANA's list does not have, the store failing, or the context ending.
func (s *ReferenceService) RefreshRegistrarLookup(ctx context.Context, gurID int, force bool) (*queries.RegistrarLookupRefresh, error) {
	if gurID <= 0 {
		return nil, fmt.Errorf("%w: %d is not an IANA registrar ID", entities.ErrReferenceEntryInvalid, gurID)
	}
	stored, err := s.repo.GetRegistrarLookup(ctx, gurID)
	if err != nil {
		return nil, err
	}
	result := &queries.RegistrarLookupRefresh{GurID: gurID, Lookup: stored}
	on := map[string]bool{}
	for _, source := range entities.RegistrarLookupSources() {
		on[source] = s.lookups != nil && s.lookups.Enabled(source)
	}
	if !on[entities.RegistrarLookupRegistryRDAP] && !on[entities.RegistrarLookupRegistrarRDAP] && !on[entities.RegistrarLookupRegistryWHOIS] {
		result.Outcome = queries.ReferenceDisabled
		return result, nil
	}
	now := s.now()
	if stored != nil {
		if due := stored.DueAt(s.lookupInterval, force); now.Before(due) {
			result.Outcome, result.DueAt = queries.ReferenceSkipped, &due
			return result, nil
		}
	}
	registrar, err := s.repo.GetIANARegistrar(ctx, gurID)
	if err != nil {
		return nil, err
	}
	if registrar == nil {
		return nil, fmt.Errorf("%w: %d", entities.ErrReferenceRegistrarUnknown, gurID)
	}
	accredited, err := s.repo.GetAccreditedRegistrar(ctx, gurID)
	if err != nil {
		return nil, err
	}
	var domains []string
	if accredited != nil {
		domains = entities.RegistrarLookupDomains(accredited.URL)
	}

	asked := false
	pace := func() error {
		if !asked {
			asked = true
			return nil
		}
		return s.wait(ctx, s.rdapPace)
	}
	// answer turns what a request returned into the service's answer. An
	// address or a name the worker may not ask with will not get better by
	// asking again, so it counts as not asked and not as a failure.
	answer := func(source string, draft *entities.RegistrarLookupAnswer, err error) (entities.RegistrarLookupAnswer, error) {
		a := entities.RegistrarLookupAnswer{Source: source}
		switch {
		case err == nil && draft != nil:
			a = *draft
			a.Source = source
		case ctx.Err() != nil:
			return a, ctx.Err()
		case errors.Is(err, entities.ErrReferenceNotFound):
			a.Outcome, a.Detail, a.FetchedAt = entities.RegistrarLookupNotFound, err.Error(), s.now()
		case errors.Is(err, entities.ErrRegistrarLookupAddress), errors.Is(err, entities.ErrReferenceEntryInvalid), errors.Is(err, entities.ErrReferenceSourceDisabled):
			a.Outcome, a.Detail = entities.RegistrarLookupNotAsked, err.Error()
		default:
			a.Outcome, a.Detail = entities.RegistrarLookupFailed, registrarLookupFailure(err)
		}
		valid, verr := entities.NewRegistrarLookupAnswer(gurID, a)
		if verr != nil {
			// The service answered something this registry does not keep.
			return entities.RegistrarLookupAnswer{Source: source, Outcome: entities.RegistrarLookupFailed, Detail: verr.Error()}, nil
		}
		return valid, nil
	}
	notAsked := func(source, why string) entities.RegistrarLookupAnswer {
		return entities.RegistrarLookupAnswer{Source: source, Outcome: entities.RegistrarLookupNotAsked, Detail: why}
	}
	const off = "the installation does not let a lookup ask this service"

	// 1. The registry that holds the registrar's own domain.
	domain := ""
	registry := notAsked(entities.RegistrarLookupRegistryRDAP, off)
	switch {
	case !on[entities.RegistrarLookupRegistryRDAP]:
	case accredited == nil:
		registry.Detail = "ICANN's list of accredited registrars has no entry for the registrar, so its website is not known"
	case len(domains) == 0:
		registry.Detail = "ICANN's list gives the registrar no website a domain can be read from"
	default:
		registry.Detail = ""
		for _, name := range domains {
			tld := name[strings.LastIndex(name, ".")+1:]
			root, err := s.repo.GetRootTLD(ctx, tld)
			if err != nil {
				return nil, err
			}
			if (root == nil || root.RDAPBaseURL == "") && registry.Outcome != entities.RegistrarLookupNotAsked {
				continue
			}
			if root == nil || root.RDAPBaseURL == "" {
				registry.Detail = fmt.Sprintf("IANA's bootstrap file names no RDAP service for .%s", tld)
				continue
			}
			if err := pace(); err != nil {
				return nil, err
			}
			draft, ferr := s.lookups.FetchRegistrarFromRDAP(ctx, root.RDAPBaseURL, name)
			if registry, err = answer(entities.RegistrarLookupRegistryRDAP, draft, ferr); err != nil {
				return nil, err
			}
			if registry.Outcome != entities.RegistrarLookupNotFound {
				// The registry knows the name, or could not say: the names
				// above it are not tried.
				domain = name
				break
			}
		}
		if domain == "" {
			domain = domains[0]
		}
	}

	// 2. The registrar's own RDAP service, about the same domain.
	own := notAsked(entities.RegistrarLookupRegistrarRDAP, off)
	switch {
	case !on[entities.RegistrarLookupRegistrarRDAP]:
	case domain == "":
		own.Detail = "no domain of the registrar's is known to ask about"
	case registry.Outcome == entities.RegistrarLookupOtherRegistrar:
		own.Detail = fmt.Sprintf("%s is sponsored by another registrar, so the registrar's own service has no record of it", domain)
	case strings.TrimSpace(registrar.RdapURL) == "":
		own.Detail = "IANA's list names no RDAP service for the registrar"
	default:
		if err := pace(); err != nil {
			return nil, err
		}
		draft, ferr := s.lookups.FetchRegistrarFromRDAP(ctx, registrar.RdapURL, domain)
		if own, err = answer(entities.RegistrarLookupRegistrarRDAP, draft, ferr); err != nil {
			return nil, err
		}
	}

	// 3. The registry WHOIS service, by the registrar's name.
	whois := notAsked(entities.RegistrarLookupRegistryWHOIS, off)
	if on[entities.RegistrarLookupRegistryWHOIS] {
		if err := pace(); err != nil {
			return nil, err
		}
		draft, ferr := s.lookups.FetchRegistrarFromWHOIS(ctx, registrar.Name)
		if whois, err = answer(entities.RegistrarLookupRegistryWHOIS, draft, ferr); err != nil {
			return nil, err
		}
	}

	lookup, err := entities.NewRegistrarLookup(gurID, domain, now, []entities.RegistrarLookupAnswer{registry, own, whois})
	if err != nil {
		return nil, err
	}
	lookup = lookup.Keeping(stored)
	if err := s.repo.SaveRegistrarLookup(ctx, lookup); err != nil {
		return nil, err
	}
	result.Outcome, result.Lookup = queries.ReferenceRefreshed, lookup
	return result, nil
}

// registrarLookupFailure says why a service failed, in words that are safe
// to store and to show any authenticated caller. The error itself is not
// used: a network error names the resolver it asked and the addresses it
// tried, which describe the worker's network and nobody else's.
func registrarLookupFailure(err error) string {
	var timeout interface{ Timeout() bool }
	switch {
	case err == nil:
		return "the service gave no answer"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return "the service did not answer in time"
	case errors.Is(err, entities.ErrReferenceResponseLarge):
		return "the answer was larger than a lookup reads"
	case errors.Is(err, entities.ErrReferenceMalformed):
		return "the answer was not the record that was asked for"
	default:
		return "the service could not be reached, or answered with an error"
	}
}

// SuggestRegistrar returns what to fill in when a registrar is onboarded,
// from what is stored.
func (s *ReferenceService) SuggestRegistrar(ctx context.Context, gurID int) (*queries.RegistrarSuggestion, error) {
	ref, err := s.LookupRegistrar(ctx, gurID)
	if err != nil {
		return nil, err
	}
	registrar, err := s.repo.GetIANARegistrar(ctx, gurID)
	if err != nil {
		return nil, err
	}
	out := &queries.RegistrarSuggestion{Known: registrar != nil, Suggestion: entities.NewRegistrarOnboardingSuggestion(*ref), Reference: ref}
	if ref.Lookup != nil {
		if at := ref.Lookup.LookedUpAt.Add(entities.RegistrarLookupSpacing); s.now().Before(at) {
			out.LookupAllowedAt = &at
		}
	}
	return out, nil
}

// RequestRegistrarLookup hands the worker a lookup of one registrar. The
// worker decides whether the stored lookup is due; what is refused here is
// only what it would refuse whatever is asked, so that a request that
// cannot do anything starts no workflow.
func (s *ReferenceService) RequestRegistrarLookup(ctx context.Context, gurID int, force bool) (*queries.RegistrarLookupRequest, error) {
	if gurID <= 0 {
		return nil, fmt.Errorf("%w: %d is not an IANA registrar ID", entities.ErrReferenceEntryInvalid, gurID)
	}
	result := &queries.RegistrarLookupRequest{GurID: gurID}
	if s.lookupStarter == nil {
		result.Outcome = queries.ReferenceDisabled
		return result, nil
	}
	registrar, err := s.repo.GetIANARegistrar(ctx, gurID)
	if err != nil {
		return nil, err
	}
	if registrar == nil {
		return nil, fmt.Errorf("%w: %d", entities.ErrReferenceRegistrarUnknown, gurID)
	}
	stored, err := s.repo.GetRegistrarLookup(ctx, gurID)
	if err != nil {
		return nil, err
	}
	if stored != nil {
		if at := stored.LookedUpAt.Add(entities.RegistrarLookupSpacing); s.now().Before(at) {
			result.Outcome, result.DueAt = queries.ReferenceSkipped, &at
			return result, nil
		}
	}
	run, err := s.lookupStarter.StartRegistrarLookup(ctx, gurID, force)
	if err != nil {
		return nil, err
	}
	result.Run, result.Outcome = &run, queries.RegistrarLookupStarted
	if run.Running {
		result.Outcome = queries.RegistrarLookupRunning
	}
	return result, nil
}
