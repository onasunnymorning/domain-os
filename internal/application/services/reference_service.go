package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// ReferenceService implements interfaces.ReferenceService (ADR 0027). A
// refresh fetches each enabled source and has the repository store it when
// it supersedes the stored one, deciding under the source's lock, so what a
// lookup reads is always a complete set and never an older one.
type ReferenceService struct {
	repo    repositories.ReferenceRepository
	fetcher interfaces.ReferenceFetcher
	now     func() time.Time
}

var _ interfaces.ReferenceService = (*ReferenceService)(nil)

// NewReferenceService builds the service; fetcher may be nil for a process
// that only reads, in which case every source is reported disabled and a
// refresh does nothing.
func NewReferenceService(repo repositories.ReferenceRepository, fetcher interfaces.ReferenceFetcher) *ReferenceService {
	return &ReferenceService{repo: repo, fetcher: fetcher, now: func() time.Time { return time.Now().UTC() }}
}

func (s *ReferenceService) enabled(source string) bool {
	return s.fetcher != nil && s.fetcher.Enabled(source)
}

// Status reports every known source, fetched or not.
func (s *ReferenceService) Status(ctx context.Context) ([]entities.ReferenceSourceStatus, error) {
	stored, err := s.repo.Status(ctx)
	if err != nil {
		return nil, err
	}
	bySource := make(map[string]*entities.ReferenceSetStatus, len(stored))
	for i := range stored {
		bySource[stored[i].Source] = &stored[i]
	}
	sources := entities.ReferenceSources()
	out := make([]entities.ReferenceSourceStatus, 0, len(sources))
	for _, source := range sources {
		out = append(out, entities.ReferenceSourceStatus{Source: source, Enabled: s.enabled(source), Stored: bySource[source]})
	}
	return out, nil
}

// Refresh fetches every enabled source. The decision to store is the
// repository's, under the source's lock (entities.ErrReferenceStale means
// "nothing newer": the fetch is recorded and the source reported
// unchanged); the stored status read here only lets the publisher answer
// "not modified", never decides.
func (s *ReferenceService) Refresh(ctx context.Context) (*queries.ReferenceRefreshResult, error) {
	result := &queries.ReferenceRefreshResult{StartedAt: s.now(), Sources: []queries.ReferenceSourceRefresh{}}
	var failures []error
	for _, source := range entities.ReferenceSources() {
		r, err := s.refreshSource(ctx, source)
		if err != nil {
			r.Outcome, r.Error = queries.ReferenceFailed, err.Error()
			failures = append(failures, fmt.Errorf("%s: %w", source, err))
		}
		result.Sources = append(result.Sources, r)
	}
	result.CompletedAt = s.now()
	return result, errors.Join(failures...)
}

// refreshSource refreshes one source and reports what it did, with the
// status stored afterwards. An error means the source failed; the caller
// records it on the outcome.
func (s *ReferenceService) refreshSource(ctx context.Context, source string) (queries.ReferenceSourceRefresh, error) {
	r := queries.ReferenceSourceRefresh{Source: source}
	stored, err := s.repo.SourceStatus(ctx, source)
	if err != nil {
		return r, fmt.Errorf("read the stored status: %w", err)
	}
	r.Status = stored
	if !s.enabled(source) {
		r.Outcome = queries.ReferenceDisabled
		return r, nil
	}

	var fetched entities.ReferenceSetStatus
	switch source {
	case entities.ReferenceSourceICANNGTLDs:
		set, ferr := s.fetcher.FetchGTLDContracts(ctx, stored)
		if ferr == nil {
			fetched = set.Status()
			ferr = s.repo.ReplaceGTLDContracts(ctx, set)
		}
		err = ferr
	default:
		err = fmt.Errorf("%w: %s", entities.ErrReferenceSourceUnknown, source)
	}

	switch {
	case err == nil:
		r.Outcome, r.Status = queries.ReferenceRefreshed, &fetched
	case errors.Is(err, entities.ErrReferenceNotModified):
		// The publisher sent nothing, so the repository saw no fetch to
		// record.
		r.Outcome = queries.ReferenceUnchanged
		if merr := s.repo.MarkFetched(ctx, source, s.now()); merr != nil {
			return r, merr
		}
		r.Status = s.stored(ctx, source, stored)
	case errors.Is(err, entities.ErrReferenceStale):
		r.Outcome, r.Status = queries.ReferenceUnchanged, s.stored(ctx, source, stored)
	default:
		return r, err
	}
	return r, nil
}

// stored is a source's status as stored now, or fallback when it cannot be
// read.
func (s *ReferenceService) stored(ctx context.Context, source string, fallback *entities.ReferenceSetStatus) *entities.ReferenceSetStatus {
	status, err := s.repo.SourceStatus(ctx, source)
	if err != nil || status == nil {
		return fallback
	}
	return status
}

// LookupTLD returns what the sources say about a TLD.
func (s *ReferenceService) LookupTLD(ctx context.Context, name string) (*entities.TLDReference, error) {
	label, err := entities.NormalizeReferenceTLDName(name)
	if err != nil {
		return nil, err
	}
	ref := &entities.TLDReference{Name: label}
	if ref.ICANNGTLDs, err = s.repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDs); err != nil {
		return nil, err
	}
	if ref.ICANNGTLDs == nil {
		return ref, nil
	}
	if ref.GTLDContract, err = s.repo.GetGTLDContract(ctx, label); err != nil {
		return nil, err
	}
	return ref, nil
}

// SearchOperators returns one page of the operators the sources know.
func (s *ReferenceService) SearchOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error) {
	return s.repo.ListGTLDOperators(ctx, query)
}
