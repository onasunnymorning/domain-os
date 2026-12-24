package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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
	// rdapInterval is how old a TLD's RDAP record may get before the walk
	// fetches it again; rdapPace is the least time between two requests.
	rdapInterval time.Duration
	rdapPace     time.Duration
	// wait pauses the walk between two requests; it returns early, with the
	// context's error, when the context ends.
	wait func(ctx context.Context, d time.Duration) error
	// parseApplications reads an uploaded export of the 2026 round
	// applications; nil in a process that takes no uploads (the worker).
	parseApplications interfaces.GTLDApplicationsParser
	// failedToday remembers, for a source asked no more than once a day,
	// the request this process made that failed: the stored fetch time only
	// knows the requests that were answered.
	mu          sync.Mutex
	failedToday map[string]referenceFailure
	// daily is held from the check that a once-a-day source was not asked
	// today to the record of the request made, so that two refreshes in
	// this process cannot both ask.
	daily sync.Mutex
	// lookups asks the public services about one registrar; nil in a
	// process that only reads, where RefreshRegistrarLookup does nothing.
	lookups        interfaces.RegistrarLookupFetcher
	lookupInterval time.Duration
	// lookupStarter hands a lookup to the worker; nil in a process that
	// starts none (the worker itself).
	lookupStarter interfaces.RegistrarLookupStarter
}

// referenceFailure is a request to a once-a-day source that failed.
type referenceFailure struct {
	at  time.Time
	err error
}

const (
	// DefaultRootRDAPInterval is the walk interval of a service not given
	// one: a week.
	DefaultRootRDAPInterval = 7 * 24 * time.Hour
	// RootRDAPPace is the least time between two requests to IANA's RDAP
	// service (ADR 0027 decision 7): one request a second at most.
	RootRDAPPace = time.Second
	// rootRDAPGiveUpAfter is how many requests in a row may go unanswered
	// before the walk stops: by then the service is not answering, and
	// asking for the other 1,400 would only add to whatever is wrong with
	// it. An answer about one TLD (it has no record, or its record is not
	// valid) is not counted: the service is answering.
	rootRDAPGiveUpAfter = 5
	// rootRDAPPage is how many names the walk reads at a time.
	rootRDAPPage = 200
)

// ReferenceOption adjusts a ReferenceService.
type ReferenceOption func(*ReferenceService)

// WithRootRDAPInterval sets how old a TLD's RDAP record may get before the
// walk fetches it again; a duration that is not positive is ignored.
func WithRootRDAPInterval(d time.Duration) ReferenceOption {
	return func(s *ReferenceService) {
		if d > 0 {
			s.rdapInterval = d
		}
	}
}

// WithRegistrarLookupStarter lets the service hand a registrar lookup to the
// worker (RequestRegistrarLookup).
func WithRegistrarLookupStarter(starter interfaces.RegistrarLookupStarter) ReferenceOption {
	return func(s *ReferenceService) { s.lookupStarter = starter }
}

// WithRegistrarLookups lets the service look a registrar up at the public
// services fetcher asks, and sets how old a stored lookup may get before it
// is asked for again; an interval under entities.MinRegistrarLookupInterval
// is the default.
func WithRegistrarLookups(fetcher interfaces.RegistrarLookupFetcher, interval time.Duration) ReferenceOption {
	return func(s *ReferenceService) {
		s.lookups = fetcher
		if interval >= entities.MinRegistrarLookupInterval {
			s.lookupInterval = interval
		}
	}
}

// WithGTLDApplicationsParser lets the service take uploads of the 2026 round
// applications, read by parse.
func WithGTLDApplicationsParser(parse interfaces.GTLDApplicationsParser) ReferenceOption {
	return func(s *ReferenceService) { s.parseApplications = parse }
}

func waitFor(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

var _ interfaces.ReferenceService = (*ReferenceService)(nil)

// NewReferenceService builds the service; fetcher may be nil for a process
// that only reads, in which case every source is reported disabled and a
// refresh does nothing.
func NewReferenceService(repo repositories.ReferenceRepository, fetcher interfaces.ReferenceFetcher, opts ...ReferenceOption) *ReferenceService {
	s := &ReferenceService{
		repo: repo, fetcher: fetcher, now: func() time.Time { return time.Now().UTC() },
		rdapInterval: DefaultRootRDAPInterval, rdapPace: RootRDAPPace, wait: waitFor,
		failedToday:    map[string]referenceFailure{},
		lookupInterval: entities.DefaultRegistrarLookupInterval,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// enabled reports whether a source is in use. An uploaded source is always:
// it makes no outbound request, so there is nothing to turn off.
func (s *ReferenceService) enabled(source string) bool {
	if entities.ReferenceSourceUploaded(source) {
		return true
	}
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
		out = append(out, entities.ReferenceSourceStatus{Source: source, Enabled: s.enabled(source), Uploaded: entities.ReferenceSourceUploaded(source), Stored: bySource[source]})
	}
	return out, nil
}

// Refresh fetches every enabled source that is published as a file; a
// source that is walked (entities.ReferenceSourceWalked) is reported as
// deferred, with what is stored of it, and left to RefreshRootRDAP; a
// source that is uploaded (entities.ReferenceSourceUploaded) is reported as
// uploaded and never fetched; a source asked no more than once a day
// (entities.ReferenceSourceDaily) that was already asked today is reported
// as skipped, and no request is made (when today's request failed, the
// source's error says so and the run does not fail for it). The decision to
// store is the
// repository's, under the source's lock (entities.ErrReferenceStale means
// "nothing newer": the fetch is recorded and the source reported
// unchanged); the stored status read here only lets the publisher answer
// "not modified", never decides.
func (s *ReferenceService) Refresh(ctx context.Context) (*queries.ReferenceRefreshResult, error) {
	result := &queries.ReferenceRefreshResult{StartedAt: s.now(), Sources: []queries.ReferenceSourceRefresh{}}
	var failures []error
	for _, source := range entities.ReferenceSources() {
		r, err := s.refreshSource(ctx, source, false)
		if err != nil {
			r.Outcome, r.Error = queries.ReferenceFailed, err.Error()
			failures = append(failures, fmt.Errorf("%s: %w", source, err))
		}
		result.Sources = append(result.Sources, r)
	}
	result.CompletedAt = s.now()
	return result, errors.Join(failures...)
}

// RefreshSource refreshes one source now; see interfaces.ReferenceService.
func (s *ReferenceService) RefreshSource(ctx context.Context, source string, force bool) (*queries.ReferenceSourceRefresh, error) {
	known := false
	for _, k := range entities.ReferenceSources() {
		known = known || k == source
	}
	if !known {
		return nil, fmt.Errorf("%w: %s", entities.ErrReferenceSourceUnknown, source)
	}
	r, err := s.refreshSource(ctx, source, force && entities.ReferenceSourceGuarded(source))
	if err != nil {
		r.Outcome, r.Error = queries.ReferenceFailed, err.Error()
	}
	return &r, err
}

// refreshSource refreshes one source and reports what it did, with the
// status stored afterwards. An error means the source failed; the caller
// records it on the outcome. force is read for a guarded list only.
func (s *ReferenceService) refreshSource(ctx context.Context, source string, force bool) (queries.ReferenceSourceRefresh, error) {
	r := queries.ReferenceSourceRefresh{Source: source}
	stored, err := s.repo.SourceStatus(ctx, source)
	if err != nil {
		return r, fmt.Errorf("read the stored status: %w", err)
	}
	r.Status = stored
	if entities.ReferenceSourceUploaded(source) {
		// Nothing fetches it: an administrator uploads it.
		r.Outcome = queries.ReferenceUploaded
		return r, nil
	}
	if !s.enabled(source) {
		r.Outcome = queries.ReferenceDisabled
		return r, nil
	}
	if entities.ReferenceSourceWalked(source) {
		r.Outcome = queries.ReferenceDeferred
		return r, nil
	}
	if entities.ReferenceSourceDaily(source) {
		// One refresh at a time from here to the record of its request: a
		// second one waits, reads what the first stored and is skipped.
		s.daily.Lock()
		defer s.daily.Unlock()
		if stored, err = s.repo.SourceStatus(ctx, source); err != nil {
			return r, fmt.Errorf("read the stored status: %w", err)
		}
		r.Status = stored
		if done, failed := s.askedToday(source, stored); done {
			// Skipped either way. A request that failed today is said on
			// the source and does not fail the run: failing it would fail
			// every refresh until tomorrow, and every retry of the schedule.
			r.Outcome = queries.ReferenceSkipped
			if failed != nil {
				r.Error = failed.Error()
			}
			return r, nil
		}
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
	case entities.ReferenceSourceIANATLDs:
		list, ferr := s.fetcher.FetchRootTLDList(ctx, stored)
		if ferr == nil {
			fetched = list.Status()
			ferr = s.repo.ReplaceRootTLDList(ctx, list)
		}
		err = ferr
	case entities.ReferenceSourceIANARDAPBootstrap:
		bootstrap, ferr := s.fetcher.FetchRDAPBootstrap(ctx, stored)
		if ferr == nil {
			fetched = bootstrap.Status()
			ferr = s.repo.ReplaceRDAPBootstrap(ctx, bootstrap)
		}
		err = ferr
	case entities.ReferenceSourcePublicSuffixList:
		set, ferr := s.fetcher.FetchPublicSuffixList(ctx, stored)
		if ferr == nil {
			fetched = set.Status()
			ferr = s.repo.ReplacePublicSuffixes(ctx, set)
		}
		err = ferr
	case entities.ReferenceSourceIANARegistrars:
		set, ferr := s.fetcher.FetchIANARegistrars(ctx, unlessForced(stored, force))
		if ferr == nil {
			fetched = set.Status()
			ferr = s.repo.ReplaceIANARegistrars(ctx, set, force)
		}
		err = ferr
	case entities.ReferenceSourceICANNRegistrars:
		set, ferr := s.fetcher.FetchAccreditedRegistrars(ctx)
		if ferr == nil {
			fetched = set.Status()
			ferr = s.repo.ReplaceAccreditedRegistrars(ctx, set)
		}
		err = ferr
	case entities.ReferenceSourceICANNSpec5:
		// Never conditional: part of this list is compiled in, and a
		// release that changes it has to be stored whether or not ICANN
		// changed its file.
		set, ferr := s.fetcher.FetchSpec5Labels(ctx, nil)
		if ferr == nil {
			fetched = set.Status()
			ferr = s.repo.ReplaceSpec5Labels(ctx, set, force)
		}
		err = ferr
	default:
		err = fmt.Errorf("%w: %s", entities.ErrReferenceSourceUnknown, source)
	}
	if entities.ReferenceSourceFailureUsesDay(source) {
		s.noteAsked(ctx, source, err)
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

// unlessForced is the stored status a fetch is made conditional on, or nil
// when the refresh is forced: the publisher is then asked for the file
// whatever it thinks this installation has.
func unlessForced(stored *entities.ReferenceSetStatus, force bool) *entities.ReferenceSetStatus {
	if force {
		return nil
	}
	return stored
}

// askedToday reports whether a once-a-day source was already asked today,
// by anyone: the stored fetch time says so for a request that was answered
// (by this process, the worker's or another node's), and this process
// remembers its own request that failed. done is true when no request may be
// made; err is then that failure (entities.ErrReferenceAskedToday), or nil
// when today's request was answered.
func (s *ReferenceService) askedToday(source string, stored *entities.ReferenceSetStatus) (done bool, err error) {
	now := s.now()
	if stored != nil && entities.ReferenceAskedOnDay(stored.FetchedAt, now) {
		return true, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.failedToday[source]; ok && entities.ReferenceAskedOnDay(f.at, now) {
		return true, fmt.Errorf("%w, and that request failed: %w", entities.ErrReferenceAskedToday, f.err)
	}
	return false, nil
}

// noteAsked records how today's request to a once-a-day source ended. An
// answer (a new list, the same list, or "not modified") is in the stored
// fetch time; a failure is kept here so a retry does not ask again today.
// A refresh its caller gave up on (ctx cancelled or out of time) is not
// kept: it says nothing about the publisher, and keeping it would shut the
// source for the day because somebody closed a browser tab.
func (s *ReferenceService) noteAsked(ctx context.Context, source string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil || errors.Is(err, entities.ErrReferenceNotModified) || errors.Is(err, entities.ErrReferenceStale) {
		delete(s.failedToday, source)
		return
	}
	if ctx.Err() != nil {
		return
	}
	s.failedToday[source] = referenceFailure{at: s.now(), err: err}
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

// RefreshRootRDAP walks IANA's RDAP service for the TLDs whose record is
// due. Which TLDs are due is read from the table, so a walk that was cut
// short is picked up by the next one whether or not it is given a cursor.
func (s *ReferenceService) RefreshRootRDAP(ctx context.Context, after string, progress func(name string)) (*queries.ReferenceSourceRefresh, error) {
	const source = entities.ReferenceSourceIANARDAP
	r := &queries.ReferenceSourceRefresh{Source: source}
	fail := func(err error) (*queries.ReferenceSourceRefresh, error) {
		r.Outcome, r.Error = queries.ReferenceFailed, err.Error()
		return r, err
	}
	stored, err := s.repo.SourceStatus(ctx, source)
	if err != nil {
		return fail(fmt.Errorf("read the stored status: %w", err))
	}
	r.Status = stored
	if !s.enabled(source) {
		r.Outcome = queries.ReferenceDisabled
		return r, nil
	}

	// A walk that stored anything is recorded, however it ends: the
	// records are in the table, and the status has to say so. A walk that
	// resumes (after is set) is the end of one that did store something.
	record := func() error {
		status, err := s.repo.RecordRootRDAPWalk(ctx, s.fetcher.RootRDAPSource(), s.now(), r.Missed)
		if err == nil {
			r.Status = status
		}
		return err
	}
	stop := fail
	fail = func(err error) (*queries.ReferenceSourceRefresh, error) {
		if r.Fetched > 0 || after != "" {
			// Best effort: the walk has already failed for another reason.
			_ = record()
		}
		return stop(err)
	}

	due := s.now().Add(-s.rdapInterval)
	cursor, inARow, asked := after, 0, false
	for {
		names, err := s.repo.ListRootTLDsWithoutRecordSince(ctx, due, cursor, rootRDAPPage)
		if err != nil {
			return fail(err)
		}
		for _, name := range names {
			if asked {
				if err := s.wait(ctx, s.rdapPace); err != nil {
					return fail(err)
				}
			}
			asked = true
			record, err := s.fetcher.FetchRootTLDRecord(ctx, name)
			if err == nil {
				err = s.repo.SaveRootTLDRecord(ctx, record)
			}
			switch {
			case err == nil:
				r.Fetched++
				inARow = 0
			case ctx.Err() != nil:
				return fail(ctx.Err())
			case errors.Is(err, entities.ErrReferenceNotFound), errors.Is(err, entities.ErrReferenceEntryInvalid), errors.Is(err, entities.ErrReferenceMalformed):
				// The service answered, and the answer is no record for this
				// TLD. It keeps the one it had, and the walk goes on.
				r.Missed++
				inARow = 0
			default:
				// The TLD keeps the record it had and is asked for again by
				// the next walk.
				r.Missed++
				if inARow++; inARow >= rootRDAPGiveUpAfter {
					return fail(fmt.Errorf("%w: %d TLDs in a row got no record, the last one %s: %w", entities.ErrReferenceFetch, inARow, name, err))
				}
			}
			cursor = name
			if progress != nil {
				progress(name)
			}
		}
		if len(names) < rootRDAPPage {
			break
		}
	}
	if !asked && after == "" {
		// Every record is fresh enough.
		r.Outcome = queries.ReferenceUnchanged
		return r, nil
	}
	if err := record(); err != nil {
		return stop(err)
	}
	r.Outcome = queries.ReferenceRefreshed
	return r, nil
}

// LookupTLD returns what the sources say about a TLD, from what is stored:
// it never asks a publisher.
func (s *ReferenceService) LookupTLD(ctx context.Context, name string) (*entities.TLDReference, error) {
	label, err := entities.NormalizeReferenceDomainName(name)
	if err != nil {
		return nil, err
	}
	// A name below a TLD (co.uk) is no TLD: ICANN and IANA say nothing about
	// it, and only the Public Suffix List is asked.
	topLevel := !strings.Contains(label, ".")
	stored, err := s.repo.Status(ctx)
	if err != nil {
		return nil, err
	}
	ref := &entities.TLDReference{Name: label}
	for i := range stored {
		switch stored[i].Source {
		case entities.ReferenceSourceICANNGTLDs:
			ref.ICANNGTLDs = &stored[i]
		case entities.ReferenceSourceIANATLDs:
			ref.IANATLDs = &stored[i]
		case entities.ReferenceSourceIANARDAPBootstrap:
			ref.IANARDAPBootstrap = &stored[i]
		case entities.ReferenceSourceIANARDAP:
			ref.IANARDAP = &stored[i]
		case entities.ReferenceSourceICANNGTLDApplications:
			ref.ICANNGTLDApplications = &stored[i]
		case entities.ReferenceSourcePublicSuffixList:
			ref.PublicSuffixList = &stored[i]
		}
	}
	if ref.PublicSuffixList != nil {
		if ref.PublicSuffix, err = s.publicSuffixFacts(ctx, label, topLevel); err != nil {
			return nil, err
		}
	}
	if !topLevel {
		if ref.ICANNGTLDApplications != nil {
			// Nobody applies for a name with a dot in it.
			ref.GTLDApplications = []entities.GTLDApplication{}
		}
		return ref, nil
	}
	if ref.ICANNGTLDs != nil {
		if ref.GTLDContract, err = s.repo.GetGTLDContract(ctx, label); err != nil {
			return nil, err
		}
	}
	if ref.IANATLDs != nil {
		if ref.RootTLD, err = s.repo.GetRootTLD(ctx, label); err != nil {
			return nil, err
		}
	}
	if ref.ICANNGTLDApplications != nil {
		if ref.GTLDApplications, err = s.repo.ListGTLDApplications(ctx, label); err != nil {
			return nil, err
		}
	}
	ref.SuggestedType = ref.SuggestTLDType()
	return ref, nil
}

// publicSuffixFacts reads what the Public Suffix List says about a name: its
// own rules, the wildcard of the name above it, and for a top-level domain
// the second-level zones listed under it.
func (s *ReferenceService) publicSuffixFacts(ctx context.Context, name string, topLevel bool) (*entities.PublicSuffixFacts, error) {
	names := []string{name}
	if dot := strings.Index(name, "."); dot >= 0 {
		names = append(names, name[dot+1:])
	}
	rules, err := s.repo.ListPublicSuffixRules(ctx, names)
	if err != nil {
		return nil, err
	}
	var zones []entities.PublicSuffix
	if topLevel {
		if zones, err = s.repo.ListPublicSuffixZones(ctx, name); err != nil {
			return nil, err
		}
	}
	return entities.NewPublicSuffixFacts(name, rules, zones), nil
}

// LookupRegistrar returns what the sources say about a registrar, from what
// is stored: it never asks a publisher.
func (s *ReferenceService) LookupRegistrar(ctx context.Context, gurID int) (*entities.RegistrarReference, error) {
	if gurID <= 0 {
		return nil, fmt.Errorf("%w: %d is not an IANA registrar ID", entities.ErrReferenceEntryInvalid, gurID)
	}
	ref := &entities.RegistrarReference{GurID: gurID}
	var err error
	if ref.ICANNRegistrars, err = s.repo.SourceStatus(ctx, entities.ReferenceSourceICANNRegistrars); err != nil {
		return nil, err
	}
	if ref.ICANNRegistrars != nil {
		if ref.AccreditedRegistrar, err = s.repo.GetAccreditedRegistrar(ctx, gurID); err != nil {
			return nil, err
		}
	}
	if ref.Lookup, err = s.repo.GetRegistrarLookup(ctx, gurID); err != nil {
		return nil, err
	}
	return ref, nil
}

// SearchOperators returns one page of the organisations the sources know:
// contracted operators, and applicants of the 2026 round marked as not
// contracted.
func (s *ReferenceService) SearchOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error) {
	return s.repo.ListGTLDOperators(ctx, query)
}

// UploadGTLDApplications reads an uploaded export of the 2026 round
// applications and stores it in place of the set stored. Everything that
// can refuse the file does so before anything is written, so a file that is
// too large, malformed or empty leaves what is stored as it was.
func (s *ReferenceService) UploadGTLDApplications(ctx context.Context, file string, body []byte) (*queries.ReferenceUploadResult, error) {
	const source = entities.ReferenceSourceICANNGTLDApplications
	if s.parseApplications == nil {
		return nil, fmt.Errorf("%w: %s takes no upload in this process", entities.ErrReferenceSourceDisabled, source)
	}
	if len(body) > entities.GTLDApplicationsUploadMax {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", entities.ErrReferenceUploadLarge, len(body), entities.GTLDApplicationsUploadMax)
	}
	set, err := s.parseApplications(body, file, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceGTLDApplications(ctx, set); err != nil {
		return nil, err
	}
	status := set.Status()
	problems := set.Problems
	if problems == nil {
		problems = []string{}
	}
	return &queries.ReferenceUploadResult{Source: source, Stored: len(set.Applications), Rejected: set.Rejected, Problems: problems, Status: &status}, nil
}
