package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// fakeReportFetcher answers from a function and counts what it was asked.
type fakeReportFetcher struct {
	off   bool
	asked []string
	fetch func(ctx context.Context, tld string, month entities.ReportMonth, registrar func(int) bool) (*entities.ReceivedRegistryReport, error)
	// fetchActivity answers for an activity report.
	fetchActivity func(ctx context.Context, ref entities.RegistryReportRef, registrar func(int) bool) (*entities.ReceivedRegistryReport, error)
}

func (f *fakeReportFetcher) Enabled() bool { return !f.off }

func (f *fakeReportFetcher) Fetch(ctx context.Context, ref entities.RegistryReportRef, registrar func(int) bool) (*entities.ReceivedRegistryReport, error) {
	if ref.ReportKind() == entities.RegistryReportKindActivity {
		f.asked = append(f.asked, ref.String())
		return f.fetchActivity(ctx, ref, registrar)
	}
	f.asked = append(f.asked, ref.TLD+" "+ref.Month.String())
	return f.fetch(ctx, ref.TLD, ref.Month, registrar)
}

// fakeReportRepository records what it was given to store.
type fakeReportRepository struct {
	repositories.RegistryReportRepository
	stored   []*entities.ReceivedRegistryReport
	storeErr error
	coverage []entities.RegistryReportCoverage
}

func (r *fakeReportRepository) Store(_ context.Context, received *entities.ReceivedRegistryReport, at time.Time) (*entities.RegistryReportStored, error) {
	if r.storeErr != nil {
		return nil, r.storeErr
	}
	r.stored = append(r.stored, received)
	file := received.File
	file.ID, file.Version = int64(len(r.stored)), 1
	return &entities.RegistryReportStored{File: file, Created: true}, nil
}

func (r *fakeReportRepository) Coverage(context.Context, []string) ([]entities.RegistryReportCoverage, error) {
	return r.coverage, nil
}

// fakeReportDirectory is the registrar directory, in pages of whatever size is
// asked for.
type fakeReportDirectory struct {
	ids []int
	err error
}

func (d fakeReportDirectory) List(_ context.Context, pageSize int, pageCursor, _, _ string) ([]*entities.IANARegistrar, error) {
	if d.err != nil {
		return nil, d.err
	}
	after := 0
	if pageCursor != "" {
		if _, err := fmt.Sscan(pageCursor, &after); err != nil {
			return nil, err
		}
	}
	var page []*entities.IANARegistrar
	for _, id := range d.ids {
		if id > after && len(page) < pageSize {
			page = append(page, &entities.IANARegistrar{GurID: id, Status: entities.IANARegistrarStatusAccredited})
		}
	}
	return page, nil
}

func (d fakeReportDirectory) GetByGurID(context.Context, int) (*entities.IANARegistrar, error) {
	return nil, entities.ErrDirectoryRegistrarNotFound
}

func (d fakeReportDirectory) Count(context.Context) (int, error) { return len(d.ids), d.err }

var reportServiceNow = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

func reportServiceClock() time.Time { return reportServiceNow }

// receivedReport is a small valid report as a fetcher returns it.
func receivedReport(t *testing.T, tld string, month entities.ReportMonth, registrar func(int) bool) *entities.ReceivedRegistryReport {
	t.Helper()
	report, err := entities.NewRegistryTransactionsReport(tld, month, 7, []entities.RegistryReportRow{{IANAID: 146, ReportedName: "GoDaddy.com, LLC", TotalDomains: 7}}, registrar)
	require.NoError(t, err)
	received, err := entities.NewReceivedRegistryReport(report, []byte("bytes of "+tld+" "+month.String()), "https://reports.example/mrr/"+tld, reportServiceNow, "1")
	require.NoError(t, err)
	return received
}

func TestRegistryReportService_Refresh(t *testing.T) {
	august := entities.ReportMonth{Year: 2026, Month: time.August}
	ref := entities.RegistryReportRef{TLD: "Accountant.", Month: august}
	ctx := context.Background()

	t.Run("reads the whole directory, a page at a time, and stores what was fetched", func(t *testing.T) {
		// More registrars than one page holds; the one the report needs
		// is on the last.
		ids := []int{146}
		for id := 2000; len(ids) < 2*registryReportDirectoryPage+4; id++ {
			ids = append(ids, id)
		}
		ids = append(ids, 99999)
		directory := fakeReportDirectory{ids: ids}
		repo := &fakeReportRepository{}
		var isRegistrar func(int) bool
		fetcher := &fakeReportFetcher{fetch: func(_ context.Context, tld string, month entities.ReportMonth, registrar func(int) bool) (*entities.ReceivedRegistryReport, error) {
			isRegistrar = registrar
			return receivedReport(t, tld, month, func(int) bool { return true }), nil
		}}
		svc := NewRegistryReportService(repo, directory, fetcher, WithRegistryReportClock(reportServiceClock))

		got, err := svc.Refresh(ctx, ref)
		require.NoError(t, err)
		assert.Equal(t, queries.RegistryReportPublished, got.Outcome)
		assert.Equal(t, "accountant", got.TLD, "the TLD is asked for as an A-label")
		assert.Equal(t, []string{"accountant 2026-08"}, fetcher.asked)
		assert.EqualValues(t, 7, got.ReportedTotal)
		require.Len(t, repo.stored, 1)
		assert.True(t, isRegistrar(99999), "a registrar on the directory's last page is known")
		assert.True(t, isRegistrar(2000))
		assert.False(t, isRegistrar(1))
	})

	for name, tc := range map[string]struct {
		fetchErr error
		outcome  string
	}{
		"not published":       {fmt.Errorf("%w: 404", entities.ErrRegistryReportNotPublished), queries.RegistryReportNotPublished},
		"a failed request":    {fmt.Errorf("%w: 503", entities.ErrReferenceFetch), queries.RegistryReportFailed},
		"too large":           {fmt.Errorf("%w: x", entities.ErrReferenceResponseLarge), queries.RegistryReportRefused},
		"the wrong header":    {fmt.Errorf("%w: x", entities.ErrRegistryReportHeader), queries.RegistryReportRefused},
		"a row that is wrong": {fmt.Errorf("%w: x", entities.ErrRegistryReportRowInvalid), queries.RegistryReportRefused},
		"no Totals row":       {fmt.Errorf("%w: x", entities.ErrRegistryReportTotals), queries.RegistryReportRefused},
	} {
		t.Run(name+" is an outcome and stores nothing", func(t *testing.T) {
			repo := &fakeReportRepository{}
			fetcher := &fakeReportFetcher{fetch: func(context.Context, string, entities.ReportMonth, func(int) bool) (*entities.ReceivedRegistryReport, error) {
				return nil, tc.fetchErr
			}}
			svc := NewRegistryReportService(repo, fakeReportDirectory{ids: []int{146}}, fetcher, WithRegistryReportClock(reportServiceClock))
			got, err := svc.Refresh(ctx, ref)
			require.NoError(t, err)
			assert.Equal(t, tc.outcome, got.Outcome)
			assert.Empty(t, repo.stored)
			assert.Zero(t, got.FileID)
			if tc.outcome == queries.RegistryReportNotPublished {
				assert.Empty(t, got.Error)
			} else {
				assert.NotEmpty(t, got.Error)
			}
		})
	}

	t.Run("a caller who gave up gets an error, not a failed report", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		fetcher := &fakeReportFetcher{fetch: func(context.Context, string, entities.ReportMonth, func(int) bool) (*entities.ReceivedRegistryReport, error) {
			cancel()
			return nil, fmt.Errorf("%w: %w", entities.ErrReferenceFetch, context.Canceled)
		}}
		svc := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, fetcher)
		_, err := svc.Refresh(cancelled, ref)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("a store that fails is an error, for a retry to cure", func(t *testing.T) {
		repo := &fakeReportRepository{storeErr: errors.New("connection refused")}
		fetcher := &fakeReportFetcher{fetch: func(_ context.Context, tld string, month entities.ReportMonth, registrar func(int) bool) (*entities.ReceivedRegistryReport, error) {
			return receivedReport(t, tld, month, registrar), nil
		}}
		svc := NewRegistryReportService(repo, fakeReportDirectory{ids: []int{146}}, fetcher)
		_, err := svc.Refresh(ctx, ref)
		require.ErrorContains(t, err, "connection refused")
	})

	t.Run("a directory that cannot be read makes no request", func(t *testing.T) {
		fetcher := &fakeReportFetcher{}
		svc := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{err: errors.New("connection refused")}, fetcher)
		_, err := svc.Refresh(ctx, ref)
		require.ErrorContains(t, err, "connection refused")
		assert.Empty(t, fetcher.asked)
	})

	t.Run("what is not a report to ask for makes no request", func(t *testing.T) {
		fetcher := &fakeReportFetcher{}
		svc := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, fetcher)
		_, err := svc.Refresh(ctx, entities.RegistryReportRef{TLD: "example.com", Month: august})
		require.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		_, err = svc.Refresh(ctx, entities.RegistryReportRef{TLD: "gym"})
		require.ErrorIs(t, err, entities.ErrReportMonthInvalid)
		assert.Empty(t, fetcher.asked)
	})

	t.Run("with the source off nothing is asked for", func(t *testing.T) {
		for _, fetcher := range []*fakeReportFetcher{nil, {off: true}} {
			var svc *RegistryReportService
			if fetcher == nil {
				svc = NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, nil)
			} else {
				svc = NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, fetcher)
			}
			_, err := svc.Refresh(ctx, ref)
			require.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		}
	})
}

func TestRegistryReportService_Refresh_Activity(t *testing.T) {
	august := entities.ReportMonth{Year: 2026, Month: time.August}
	ctx := context.Background()
	received := func(t *testing.T, ref entities.RegistryReportRef) *entities.ReceivedRegistryReport {
		t.Helper()
		report, err := entities.NewRegistryActivityReport(ref.TLD, ref.Month, []entities.RegistryActivityValue{{Field: "srs-dom-create", Value: 173}})
		require.NoError(t, err)
		out, err := entities.NewReceivedRegistryActivityReport(report, []byte("srs-dom-create\r\n173"), "https://reports.example/mrr/"+ref.TLD, reportServiceNow, "1")
		require.NoError(t, err)
		return out
	}

	// The directory cannot be read, and is not: an activity report names
	// no registrar.
	directory := fakeReportDirectory{err: errors.New("not asked")}
	repo := &fakeReportRepository{}
	var asked entities.RegistryReportRef
	var passed func(int) bool
	fetcher := &fakeReportFetcher{fetchActivity: func(_ context.Context, ref entities.RegistryReportRef, registrar func(int) bool) (*entities.ReceivedRegistryReport, error) {
		asked, passed = ref, registrar
		return received(t, ref), nil
	}}
	svc := NewRegistryReportService(repo, directory, fetcher, WithRegistryReportClock(reportServiceClock))

	result, err := svc.Refresh(ctx, entities.RegistryReportRef{TLD: "Accountant.", Month: august, Kind: "Activity"})
	require.NoError(t, err)
	assert.Equal(t, entities.RegistryReportRef{TLD: "accountant", Month: august, Kind: entities.RegistryReportKindActivity}, asked, "the fetcher gets the reference normalised")
	assert.Nil(t, passed)
	assert.Equal(t, queries.RegistryReportPublished, result.Outcome)
	assert.Equal(t, entities.RegistryReportKindActivity, result.Kind)
	assert.Zero(t, result.ReportedTotal)
	require.Len(t, repo.stored, 1)
	assert.NotNil(t, repo.stored[0].Activity)

	// A month ICANN does not have yet is an outcome for this kind too.
	fetcher.fetchActivity = func(context.Context, entities.RegistryReportRef, func(int) bool) (*entities.ReceivedRegistryReport, error) {
		return nil, entities.ErrRegistryReportNotPublished
	}
	result, err = svc.Refresh(ctx, entities.RegistryReportRef{TLD: "accountant", Month: august, Kind: entities.RegistryReportKindActivity})
	require.NoError(t, err)
	assert.Equal(t, queries.RegistryReportNotPublished, result.Outcome)
	assert.Equal(t, entities.RegistryReportKindActivity, result.Kind)

	// A kind that is not one makes no request.
	before := len(fetcher.asked)
	_, err = svc.Refresh(ctx, entities.RegistryReportRef{TLD: "accountant", Month: august, Kind: "zone"})
	assert.ErrorIs(t, err, entities.ErrRegistryReportKindInvalid)
	assert.Len(t, fetcher.asked, before)
}

func TestRegistryReportService_Plan(t *testing.T) {
	ctx := context.Background()
	version := []entities.RegistryReportFile{{State: entities.RegistryReportFilePublished}}
	repo := &fakeReportRepository{coverage: []entities.RegistryReportCoverage{
		{TLD: "accountant", Month: entities.ReportMonth{Year: 2026, Month: time.October}, Kind: entities.RegistryReportKindTransactions, Versions: version},
	}}
	directory := fakeReportDirectory{ids: []int{146}}
	on := &fakeReportFetcher{}
	svc := NewRegistryReportService(repo, directory, on, WithRegistryReportClock(reportServiceClock))

	plan, err := svc.Plan(ctx, queries.RegistryReportSelection{})
	require.NoError(t, err)
	assert.True(t, plan.Enabled)
	assert.True(t, plan.StopAtUnpublished)
	tx, act := entities.RegistryReportKindTransactions, entities.RegistryReportKindActivity
	october, november := entities.ReportMonth{Year: 2026, Month: time.October}, entities.ReportMonth{Year: 2026, Month: time.November}
	// The TLD has no activity report yet: it is due from the first month
	// stored.
	assert.Equal(t, []entities.RegistryReportRef{
		{TLD: "accountant", Month: november, Kind: tx},
		{TLD: "accountant", Month: october, Kind: act, Leading: true}, {TLD: "accountant", Month: november, Kind: act, Leading: true},
	}, plan.Reports)

	plan, err = svc.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "202607", To: "2026-08"})
	require.NoError(t, err)
	assert.False(t, plan.StopAtUnpublished, "a backfill asks for every month of its range")
	assert.Len(t, plan.Reports, 4, "two months of both kinds")

	plan, err = svc.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, Kinds: []string{tx}, From: "2026-07"})
	require.NoError(t, err)
	assert.Equal(t, []entities.RegistryReportRef{{TLD: "gym", Month: entities.ReportMonth{Year: 2026, Month: time.July}, Kind: tx}}, plan.Reports, "to is from when left out")

	for name, tc := range map[string]struct {
		selection queries.RegistryReportSelection
		want      error
	}{
		"TLDs and no month":   {queries.RegistryReportSelection{TLDs: []string{"gym"}}, entities.ErrRegistryReportSelectionInvalid},
		"a month and no TLD":  {queries.RegistryReportSelection{From: "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"only an end":         {queries.RegistryReportSelection{TLDs: []string{"gym"}, To: "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"not a month":         {queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "July"}, entities.ErrReportMonthInvalid},
		"the month under way": {queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "2026-12"}, entities.ErrRegistryReportSelectionInvalid},
		"not a TLD":           {queries.RegistryReportSelection{TLDs: []string{"a.b"}, From: "2026-07"}, entities.ErrReferenceEntryInvalid},
		"not a kind":          {queries.RegistryReportSelection{TLDs: []string{"gym"}, Kinds: []string{"zone"}, From: "2026-07"}, entities.ErrRegistryReportKindInvalid},
		"kinds and no TLD":    {queries.RegistryReportSelection{Kinds: []string{"activity"}}, entities.ErrRegistryReportSelectionInvalid},
	} {
		_, err := svc.Plan(ctx, tc.selection)
		assert.ErrorIs(t, err, tc.want, name)
	}

	// Off: nothing is planned, and a selection that is wrong is still
	// said to be.
	off := NewRegistryReportService(repo, directory, &fakeReportFetcher{off: true}, WithRegistryReportClock(reportServiceClock))
	plan, err = off.Plan(ctx, queries.RegistryReportSelection{})
	require.NoError(t, err)
	assert.False(t, plan.Enabled)
	assert.Empty(t, plan.Reports)
	plan, err = off.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "2026-07"})
	require.NoError(t, err)
	assert.False(t, plan.Enabled)
	assert.Empty(t, plan.Reports)
	_, err = off.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}})
	assert.ErrorIs(t, err, entities.ErrRegistryReportSelectionInvalid)

	empty := NewRegistryReportService(repo, fakeReportDirectory{}, on, WithRegistryReportClock(reportServiceClock))
	_, err = empty.Plan(ctx, queries.RegistryReportSelection{})
	assert.ErrorIs(t, err, entities.ErrRegistryReportDirectoryEmpty)

	// Activity reports are not read against the directory, so a backfill
	// of them alone does not need one.
	plan, err = empty.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, Kinds: []string{act}, From: "2026-07"})
	require.NoError(t, err)
	assert.Len(t, plan.Reports, 1)
	_, err = empty.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "2026-07"})
	assert.ErrorIs(t, err, entities.ErrRegistryReportDirectoryEmpty, "both kinds include the one that needs it")

	// With nothing to ask for the directory is not looked at: the schedule
	// runs on installations that follow no TLD and have no directory.
	idle := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{err: errors.New("not asked")}, on, WithRegistryReportClock(reportServiceClock))
	plan, err = idle.Plan(ctx, queries.RegistryReportSelection{})
	require.NoError(t, err)
	assert.True(t, plan.Enabled)
	assert.Empty(t, plan.Reports)
}

// fakeReportDelegations is the stored gTLD list, by name.
type fakeReportDelegations struct {
	on  map[string]time.Time
	err error
}

func (d fakeReportDelegations) GetGTLDContract(_ context.Context, name string) (*entities.GTLDContract, error) {
	if d.err != nil {
		return nil, d.err
	}
	on, ok := d.on[name]
	if !ok {
		return nil, nil
	}
	if on.IsZero() {
		return &entities.GTLDContract{Name: name}, nil
	}
	return &entities.GTLDContract{Name: name, DelegatedOn: &on}, nil
}

func TestRegistryReportService_Plan_FromEarliest(t *testing.T) {
	ctx := context.Background()
	tx := entities.RegistryReportKindTransactions
	delegations := fakeReportDelegations{on: map[string]time.Time{
		"gym":     time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC),
		"signed":  {},
		"longago": time.Date(2003, 1, 1, 0, 0, 0, 0, time.UTC),
	}}
	svc := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, &fakeReportFetcher{},
		WithRegistryReportClock(reportServiceClock), WithRegistryReportDelegations(delegations))
	october, november := entities.ReportMonth{Year: 2026, Month: time.October}, entities.ReportMonth{Year: 2026, Month: time.November}

	// From the month of delegation to the last month that has ended.
	plan, err := svc.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"Gym"}, Kinds: []string{tx}, From: "earliest"})
	require.NoError(t, err)
	assert.False(t, plan.StopAtUnpublished, "a backfill goes on past a month ICANN does not have")
	assert.Equal(t, []entities.RegistryReportRef{{TLD: "gym", Month: october, Kind: tx}, {TLD: "gym", Month: november, Kind: tx}}, plan.Reports)

	// Or to the month named.
	plan, err = svc.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, Kinds: []string{tx}, From: "earliest", To: "2026-10"})
	require.NoError(t, err)
	assert.Equal(t, []entities.RegistryReportRef{{TLD: "gym", Month: october, Kind: tx}}, plan.Reports)

	for name, selection := range map[string]queries.RegistryReportSelection{
		"a TLD the list does not have":      {TLDs: []string{"gym", "yoga"}, From: "earliest"},
		"a TLD signed and not delegated":    {TLDs: []string{"signed"}, From: "earliest"},
		"more months than one run asks for": {TLDs: []string{"longago"}, From: "earliest"},
		"no TLD":                            {From: "earliest"},
	} {
		_, err := svc.Plan(ctx, selection)
		assert.ErrorIs(t, err, entities.ErrRegistryReportSelectionInvalid, name)
	}

	// The reference data out of reach is not a refusal: a retry may cure it.
	broken := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, &fakeReportFetcher{},
		WithRegistryReportClock(reportServiceClock), WithRegistryReportDelegations(fakeReportDelegations{err: errors.New("no connection")}))
	_, err = broken.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "earliest"})
	require.Error(t, err)
	assert.NotErrorIs(t, err, entities.ErrRegistryReportSelectionInvalid)

	// Built without the reference data, no delegation date is known.
	without := NewRegistryReportService(&fakeReportRepository{}, fakeReportDirectory{ids: []int{146}}, &fakeReportFetcher{}, WithRegistryReportClock(reportServiceClock))
	_, err = without.Plan(ctx, queries.RegistryReportSelection{TLDs: []string{"gym"}, From: "earliest"})
	assert.ErrorIs(t, err, entities.ErrRegistryReportSelectionInvalid)
}
