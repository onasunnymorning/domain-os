package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// registryReportDirectoryPage is how many registrars of the directory one
// read carries.
const registryReportDirectoryPage = 1000

// RegistryReportService implements interfaces.RegistryReportService (ADR
// 0029 decisions 4 and 8): it asks the fetcher for a report, read against
// the stored registrar directory, and has the repository store it as a
// version. What becomes of a version is the repository's and the domain's
// to decide; nothing here publishes or supersedes.
type RegistryReportService struct {
	repo      repositories.RegistryReportRepository
	directory repositories.IANARegistrarRepository
	fetcher   interfaces.RegistryReportFetcher
	// delegations says when a TLD was delegated; nil when the service was
	// built without the reference data.
	delegations interfaces.RegistryReportDelegations
	now         func() time.Time
}

var _ interfaces.RegistryReportService = (*RegistryReportService)(nil)

// RegistryReportOption changes how the service is built.
type RegistryReportOption func(*RegistryReportService)

// WithRegistryReportClock replaces the clock (tests).
func WithRegistryReportClock(now func() time.Time) RegistryReportOption {
	return func(s *RegistryReportService) { s.now = now }
}

// WithRegistryReportDelegations gives the service the stored reference
// data, which a backfill from the earliest report reads each TLD's
// delegation date from.
func WithRegistryReportDelegations(delegations interfaces.RegistryReportDelegations) RegistryReportOption {
	return func(s *RegistryReportService) { s.delegations = delegations }
}

// NewRegistryReportService builds the service; fetcher may be nil, in
// which case the source is reported off and nothing is asked for.
func NewRegistryReportService(repo repositories.RegistryReportRepository, directory repositories.IANARegistrarRepository, fetcher interfaces.RegistryReportFetcher, opts ...RegistryReportOption) *RegistryReportService {
	s := &RegistryReportService{repo: repo, directory: directory, fetcher: fetcher, now: func() time.Time { return time.Now().UTC() }}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *RegistryReportService) enabled() bool {
	return s.fetcher != nil && s.fetcher.Enabled()
}

// Plan implements interfaces.RegistryReportService.
func (s *RegistryReportService) Plan(ctx context.Context, selection queries.RegistryReportSelection) (*queries.RegistryReportPlan, error) {
	plan := &queries.RegistryReportPlan{Reports: []entities.RegistryReportRef{}}
	now := s.now()
	if !selection.Scheduled() {
		// A backfill's selection is checked even with the source off, so
		// that what is wrong with it is said either way.
		refs, err := s.selection(ctx, selection, now)
		if err != nil {
			return nil, err
		}
		plan.Reports = refs
	}
	if !s.enabled() {
		plan.Reports = []entities.RegistryReportRef{}
		return plan, nil
	}
	plan.Enabled = true
	if selection.Scheduled() {
		coverage, err := s.repo.Coverage(ctx, nil)
		if err != nil {
			return nil, fmt.Errorf("read the stored registry reports: %w", err)
		}
		plan.Reports = entities.RegistryReportsDue(coverage, now)
		plan.StopAtUnpublished = true
	}
	if len(plan.Reports) == 0 {
		// Nothing to ask for, so nothing to read against the directory:
		// the schedule exists on installations that follow no TLD, and
		// has to end well there whatever their directory holds.
		return plan, nil
	}
	// Only a transactions report is read against the directory; a plan of
	// activity reports alone needs none.
	transactions := false
	for _, ref := range plan.Reports {
		if ref.ReportKind() == entities.RegistryReportKindTransactions {
			transactions = true
			break
		}
	}
	if !transactions {
		return plan, nil
	}
	known, err := s.directory.Count(ctx)
	if err != nil {
		return nil, fmt.Errorf("count the registrar directory: %w", err)
	}
	if known == 0 {
		return nil, entities.ErrRegistryReportDirectoryEmpty
	}
	return plan, nil
}

// selection reads a backfill's selection. One from the earliest report
// reads each TLD's delegation date from the stored reference data; no
// request is made to find a first month.
func (s *RegistryReportService) selection(ctx context.Context, selection queries.RegistryReportSelection, now time.Time) ([]entities.RegistryReportRef, error) {
	if strings.TrimSpace(selection.From) == "" {
		return nil, fmt.Errorf("%w: no first month", entities.ErrRegistryReportSelectionInvalid)
	}
	earliest := entities.IsRegistryReportFromEarliest(selection.From)
	var (
		from entities.ReportMonth
		err  error
	)
	if !earliest {
		if from, err = entities.ParseReportMonth(selection.From); err != nil {
			return nil, err
		}
	}
	to := from
	if earliest {
		to = entities.LastEndedReportMonth(now)
	}
	if strings.TrimSpace(selection.To) != "" {
		if to, err = entities.ParseReportMonth(selection.To); err != nil {
			return nil, err
		}
	}
	if !earliest {
		return entities.NewRegistryReportRefs(selection.TLDs, selection.Kinds, from, to, now)
	}
	delegated := map[string]time.Time{}
	for _, raw := range selection.TLDs {
		name, err := entities.NormalizeReferenceTLDName(raw)
		if err != nil {
			return nil, err
		}
		if s.delegations == nil {
			break
		}
		contract, err := s.delegations.GetGTLDContract(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("read the delegation date of %s: %w", name, err)
		}
		if contract != nil && contract.DelegatedOn != nil {
			delegated[name] = *contract.DelegatedOn
		}
	}
	return entities.NewRegistryReportRefsFromDelegation(selection.TLDs, selection.Kinds, delegated, to, now)
}

// registrars reads the whole stored directory and returns the test a
// report is classified with.
func (s *RegistryReportService) registrars(ctx context.Context) (func(ianaID int) bool, error) {
	var all []*entities.IANARegistrar
	cursor := ""
	for {
		page, err := s.directory.List(ctx, registryReportDirectoryPage, cursor, "", "")
		if err != nil {
			return nil, fmt.Errorf("read the registrar directory: %w", err)
		}
		all = append(all, page...)
		if len(page) < registryReportDirectoryPage {
			break
		}
		cursor = strconv.Itoa(page[len(page)-1].GurID)
	}
	if len(all) == 0 {
		return nil, entities.ErrRegistryReportDirectoryEmpty
	}
	return entities.RegistryReportRegistrars(all), nil
}

// Refresh implements interfaces.RegistryReportService.
func (s *RegistryReportService) Refresh(ctx context.Context, ref entities.RegistryReportRef) (*queries.RegistryReportRefresh, error) {
	tld, err := entities.NormalizeReferenceTLDName(ref.TLD)
	if err != nil {
		return nil, err
	}
	if !ref.Month.Valid() {
		return nil, fmt.Errorf("%w: %s", entities.ErrReportMonthInvalid, ref.Month)
	}
	kind, err := entities.ParseRegistryReportKind(ref.ReportKind())
	if err != nil {
		return nil, err
	}
	ref = entities.RegistryReportRef{TLD: tld, Month: ref.Month, Kind: kind}
	result := &queries.RegistryReportRefresh{TLD: tld, Month: ref.Month, Kind: kind}
	if !s.enabled() {
		return nil, fmt.Errorf("%w: registry reports", entities.ErrReferenceSourceDisabled)
	}
	// Only a transactions report is read against the registrar directory:
	// an activity report names no registrar.
	var registrar func(ianaID int) bool
	if kind == entities.RegistryReportKindTransactions {
		if registrar, err = s.registrars(ctx); err != nil {
			return nil, err
		}
	}

	received, err := s.fetcher.Fetch(ctx, ref, registrar)
	switch {
	case err == nil:
	case errors.Is(err, entities.ErrRegistryReportNotPublished):
		result.Outcome = queries.RegistryReportNotPublished
		return result, nil
	case ctx.Err() != nil:
		// The caller gave up: not an outcome of the publisher's.
		return nil, fmt.Errorf("fetch registry report %s: %w", ref, err)
	case errors.Is(err, entities.ErrReferenceFetch), errors.Is(err, entities.ErrReferenceSourceDisabled):
		result.Outcome, result.Error = queries.RegistryReportFailed, err.Error()
		return result, nil
	default:
		// What came back is not a report: too large, or refused by the
		// parser. It gets no version.
		result.Outcome, result.Error = queries.RegistryReportRefused, err.Error()
		return result, nil
	}

	stored, err := s.repo.Store(ctx, received, s.now())
	if err != nil {
		if errors.Is(err, entities.ErrRegistryReportFileInvalid) {
			result.Outcome, result.Error = queries.RegistryReportRefused, err.Error()
			return result, nil
		}
		return nil, fmt.Errorf("store registry report %s: %w", ref, err)
	}
	file := stored.File
	result.FileID, result.Version, result.State, result.ReportedTotal = file.ID, file.Version, file.State, file.ReportedTotal
	switch {
	case !stored.Created:
		result.Outcome = queries.RegistryReportUnchanged
	case file.State == entities.RegistryReportFileQuarantined:
		result.Outcome, result.Problems = queries.RegistryReportQuarantined, file.Problems
	default:
		result.Outcome = queries.RegistryReportPublished
		if stored.Superseded != nil {
			result.SupersededVersion = stored.Superseded.Version
		}
	}
	return result, nil
}
