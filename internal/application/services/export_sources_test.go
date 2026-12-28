package services

import (
	"context"
	"encoding/json"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type fakeDomainLister struct {
	got     queries.ListItemsQuery
	domains []*entities.Domain
	next    string
}

func (f *fakeDomainLister) ListDomains(_ context.Context, params queries.ListItemsQuery) ([]*entities.Domain, string, error) {
	f.got = params
	return f.domains, f.next, nil
}

func TestDomainExportSource(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	status := entities.DomainStatus{OK: true}
	held := entities.DomainStatus{ClientHold: true, ServerTransferProhibited: true}
	lister := &fakeDomainLister{next: "123_DOM-EX", domains: []*entities.Domain{
		{
			Name: "alpha.example", TLDName: "example", ClID: "registrar-a", Status: status,
			CreatedAt: time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC), ExpiryDate: time.Date(2027, 12, 24, 8, 0, 0, 0, time.UTC),
			RGPStatus: entities.DomainRGPStatus{AddPeriodEnd: now.Add(time.Hour), TransferLockPeriodEnd: now.Add(-time.Hour)},
		},
		{Name: "beta.example", TLDName: "example", ClID: "registrar-b", Status: held},
	}}
	src := NewDomainExportSource(lister, func() time.Time { return now })

	// The filter is the list's own type, carried as JSON.
	filter, err := json.Marshal(queries.ListDomainsFilter{TldEquals: "example", ExpiresBefore: now})
	require.NoError(t, err)

	rows, next, err := src.Page(context.Background(), filter, "100_DOM-EX", 1000)
	require.NoError(t, err)
	assert.Equal(t, "123_DOM-EX", next)
	assert.Equal(t, 1000, lister.got.PageSize)
	assert.Equal(t, "100_DOM-EX", lister.got.PageCursor)
	got, ok := lister.got.Filter.(queries.ListDomainsFilter)
	require.True(t, ok, "the repository gets the filter type the list endpoint gives it")
	assert.Equal(t, "example", got.TldEquals)
	assert.True(t, got.ExpiresBefore.Equal(now))
	assert.True(t, got.CreatedAfter.IsZero(), "a date that was not set stays unset")

	require.Len(t, rows, 2)
	assert.Len(t, rows[0], len(src.Header()))
	assert.Equal(t, []string{"alpha.example", "example", "registrar-a", "2026-12-24T08:00:00Z", "2027-12-24T08:00:00Z", "ok", "add grace"}, rows[0])
	assert.Equal(t, []string{"beta.example", "example", "registrar-b", "", "", "clientHold; serverTransferProhibited", ""}, rows[1])

	_, _, err = src.Page(context.Background(), json.RawMessage(`[]`), "", 10)
	require.ErrorIs(t, err, entities.ErrExportInvalid)
}

type fakeRegistrarLister struct {
	got   queries.ListItemsQuery
	items []*entities.RegistrarListItem
}

func (f *fakeRegistrarLister) List(_ context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error) {
	f.got = params
	return f.items, "", nil
}

func TestRegistrarExportSource(t *testing.T) {
	lister := &fakeRegistrarLister{items: []*entities.RegistrarListItem{
		{ClID: "registrar-a", Name: "=Registrar A", GurID: 1234, Status: "ok", Connection: "connected", Autorenew: true,
			DomainCount: 42, TLDList: []string{"example", "test"}, Family: &entities.RegistrarFamilyRef{Name: "family-a"}},
		{ClID: "registrar-b", Name: "Registrar B", Status: "readonly", Connection: "provisioned"},
	}}
	src := NewRegistrarExportSource(lister)
	filter, err := json.Marshal(queries.ListRegistrarsFilter{StatusEquals: "ok", SortBy: "domain_count", NoFamily: true})
	require.NoError(t, err)

	rows, next, err := src.Page(context.Background(), filter, "", 1000)
	require.NoError(t, err)
	assert.Empty(t, next)
	got, ok := lister.got.Filter.(queries.ListRegistrarsFilter)
	require.True(t, ok)
	assert.Equal(t, queries.ListRegistrarsFilter{StatusEquals: "ok", SortBy: "domain_count", NoFamily: true}, got)

	require.Len(t, rows, 2)
	assert.Len(t, rows[0], len(src.Header()))
	// The source gives the value as it is; the framework makes cells safe.
	assert.Equal(t, []string{"registrar-a", "=Registrar A", "1234", "family-a", "ok", "connected", "Enabled", "42", "example test"}, rows[0])
	assert.Equal(t, []string{"registrar-b", "Registrar B", "", "", "readonly", "provisioned", "Disabled", "0", ""}, rows[1])
}

type fakeContactLister struct {
	got   queries.ListItemsQuery
	items []*entities.ContactListItem
}

func (f *fakeContactLister) ListContacts(_ context.Context, params queries.ListItemsQuery) ([]*entities.ContactListItem, string, error) {
	f.got = params
	return f.items, "next-page", nil
}

func TestContactExportSource(t *testing.T) {
	created := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	lister := &fakeContactLister{items: []*entities.ContactListItem{
		{ID: "c-anna", RoID: "1_CONT-APEX", Name: "=Anna", Org: "Anna GmbH", Email: "anna@example.com", CC: "DE", ClID: "rar-a", CreatedAt: created, UpdatedAt: created, Used: true},
		{ID: "c-fred", RoID: "2_CONT-APEX", ClID: "rar-b"},
	}}
	src := NewContactExportSource(lister)
	assert.Equal(t, entities.ExportKindContacts, src.Kind())
	want := queries.ListContactsFilter{Usage: entities.ContactUsageUnused, ClidEquals: "rar-a", SortOrder: "desc"}
	filter, err := json.Marshal(want)
	require.NoError(t, err)

	rows, next, err := src.Page(context.Background(), filter, "1_CONT-APEX", 500)
	require.NoError(t, err)
	assert.Equal(t, "next-page", next)
	assert.Equal(t, queries.ListItemsQuery{PageSize: 500, PageCursor: "1_CONT-APEX", Filter: want}, lister.got)

	require.Len(t, rows, 2)
	assert.Len(t, rows[0], len(src.Header()))
	// The source gives the value as it is; the framework makes cells safe.
	assert.Equal(t, []string{"c-anna", "1_CONT-APEX", "=Anna", "Anna GmbH", "anna@example.com", "DE", "rar-a", "2026-11-01T10:00:00Z", "2026-11-01T10:00:00Z", "in use"}, rows[0])
	assert.Equal(t, []string{"c-fred", "2_CONT-APEX", "", "", "", "", "rar-b", "", "", "unused"}, rows[1])

	_, _, err = src.Page(context.Background(), json.RawMessage(`[]`), "", 10)
	require.ErrorIs(t, err, entities.ErrExportInvalid)
}

type fakeHostLister struct {
	got   queries.ListItemsQuery
	items []*entities.HostListItem
}

func (f *fakeHostLister) ListHosts(_ context.Context, params queries.ListItemsQuery) ([]*entities.HostListItem, string, error) {
	f.got = params
	return f.items, "next-page", nil
}

func TestHostExportSource(t *testing.T) {
	created := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	lister := &fakeHostLister{items: []*entities.HostListItem{
		{Name: "ns1.example.com", RoID: "1_HOST-APEX", ClID: "rar-a", CreatedAt: created, UpdatedAt: created,
			Addresses: []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("2001:db8::1")},
			Domains:   entities.HostListLinkCap, DomainsCapped: true, Used: true},
		{Name: "ns2.example.com", RoID: "2_HOST-APEX", ClID: "rar-b"},
	}}
	src := NewHostExportSource(lister)
	assert.Equal(t, entities.ExportKindHosts, src.Kind())
	want := queries.ListHostsFilter{Usage: entities.HostUsageUnused, ClidEquals: "rar-a", SortOrder: "desc"}
	filter, err := json.Marshal(want)
	require.NoError(t, err)

	rows, next, err := src.Page(context.Background(), filter, "1_HOST-APEX", 500)
	require.NoError(t, err)
	assert.Equal(t, "next-page", next)
	assert.Equal(t, queries.ListItemsQuery{PageSize: 500, PageCursor: "1_HOST-APEX", Filter: want}, lister.got)

	require.Len(t, rows, 2)
	assert.Len(t, rows[0], len(src.Header()))
	// A count that stopped at the row's cap says so.
	assert.Equal(t, []string{"ns1.example.com", "1_HOST-APEX", "rar-a", "192.0.2.1; 2001:db8::1", "2026-11-01T10:00:00Z", "2026-11-01T10:00:00Z", "1000+", "in use"}, rows[0])
	assert.Equal(t, []string{"ns2.example.com", "2_HOST-APEX", "rar-b", "", "", "", "0", "unused"}, rows[1])

	_, _, err = src.Page(context.Background(), json.RawMessage(`[]`), "", 10)
	require.ErrorIs(t, err, entities.ErrExportInvalid)
}
