package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// reconcileSource stands for the reference service: it stores IANA's list
// as fetched in the directory. err stands for a failed fetch, a source
// that is off or a list that has not changed.
type reconcileSource struct {
	listed    []*entities.IANARegistrar
	err       error
	directory *reconcileDirectory
	forced    []bool
}

func (s *reconcileSource) RefreshSource(ctx context.Context, source string, force bool) (*queries.ReferenceSourceRefresh, error) {
	s.forced = append(s.forced, force)
	r := &queries.ReferenceSourceRefresh{Source: source}
	switch {
	case source != entities.ReferenceSourceIANARegistrars:
		return nil, entities.ErrReferenceSourceUnknown
	case errors.Is(s.err, entities.ErrReferenceSourceDisabled):
		r.Outcome = queries.ReferenceDisabled
		return r, nil
	case errors.Is(s.err, entities.ErrReferenceNotModified):
		r.Outcome = queries.ReferenceUnchanged
		return r, nil
	}
	err := s.err
	if err == nil {
		err = s.directory.UpdateAll(ctx, s.listed, force)
	}
	if err != nil {
		r.Outcome, r.Error = queries.ReferenceFailed, err.Error()
		return r, err
	}
	r.Outcome = queries.ReferenceRefreshed
	return r, nil
}

// reconcileDirectory is the stored directory.
type reconcileDirectory struct {
	repositories.IANARegistrarRepository
	entries   map[int]*entities.IANARegistrar
	updateErr error
}

func (d *reconcileDirectory) UpdateAll(_ context.Context, listed []*entities.IANARegistrar, _ bool) error {
	if d.updateErr != nil {
		return d.updateErr
	}
	d.entries = map[int]*entities.IANARegistrar{}
	for _, e := range listed {
		d.entries[e.GurID] = e
	}
	return nil
}

func (d *reconcileDirectory) GetByGurID(_ context.Context, gurID int) (*entities.IANARegistrar, error) {
	if e, ok := d.entries[gurID]; ok {
		return e, nil
	}
	return nil, entities.ErrDirectoryRegistrarNotFound
}

func (d *reconcileDirectory) Count(context.Context) (int, error) { return len(d.entries), nil }

// reconcileRepo is the registrars' side, in memory.
type reconcileRepo struct {
	registrars []*entities.RegistrarListItem
	domains    map[string][]entities.TerminationCaseTLDCount
	cases      []*entities.RegistrarTerminationCase
	failStatus string
}

func (r *reconcileRepo) ListDirectoryLinked(context.Context) ([]*entities.RegistrarListItem, error) {
	out := make([]*entities.RegistrarListItem, len(r.registrars))
	for i, rar := range r.registrars {
		c := *rar
		out[i] = &c
	}
	return out, nil
}

func (r *reconcileRepo) SetIANAStatus(_ context.Context, clid string, status entities.IANARegistrarStatus) error {
	if clid == r.failStatus {
		return errors.New("connection reset")
	}
	for _, rar := range r.registrars {
		if rar.ClID.String() == clid {
			rar.IANAStatus = status
			return nil
		}
	}
	return entities.ErrRegistrarNotFound
}

func (r *reconcileRepo) SponsoredGTLDDomains(_ context.Context, clid string) ([]entities.TerminationCaseTLDCount, error) {
	return r.domains[clid], nil
}

func (r *reconcileRepo) OpenTerminationCase(_ context.Context, c *entities.RegistrarTerminationCase) (*entities.RegistrarTerminationCase, bool, error) {
	for _, open := range r.cases {
		if open.ClID == c.ClID && open.IsOpen() {
			return open, false, nil
		}
	}
	c.ID = int64(len(r.cases) + 1)
	r.cases = append(r.cases, c)
	return c, true, nil
}

func (r *reconcileRepo) ListTerminationCases(context.Context, bool) ([]*entities.RegistrarTerminationCase, error) {
	return r.cases, nil
}

func (r *reconcileRepo) GetTerminationCase(_ context.Context, id int64) (*entities.RegistrarTerminationCase, error) {
	for _, c := range r.cases {
		if c.ID == id {
			stored := *c
			return &stored, nil
		}
	}
	return nil, entities.ErrTerminationCaseNotFound
}

func (r *reconcileRepo) SaveTerminationDestinations(_ context.Context, c *entities.RegistrarTerminationCase) error {
	for _, stored := range r.cases {
		if stored.ID == c.ID {
			stored.Destinations, stored.DestinationSetAt, stored.DestinationSetBy = c.Destinations, c.DestinationSetAt, c.DestinationSetBy
			return nil
		}
	}
	return entities.ErrTerminationCaseNotFound
}

type eventTypeRecorder struct{ types []string }

func (p *eventTypeRecorder) Publish(_ context.Context, events ...entities.DomainEvent) error {
	for _, e := range events {
		p.types = append(p.types, e.Type)
	}
	return nil
}

func reconcileFixture() (*reconcileSource, *reconcileDirectory, *reconcileRepo, *eventTypeRecorder, *RegistrarReconcileService) {
	source := &reconcileSource{listed: []*entities.IANARegistrar{
		{GurID: 292, Name: "MarkMonitor Inc.", Status: entities.IANARegistrarStatusAccredited},
		{GurID: 381, Name: "Gone Registrar LLC", Status: entities.IANARegistrarStatusTerminated},
		{GurID: 500, Name: "Renamed Registrar B.V.", Status: entities.IANARegistrarStatusAccredited},
		{GurID: 9000, Name: "Never Onboarded Ltd", Status: entities.IANARegistrarStatusAccredited},
	}}
	directory := &reconcileDirectory{entries: map[int]*entities.IANARegistrar{}}
	source.directory = directory
	repo := &reconcileRepo{
		registrars: []*entities.RegistrarListItem{
			{ClID: "292-markmonitor", Name: "MarkMonitor Inc.", GurID: 292, Status: entities.RegistrarStatusOK, IANAStatus: entities.IANARegistrarStatusAccredited},
			{ClID: "381-gone", Name: "Gone Registrar LLC", GurID: 381, Status: entities.RegistrarStatusOK, IANAStatus: entities.IANARegistrarStatusAccredited},
			{ClID: "500-old-name", Name: "Old Name B.V.", GurID: 500, Status: entities.RegistrarStatusOK, IANAStatus: entities.IANARegistrarStatusAccredited},
			{ClID: "777-delisted", Name: "Delisted Inc.", GurID: 777, Status: entities.RegistrarStatusOK, IANAStatus: entities.IANARegistrarStatusAccredited},
		},
		domains: map[string][]entities.TerminationCaseTLDCount{"381-gone": {{TLD: "example", Domains: 120}, {TLD: "shop", Domains: 3}}},
	}
	pub := &eventTypeRecorder{}
	svc := NewRegistrarReconcileService(source, directory, repo, passThroughTx{}, pub, "test")
	svc.now = func() time.Time { return time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC) }
	return source, directory, repo, pub, svc
}

// The job records IANA's status, proposes a name, opens one case for a new
// termination, and touches nothing else: no registrar is created and no
// registrar's own status changes (ADR 0028, decision 7).
func TestRegistrarReconcileService_Reconcile(t *testing.T) {
	ctx := context.Background()
	_, _, repo, pub, svc := reconcileFixture()

	result, err := svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.True(t, result.DirectoryRefreshed)
	assert.Equal(t, 4, result.DirectoryEntries)
	assert.Equal(t, 4, result.Registrars)
	assert.Equal(t, 1, result.Unchanged)
	require.Len(t, result.StatusChanges, 1)
	assert.Equal(t, "381-gone", result.StatusChanges[0].ClID)
	assert.Equal(t, entities.IANARegistrarStatusTerminated, result.StatusChanges[0].To)
	require.Len(t, result.NameProposals, 1)
	assert.Equal(t, "Renamed Registrar B.V.", result.NameProposals[0].Proposed)
	require.Len(t, result.Terminations, 1)
	assert.Equal(t, int64(123), result.Terminations[0].Domains)
	assert.True(t, result.Terminations[0].Opened)
	assert.Equal(t, []string{"777-delisted"}, result.NotInDirectory)
	assert.Empty(t, result.Failures)

	assert.Len(t, repo.registrars, 4, "the directory's fourth entry is not on the platform and stays off it")
	for _, rar := range repo.registrars {
		assert.Equal(t, entities.RegistrarStatusOK, rar.Status, "%s: the job never changes a registrar's status", rar.ClID)
	}
	assert.Equal(t, "Old Name B.V.", repo.registrars[2].Name, "a name is proposed, not applied")
	require.Len(t, repo.cases, 1)
	assert.Equal(t, entities.ClIDType("381-gone"), repo.cases[0].ClID)
	assert.Equal(t, []string{entities.RegistrarEventIANAStatusUpdated, entities.RegistrarEventAccreditationTerminated}, pub.types)

	// Again: the termination is recorded, so there is no second case and no
	// second event. The name is still a proposal.
	result, err = svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.Empty(t, result.StatusChanges)
	assert.Empty(t, result.Terminations)
	assert.Len(t, result.NameProposals, 1)
	assert.Len(t, repo.cases, 1)
	assert.Len(t, pub.types, 2)
}

// A termination seen again while its case is open (the status write was
// lost, or the registrar was reinstated and terminated again) keeps the
// one case and raises no second termination event.
func TestRegistrarReconcileService_OneOpenCase(t *testing.T) {
	ctx := context.Background()
	_, _, repo, pub, svc := reconcileFixture()
	_, err := svc.Reconcile(ctx)
	require.NoError(t, err)

	repo.registrars[1].IANAStatus = entities.IANARegistrarStatusAccredited
	result, err := svc.Reconcile(ctx)
	require.NoError(t, err)
	require.Len(t, result.Terminations, 1)
	assert.False(t, result.Terminations[0].Opened)
	assert.Len(t, repo.cases, 1)
	assert.Equal(t, []string{
		entities.RegistrarEventIANAStatusUpdated, entities.RegistrarEventAccreditationTerminated, entities.RegistrarEventIANAStatusUpdated,
	}, pub.types)
}

// A directory that could not be refreshed fails the run after the
// comparison ran against what was stored; a source turned off does not.
func TestRegistrarReconcileService_DirectoryNotRefreshed(t *testing.T) {
	ctx := context.Background()

	source, directory, repo, _, svc := reconcileFixture()
	directory.entries = map[int]*entities.IANARegistrar{381: {GurID: 381, Name: "Gone Registrar LLC", Status: entities.IANARegistrarStatusTerminated}}
	source.err = errors.New("registrar-ids.xml: 503")
	result, err := svc.Reconcile(ctx)
	require.Error(t, err)
	assert.False(t, result.DirectoryRefreshed)
	assert.Contains(t, result.DirectoryNote, "503")
	assert.Len(t, result.Terminations, 1, "the stored directory was still compared")
	assert.Len(t, repo.cases, 1)

	source, directory, _, _, svc = reconcileFixture()
	directory.updateErr = entities.ErrReferenceShrunk
	result, err = svc.Reconcile(ctx)
	require.ErrorIs(t, err, entities.ErrReferenceShrunk)
	assert.False(t, result.DirectoryRefreshed)
	assert.Equal(t, 4, len(result.NotInDirectory), "nothing was stored, so nothing matched and nothing changed")
	_ = source

	source, _, _, _, svc = reconcileFixture()
	source.err = entities.ErrReferenceSourceDisabled
	result, err = svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.False(t, result.DirectoryRefreshed)
	assert.Contains(t, result.DirectoryNote, "turned off")
	assert.Equal(t, []bool{false}, source.forced, "the job never forces a list the guard refused")

	// A list IANA has not changed is no failure, and the registrars are
	// still compared against what is stored.
	source, directory, repo, _, svc = reconcileFixture()
	directory.entries = map[int]*entities.IANARegistrar{381: {GurID: 381, Name: "Gone Registrar LLC", Status: entities.IANARegistrarStatusTerminated}}
	source.err = entities.ErrReferenceNotModified
	result, err = svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.False(t, result.DirectoryRefreshed)
	assert.Contains(t, result.DirectoryNote, "has not changed")
	assert.Len(t, repo.cases, 1)

	// A process that fetches nothing compares against the stored directory.
	svc = NewRegistrarReconcileService(nil, directory, repo, passThroughTx{}, &eventTypeRecorder{}, "test")
	result, err = svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.Contains(t, result.DirectoryNote, "does not fetch")
}

// A registrar that cannot be written is reported and fails the run; the
// others are reconciled all the same, and it gets no case and no event.
func TestRegistrarReconcileService_RegistrarFails(t *testing.T) {
	_, _, repo, pub, svc := reconcileFixture()
	repo.failStatus = "381-gone"

	result, err := svc.Reconcile(context.Background())
	require.Error(t, err)
	require.Len(t, result.Failures, 1)
	assert.Equal(t, "381-gone", result.Failures[0].ClID)
	assert.Empty(t, result.StatusChanges)
	assert.Len(t, result.NameProposals, 1)
	assert.Empty(t, repo.cases)
	assert.Empty(t, pub.types)
}

// pollWarner is the daily poll-queue check as the job sees it.
type pollWarner struct {
	deep []queries.RegistrarPollQueueDepth
	err  error
}

func (p pollWarner) WarnPollQueues(context.Context) ([]queries.RegistrarPollQueueDepth, error) {
	return p.deep, p.err
}

// The daily run also checks the poll queues of registrars that are not
// connected (ADR 0028, decision 5). A check that fails fails the run, after
// the reconciliation has been reported.
func TestRegistrarReconcileService_PollQueueWarnings(t *testing.T) {
	ctx := context.Background()
	_, _, _, _, svc := reconcileFixture()

	result, err := svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.NotNil(t, result.PollQueueWarnings, "an empty list, not null, without the check")
	assert.Empty(t, result.PollQueueWarnings)

	deep := []queries.RegistrarPollQueueDepth{{ClID: "1234-rar", Connection: "provisioned", Depth: 1500}}
	svc.SetPollQueueWarner(pollWarner{deep: deep})
	result, err = svc.Reconcile(ctx)
	require.NoError(t, err)
	assert.Equal(t, deep, result.PollQueueWarnings)

	svc.SetPollQueueWarner(pollWarner{deep: deep, err: errors.New("outbox down")})
	result, err = svc.Reconcile(ctx)
	require.ErrorContains(t, err, "outbox down")
	require.NotNil(t, result)
	assert.Equal(t, deep, result.PollQueueWarnings, "what was found is still reported")
	assert.Positive(t, result.Registrars, "the reconciliation ran")
}
