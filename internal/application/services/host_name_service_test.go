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
)

// fakeHostNames answers CountHostNames from a list of ranges and records
// what it was asked.
type fakeHostNames struct {
	batches  []queries.HostNameBatch
	fail     error
	asked    []string
	recorded *entities.HostNameCount
	last     *entities.HostNameCount
	// one is the name GetHostName finds, when set.
	one *entities.HostNameUsage
}

func (f *fakeHostNames) ListHostNames(context.Context, queries.ListHostNamesFilter, int, string) ([]*entities.HostNameUsage, string, error) {
	return []*entities.HostNameUsage{{Name: "ns1.example.com", Hosts: 2, Domains: 9}}, "next", nil
}

func (f *fakeHostNames) GetHostName(context.Context, string) (*entities.HostNameUsage, error) {
	if f.one != nil {
		kept := *f.one
		return &kept, nil
	}
	return nil, entities.ErrHostNameNotCounted
}

func (f *fakeHostNames) LastHostNameCount(context.Context) (*entities.HostNameCount, error) {
	return f.last, nil
}

func (f *fakeHostNames) RecordHostNameCount(_ context.Context, count entities.HostNameCount) error {
	f.recorded = &count
	return nil
}

func (f *fakeHostNames) CountHostNames(_ context.Context, after string, _ int, _ time.Time) (queries.HostNameBatch, error) {
	f.asked = append(f.asked, after)
	if len(f.asked) > len(f.batches) {
		return queries.HostNameBatch{}, f.fail
	}
	return f.batches[len(f.asked)-1], nil
}

func newTestHostNameService(names *fakeHostNames) *HostNameService {
	svc := NewHostNameService(names)
	svc.pause = 0
	return svc
}

func TestHostNameServiceCountAll(t *testing.T) {
	names := &fakeHostNames{batches: []queries.HostNameBatch{
		{Next: "ns1.b.example", Names: 2, Changed: 2},
		{Next: "ns1.d.example", Names: 2, Changed: 1, Removed: 1},
		{Next: "ns1.e.example", Names: 1, Done: true},
	}}
	var seen []string
	count, err := newTestHostNameService(names).CountAll(context.Background(), queries.HostNameProgress{}, func(at queries.HostNameProgress) {
		seen = append(seen, at.After)
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"", "ns1.b.example", "ns1.d.example"}, names.asked, "each range starts after the last name of the one before")
	assert.Equal(t, []string{"ns1.b.example", "ns1.d.example", "ns1.e.example"}, seen)
	assert.Equal(t, int64(5), count.Names)
	assert.Equal(t, int64(3), count.Changed)
	assert.Equal(t, int64(1), count.Removed)
	assert.False(t, count.StartedAt.IsZero())
	assert.False(t, count.CompletedAt.Before(count.StartedAt))
	require.NotNil(t, names.recorded, "a pass that reaches the end is recorded")
	assert.Equal(t, count, *names.recorded)
}

func TestHostNameServiceCountAllGoesOnFromWhereItStopped(t *testing.T) {
	started := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	names := &fakeHostNames{batches: []queries.HostNameBatch{{Names: 0, Done: true}}}
	from := queries.HostNameProgress{After: "ns1.m.example", Count: entities.HostNameCount{StartedAt: started, Names: 4000, Changed: 7}}
	count, err := newTestHostNameService(names).CountAll(context.Background(), from, nil)
	require.NoError(t, err)

	assert.Equal(t, []string{"ns1.m.example"}, names.asked)
	assert.Equal(t, started, count.StartedAt, "the pass began when its first attempt did")
	assert.Equal(t, int64(4000), count.Names)
	assert.Equal(t, int64(7), count.Changed)
}

func TestHostNameServiceCountAllRecordsNothingWhenItFails(t *testing.T) {
	names := &fakeHostNames{
		batches: []queries.HostNameBatch{{Next: "ns1.b.example", Names: 2}},
		fail:    entities.ErrHostSearchTimeout,
	}
	count, err := newTestHostNameService(names).CountAll(context.Background(), queries.HostNameProgress{}, nil)
	require.ErrorIs(t, err, entities.ErrHostSearchTimeout)
	assert.Equal(t, int64(2), count.Names)
	assert.Nil(t, names.recorded)
}

func TestHostNameServiceCountAllStopsWhenCancelled(t *testing.T) {
	names := &fakeHostNames{batches: []queries.HostNameBatch{{Next: "ns1.b.example", Names: 2}, {Next: "ns1.c.example", Names: 2}}}
	svc := NewHostNameService(names)
	svc.pause = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	_, err := svc.CountAll(ctx, queries.HostNameProgress{}, func(queries.HostNameProgress) { cancel() })
	require.True(t, errors.Is(err, context.Canceled))
	assert.Len(t, names.asked, 1)
	assert.Nil(t, names.recorded)
}

func TestHostNameServiceListSaysWhenTheFiguresWereCounted(t *testing.T) {
	last := &entities.HostNameCount{CompletedAt: time.Date(2026, 12, 28, 4, 30, 0, 0, time.UTC), Names: 12}
	page, err := newTestHostNameService(&fakeHostNames{last: last}).ListHostNames(context.Background(), queries.ListHostNamesFilter{}, 25, "")
	require.NoError(t, err)
	require.Len(t, page.Names, 1)
	assert.Equal(t, "next", page.Cursor)
	assert.Equal(t, last, page.Counted)
	assert.Equal(t, last.CompletedAt, page.Names[0].CountedAt, "a pass since the figures last changed counted the name again")

	page, err = newTestHostNameService(&fakeHostNames{}).ListHostNames(context.Background(), queries.ListHostNamesFilter{}, 25, "")
	require.NoError(t, err)
	assert.Nil(t, page.Counted, "no pass has finished")
}

func TestHostNameServiceGetSaysWhenTheNameWasLastCounted(t *testing.T) {
	changed := time.Date(2026, 8, 1, 7, 0, 0, 0, time.UTC)
	pass := time.Date(2026, 12, 28, 7, 4, 0, 0, time.UTC)
	kept := &entities.HostNameUsage{Name: "ns1.example.com", Hosts: 2, Domains: 9, CountedAt: changed}

	// Unchanged since August, counted again by last night's pass.
	got, err := newTestHostNameService(&fakeHostNames{one: kept, last: &entities.HostNameCount{CompletedAt: pass}}).GetHostName(context.Background(), "ns1.example.com")
	require.NoError(t, err)
	assert.Equal(t, pass, got.CountedAt)

	// Written by a pass still running: its own time is the later one.
	got, err = newTestHostNameService(&fakeHostNames{one: kept, last: &entities.HostNameCount{CompletedAt: changed.Add(-24 * time.Hour)}}).GetHostName(context.Background(), "ns1.example.com")
	require.NoError(t, err)
	assert.Equal(t, changed, got.CountedAt)

	// No pass has finished.
	got, err = newTestHostNameService(&fakeHostNames{one: kept}).GetHostName(context.Background(), "ns1.example.com")
	require.NoError(t, err)
	assert.Equal(t, changed, got.CountedAt)

	_, err = newTestHostNameService(&fakeHostNames{}).GetHostName(context.Background(), "nowhere.example")
	assert.ErrorIs(t, err, entities.ErrHostNameNotCounted)
}
