package queries

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func TestListDomainsFilterValidate(t *testing.T) {
	require.NoError(t, ListDomainsFilter{}.Validate())
	require.NoError(t, ListDomainsFilter{
		Statuses: []string{entities.DomainStatusClientHold, entities.DomainStatusPendingDelete}, Lifecycle: entities.DomainLifecycleRedemption,
		DNSSEC: entities.DomainDNSSECSigned, SortBy: entities.DomainSortExpiry, SortOrder: "desc", Nameserver: "ns1.example",
	}.Validate())

	for name, bad := range map[string]ListDomainsFilter{
		"a status that is not one":          {Statuses: []string{"ok", "client_hold"}},
		"a lifecycle stage that is not one": {Lifecycle: "retired"},
		"a dnssec value that is not one":    {DNSSEC: "yes"},
		"a nameserver and none":             {Nameserver: "ns1.example", NoNameservers: true},
		"an order that is not one":          {SortBy: "price"},
		"a direction that is not one":       {SortOrder: "up"},
	} {
		require.ErrorIs(t, bad.Validate(), entities.ErrInvalidDomainFilter, name)
	}
}

func TestListDomainsFilterSortAndEmpty(t *testing.T) {
	by, desc := ListDomainsFilter{}.Sort()
	assert.Equal(t, entities.DomainSortRoID, by)
	assert.False(t, desc)
	by, desc = ListDomainsFilter{SortBy: entities.DomainSortName, SortOrder: "desc"}.Sort()
	assert.Equal(t, entities.DomainSortName, by)
	assert.True(t, desc)

	assert.True(t, ListDomainsFilter{SortBy: entities.DomainSortExpiry, SortOrder: "desc"}.IsEmpty(), "an order is not a criterion")
	for name, f := range map[string]ListDomainsFilter{
		"statuses": {Statuses: []string{"ok"}}, "lifecycle": {Lifecycle: entities.DomainLifecycleExpired}, "contact": {ContactID: "c"},
		"nameserver": {Nameserver: "ns"}, "no nameservers": {NoNameservers: true}, "dnssec": {DNSSEC: "signed"},
		"phase": {RegistrationPhase: "GA"}, "transferred": {TransferredAfter: time.Now()}, "family": {FamilyEquals: "f"}, "idn": {IDN: true},
	} {
		assert.False(t, f.IsEmpty(), name)
	}
}

// The filter is carried to a background export as JSON, and a next link
// carries it as a query string: neither may lose a field.
func TestListDomainsFilterIsCarriedWhole(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	f := ListDomainsFilter{
		NameLike: "shop", TldEquals: "example", Statuses: []string{"clientHold", "serverHold"}, Lifecycle: entities.DomainLifecycleRedemption,
		ContactID: "c-1", Nameserver: "ns1.example", DNSSEC: entities.DomainDNSSECUnsigned, RegistrationPhase: "GA1",
		TransferredAfter: at, FamilyEquals: "fam", IDN: true, SortBy: entities.DomainSortExpiry, SortOrder: "desc",
	}
	raw, err := json.Marshal(f)
	require.NoError(t, err)
	var back ListDomainsFilter
	require.NoError(t, json.Unmarshal(raw, &back))
	assert.Equal(t, f, back)

	assert.Equal(t, "&name_like=shop&tld_equals=example&status=clientHold%2CserverHold&lifecycle=redemption&contact_id=c-1&nameserver=ns1.example"+
		"&dnssec=unsigned&registration_phase=GA1&transferred_after=2026-12-01T00:00:00Z&family_equals=fam&idn=true&sort_by=expiry&sort_order=desc",
		f.ToQueryParams())
	assert.Equal(t, "&no_nameservers=true", ListDomainsFilter{NoNameservers: true}.ToQueryParams())
}

func TestListDomainsFilterDescribe(t *testing.T) {
	assert.Empty(t, ListDomainsFilter{}.Describe(), "the whole list in its default order has nothing to say")
	got := ListDomainsFilter{
		NameLike: "shop", TldEquals: "co", ClidEquals: "146-godaddy", Statuses: []string{"clientHold", "serverHold"},
		Lifecycle: entities.DomainLifecycleRedemption, NoNameservers: true, IDN: true,
		ExpiresBefore: time.Date(2027, 1, 25, 0, 0, 0, 0, time.UTC), CreatedAfter: time.Date(2026, 1, 2, 23, 59, 59, 0, time.UTC),
		SortBy: entities.DomainSortExpiry, SortOrder: "desc",
	}.Describe()
	assert.Equal(t, []string{
		"Name contains shop", "Registrar 146-godaddy", "TLD co", "Status clientHold and serverHold", "Lifecycle redemption",
		"Created after 2026-01-02 23:59 UTC", "Expires before 2027-01-25", "No nameservers", "IDN only", "Sorted by expiry, descending",
	}, got)
	assert.Equal(t, []string{"Sorted by roid, descending"}, ListDomainsFilter{SortOrder: "desc"}.Describe())
}

func TestListRegistrarsFilterDescribe(t *testing.T) {
	assert.Empty(t, ListRegistrarsFilter{}.Describe())
	// An order the list does not have is not described: the rows are by client ID.
	assert.Equal(t, []string{"Name contains acme", "IANA ID 146", "Connection connected", "In no family"},
		ListRegistrarsFilter{NameLike: "acme", GuridEquals: 146, ConnectionEquals: "connected", NoFamily: true, SortBy: "name", SortOrder: "desc"}.Describe())
	// By domains is descending unless ascending is asked for, as the list orders it.
	assert.Equal(t, []string{"Sorted by domains, descending"}, ListRegistrarsFilter{SortBy: "domain_count"}.Describe())
	assert.Equal(t, []string{"Sorted by domains, ascending"}, ListRegistrarsFilter{SortBy: "domain_count", SortOrder: "asc"}.Describe())
}
