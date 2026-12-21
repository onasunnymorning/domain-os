package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// RegistrarReconcileService is the daily reconcile of ADR 0028 (decision
// 7): it refreshes the directory of IANA registrars and compares each
// registrar that has an IANA ID with its entry. It records what the
// directory says (IANAStatus), reports a changed name as a proposal and
// opens a termination case for a new termination. It never creates a
// registrar and never changes a registrar's Status, so a wrong or
// truncated file cannot change what a registrar may do.
type RegistrarReconcileService struct {
	source    repositories.IANARepository
	directory repositories.IANARegistrarRepository
	repo      repositories.RegistrarReconcileRepository
	tx        repositories.Transactor
	events    repositories.EventPublisher
	// eventSource names the process in the events it raises.
	eventSource string
	now         func() time.Time
	// pollQueues is optional (SetPollQueueWarner): the daily check of the
	// poll queues of registrars that are not connected.
	pollQueues PollQueueWarner
}

// PollQueueWarner reports the registrars that are not connected and whose
// poll queue has reached the warning threshold, raising an event for each.
type PollQueueWarner interface {
	WarnPollQueues(ctx context.Context) ([]queries.RegistrarPollQueueDepth, error)
}

// SetPollQueueWarner makes the job check those poll queues on every run.
func (s *RegistrarReconcileService) SetPollQueueWarner(w PollQueueWarner) {
	s.pollQueues = w
}

// NewRegistrarReconcileService wires the service. source fetches IANA's
// list, directory stores it, repo reads and writes the registrars' side.
func NewRegistrarReconcileService(
	source repositories.IANARepository,
	directory repositories.IANARegistrarRepository,
	repo repositories.RegistrarReconcileRepository,
	tx repositories.Transactor,
	events repositories.EventPublisher,
	eventSource string,
) *RegistrarReconcileService {
	return &RegistrarReconcileService{
		source: source, directory: directory, repo: repo, tx: tx, events: events,
		eventSource: eventSource, now: time.Now,
	}
}

// Reconcile runs the job once. The result is always returned. The error is
// not nil when the directory could not be refreshed for a reason worth
// retrying, or when a registrar could not be reconciled; the comparison
// has run against the stored directory all the same, and a second run
// repeats nothing: a status already recorded is not a change and a
// registrar has one open case.
func (s *RegistrarReconcileService) Reconcile(ctx context.Context) (*queries.RegistrarReconcileResult, error) {
	result := &queries.RegistrarReconcileResult{
		StartedAt:     s.now().UTC(),
		StatusChanges: []queries.RegistrarIANAStatusChange{}, NameProposals: []queries.RegistrarNameProposal{},
		Terminations: []queries.RegistrarTermination{}, NotInDirectory: []string{}, Failures: []queries.RegistrarReconcileFailure{},
		PollQueueWarnings: []queries.RegistrarPollQueueDepth{},
	}
	refreshErr := s.refreshDirectory(ctx, result)

	entries, err := s.directory.Count(ctx)
	if err != nil {
		return result, fmt.Errorf("count directory entries: %w", err)
	}
	result.DirectoryEntries = entries
	registrars, err := s.repo.ListDirectoryLinked(ctx)
	if err != nil {
		return result, fmt.Errorf("list registrars with an IANA ID: %w", err)
	}
	result.Registrars = len(registrars)
	for _, rar := range registrars {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := s.reconcileOne(ctx, rar, result); err != nil {
			result.Failures = append(result.Failures, queries.RegistrarReconcileFailure{ClID: rar.ClID.String(), Error: err.Error()})
		}
	}
	// The poll queues of registrars that are not connected are checked on
	// the same daily run (ADR 0028, decision 5). A failure here fails the
	// run after everything else has been reported.
	var pollErr error
	if s.pollQueues != nil {
		var deep []queries.RegistrarPollQueueDepth
		deep, pollErr = s.pollQueues.WarnPollQueues(ctx)
		if deep != nil {
			result.PollQueueWarnings = deep
		}
	}
	result.CompletedAt = s.now().UTC()

	if refreshErr != nil {
		return result, refreshErr
	}
	if pollErr != nil {
		return result, fmt.Errorf("check the poll queues of registrars that are not connected: %w", pollErr)
	}
	if n := len(result.Failures); n > 0 {
		return result, fmt.Errorf("%d of %d registrars could not be reconciled, the first: %s: %s",
			n, result.Registrars, result.Failures[0].ClID, result.Failures[0].Error)
	}
	return result, nil
}

// refreshDirectory replaces the stored directory with IANA's list. A source
// the installation turned off is noted and is no failure. Anything else,
// a list the guard refuses included, is returned for the caller to report
// once the comparison has run, so the run fails where an operator sees it.
func (s *RegistrarReconcileService) refreshDirectory(ctx context.Context, result *queries.RegistrarReconcileResult) error {
	listed, err := s.source.ListRegistrars(ctx)
	if err == nil {
		err = s.directory.UpdateAll(ctx, listed, false)
	}
	switch {
	case err == nil:
		result.DirectoryRefreshed = true
		return nil
	case errors.Is(err, entities.ErrReferenceSourceDisabled):
		result.DirectoryNote = "the IANA registrar source is turned off; compared against the stored directory"
		return nil
	default:
		result.DirectoryNote = "the directory was not refreshed: " + err.Error()
		return fmt.Errorf("refresh the directory of IANA registrars: %w", err)
	}
}

// reconcileOne compares one registrar with its entry and records what
// changed. The status, the case and their events are written in one
// transaction (INV-01).
func (s *RegistrarReconcileService) reconcileOne(ctx context.Context, rar *entities.RegistrarListItem, result *queries.RegistrarReconcileResult) error {
	entry, err := s.directory.GetByGurID(ctx, rar.GurID)
	if errors.Is(err, entities.ErrDirectoryRegistrarNotFound) {
		result.NotInDirectory = append(result.NotInDirectory, rar.ClID.String())
		return nil
	}
	if err != nil {
		return fmt.Errorf("read directory entry %d: %w", rar.GurID, err)
	}
	diff := entities.ReconcileRegistrar(rar.Name, rar.IANAStatus, *entry)
	if !diff.Changed() {
		result.Unchanged++
		return nil
	}
	if diff.ProposedName != "" {
		result.NameProposals = append(result.NameProposals, queries.RegistrarNameProposal{
			ClID: rar.ClID.String(), GurID: rar.GurID, Current: rar.Name, Proposed: diff.ProposedName,
		})
	}
	if diff.IANAStatus == "" {
		return nil
	}

	var termination *queries.RegistrarTermination
	txCtx, finish := s.tx.Begin(ctx)
	err = finish(func() error {
		if err := s.repo.SetIANAStatus(txCtx, rar.ClID.String(), diff.IANAStatus); err != nil {
			return fmt.Errorf("record IANA status: %w", err)
		}
		change := queries.RegistrarIANAStatusChange{ClID: rar.ClID.String(), From: rar.IANAStatus, To: diff.IANAStatus}
		if err := s.publish(txCtx, entities.RegistrarEventIANAStatusUpdated, rar.ClID.String(),
			fmt.Sprintf("IANA lists registrar %s (IANA ID %d) as %s; it was %s", rar.ClID, rar.GurID, diff.IANAStatus, rar.IANAStatus), change); err != nil {
			return err
		}
		if !diff.Terminated {
			return nil
		}
		var err error
		termination, err = s.openTerminationCase(txCtx, rar)
		return err
	}())
	if err != nil {
		return err
	}
	result.StatusChanges = append(result.StatusChanges, queries.RegistrarIANAStatusChange{ClID: rar.ClID.String(), From: rar.IANAStatus, To: diff.IANAStatus})
	if termination != nil {
		result.Terminations = append(result.Terminations, *termination)
	}
	return nil
}

// openTerminationCase opens the registrar's termination case with the gTLD
// domains it sponsors now, and raises the event once: a registrar that
// already has an open case gets neither a second case nor a second event.
func (s *RegistrarReconcileService) openTerminationCase(ctx context.Context, rar *entities.RegistrarListItem) (*queries.RegistrarTermination, error) {
	domains, err := s.repo.SponsoredGTLDDomains(ctx, rar.ClID.String())
	if err != nil {
		return nil, fmt.Errorf("count sponsored gTLD domains: %w", err)
	}
	c, err := entities.NewRegistrarTerminationCase(rar.ClID, rar.GurID, rar.Name, domains, s.now())
	if err != nil {
		return nil, err
	}
	stored, opened, err := s.repo.OpenTerminationCase(ctx, c)
	if err != nil {
		return nil, fmt.Errorf("open termination case: %w", err)
	}
	if opened {
		msg := fmt.Sprintf("IANA lists the accreditation of registrar %s (IANA ID %d) as terminated; termination case %d opened for %d gTLD domains",
			rar.ClID, rar.GurID, stored.ID, stored.TotalDomains())
		if err := s.publish(ctx, entities.RegistrarEventAccreditationTerminated, rar.ClID.String(), msg, stored); err != nil {
			return nil, err
		}
	}
	return &queries.RegistrarTermination{
		ClID: rar.ClID.String(), GurID: rar.GurID, CaseID: stored.ID, Domains: stored.TotalDomains(), Opened: opened,
	}, nil
}

// publish raises one event through the outbox, in the transaction ctx
// carries. A failure fails the change it records.
func (s *RegistrarReconcileService) publish(ctx context.Context, eventType, clid, msg string, data any) error {
	event := entities.NewDomainEvent(s.eventSource, eventType, clid, msg, data)
	event.AfterState = data
	if traceID, ok := appcontext.TraceID(ctx); ok {
		event.TraceID = traceID
	}
	if correlationID, ok := appcontext.CorrelationID(ctx); ok {
		event.CorrelationID = correlationID
	}
	if err := s.events.Publish(ctx, event); err != nil {
		return fmt.Errorf("publish %s: %w", eventType, err)
	}
	return nil
}

// ListTerminationCases returns the termination cases, newest first;
// openOnly leaves out the closed ones.
func (s *RegistrarReconcileService) ListTerminationCases(ctx context.Context, openOnly bool) ([]*entities.RegistrarTerminationCase, error) {
	return s.repo.ListTerminationCases(ctx, openOnly)
}
