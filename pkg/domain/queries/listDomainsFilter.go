package queries

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ListDomainsFilter narrows and orders the domains list. The list, its count
// and its export all take this one type, so they cannot disagree about what
// a filter matches. Every field set must hold (they are ANDed).
type ListDomainsFilter struct {
	// RoidGreaterThan eliminates all domains with a Roid less than the given
	// value: a ROID, or just its number.
	RoidGreaterThan string
	// RoidLessThan eliminates all domains with a Roid greater than the given
	// value: a ROID, or just its number.
	RoidLessThan string
	// NameLike does a like search on the Name
	NameLike string
	// NameEquals does an equals search on the Name
	NameEquals string
	// TldEquals does an equals search on the Tld
	TldEquals string
	// ClidEquals does an equals search on the ClID
	ClidEquals string
	// ExpiresBefore does a less than search on the ExpiryDate
	ExpiresBefore time.Time
	// ExpiresAfter does a greater than search on the ExpiryDate
	ExpiresAfter time.Time
	// CreatedBefore does a less than search on the CreatedDate
	CreatedBefore time.Time
	// CreatedAfter does a greater than search on the CreatedDate
	CreatedAfter time.Time

	// Statuses keeps the domains that carry every one of these EPP statuses
	// (entities.ValidDomainStatuses, e.g. clientHold).
	Statuses []string `json:",omitempty"`
	// Lifecycle keeps the domains in one stage of their life, decided
	// against the clock when the list is read.
	Lifecycle entities.DomainLifecycle `json:",omitempty"`
	// ContactID keeps the domains that name this contact in any role.
	ContactID string `json:",omitempty"`
	// Nameserver keeps the domains delegated to this host: a host name,
	// which is every registrar's host of that name, or a host ROID, which
	// is that one host object.
	Nameserver string `json:",omitempty"`
	// NoNameservers keeps the domains delegated to no host.
	NoNameservers bool `json:",omitempty"`
	// DNSSEC keeps the signed domains (entities.DomainDNSSECSigned: at least
	// one DS record) or the unsigned ones.
	DNSSEC string `json:",omitempty"`
	// RegistrationPhase keeps the domains registered in the phase of this
	// name.
	RegistrationPhase string `json:",omitempty"`
	// TransferredAfter keeps the domains that last changed registrar after
	// this time.
	TransferredAfter time.Time
	// FamilyEquals keeps the domains sponsored by a member of this
	// registrar family (ADR 0025).
	FamilyEquals string `json:",omitempty"`
	// IDN keeps the internationalised names: those whose label is an
	// A-label (xn--).
	IDN bool `json:",omitempty"`

	// SortBy orders the list; empty is by ROID. SortOrder is asc (the
	// default) or desc. They order the list and are not criteria: IsEmpty
	// ignores them.
	SortBy    entities.DomainSort `json:",omitempty"`
	SortOrder string              `json:",omitempty"`
}

// Validate refuses a filter the list cannot take, with
// entities.ErrInvalidDomainFilter.
func (df ListDomainsFilter) Validate() error {
	for _, status := range df.Statuses {
		if !slices.Contains(entities.ValidDomainStatuses, status) {
			return fmt.Errorf("%w: %q is not a domain status", entities.ErrInvalidDomainFilter, status)
		}
	}
	if df.Lifecycle != "" && !df.Lifecycle.Valid() {
		return fmt.Errorf("%w: %q is not a lifecycle stage", entities.ErrInvalidDomainFilter, df.Lifecycle)
	}
	if df.DNSSEC != "" && df.DNSSEC != entities.DomainDNSSECSigned && df.DNSSEC != entities.DomainDNSSECUnsigned {
		return fmt.Errorf("%w: dnssec is %q or %q", entities.ErrInvalidDomainFilter, entities.DomainDNSSECSigned, entities.DomainDNSSECUnsigned)
	}
	if df.Nameserver != "" && df.NoNameservers {
		return fmt.Errorf("%w: a nameserver and no nameservers cannot both be asked for", entities.ErrInvalidDomainFilter)
	}
	if df.SortBy != "" && !df.SortBy.Valid() {
		return fmt.Errorf("%w: %q is not something the list is sorted by", entities.ErrInvalidDomainFilter, df.SortBy)
	}
	if df.SortOrder != "" && df.SortOrder != "asc" && df.SortOrder != "desc" {
		return fmt.Errorf("%w: sort order is asc or desc", entities.ErrInvalidDomainFilter)
	}
	return nil
}

// Sort is what the list is ordered on, and whether descending.
func (df ListDomainsFilter) Sort() (by entities.DomainSort, desc bool) {
	by = df.SortBy
	if by == "" {
		by = entities.DomainSortRoID
	}
	return by, df.SortOrder == "desc"
}

// ToQueryParams converts the Filter to a query string that can be appended to the URL
func (df ListDomainsFilter) ToQueryParams() string {
	queryString := ""
	if df.RoidGreaterThan != "" {
		queryString += "&roid_greater_than=" + df.RoidGreaterThan
	}
	if df.RoidLessThan != "" {
		queryString += "&roid_less_than=" + df.RoidLessThan
	}
	if df.NameLike != "" {
		queryString += "&name_like=" + df.NameLike
	}
	if df.NameEquals != "" {
		queryString += "&name_equals=" + df.NameEquals
	}
	if df.TldEquals != "" {
		queryString += "&tld_equals=" + df.TldEquals
	}
	if df.ClidEquals != "" {
		queryString += "&clid_equals=" + df.ClidEquals
	}
	if !df.ExpiresBefore.IsZero() {
		queryString += "&expires_before=" + df.ExpiresBefore.Format(time.RFC3339)
	}
	if !df.ExpiresAfter.IsZero() {
		queryString += "&expires_after=" + df.ExpiresAfter.Format(time.RFC3339)
	}
	if !df.CreatedBefore.IsZero() {
		queryString += "&created_before=" + df.CreatedBefore.Format(time.RFC3339)
	}
	if !df.CreatedAfter.IsZero() {
		queryString += "&created_after=" + df.CreatedAfter.Format(time.RFC3339)
	}
	if len(df.Statuses) > 0 {
		queryString += "&status=" + url.QueryEscape(strings.Join(df.Statuses, ","))
	}
	if df.Lifecycle != "" {
		queryString += "&lifecycle=" + url.QueryEscape(string(df.Lifecycle))
	}
	if df.ContactID != "" {
		queryString += "&contact_id=" + url.QueryEscape(df.ContactID)
	}
	if df.Nameserver != "" {
		queryString += "&nameserver=" + url.QueryEscape(df.Nameserver)
	}
	if df.NoNameservers {
		queryString += "&no_nameservers=true"
	}
	if df.DNSSEC != "" {
		queryString += "&dnssec=" + url.QueryEscape(df.DNSSEC)
	}
	if df.RegistrationPhase != "" {
		queryString += "&registration_phase=" + url.QueryEscape(df.RegistrationPhase)
	}
	if !df.TransferredAfter.IsZero() {
		queryString += "&transferred_after=" + df.TransferredAfter.Format(time.RFC3339)
	}
	if df.FamilyEquals != "" {
		queryString += "&family_equals=" + url.QueryEscape(df.FamilyEquals)
	}
	if df.IDN {
		queryString += "&idn=true"
	}
	if df.SortBy != "" {
		queryString += "&sort_by=" + url.QueryEscape(string(df.SortBy))
	}
	if df.SortOrder != "" {
		queryString += "&sort_order=" + url.QueryEscape(df.SortOrder)
	}
	return queryString
}

// describeTime writes a time of a filter: the day when it is midnight UTC,
// the minute otherwise.
func describeTime(t time.Time) string {
	t = t.UTC()
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04 UTC")
}

// Describe says in words what the filter narrows the list to and how it is
// ordered, a phrase per criterion, in the order the page shows them. It is
// what an export is marked with (ADR 0031); empty for the whole list in its
// default order.
func (df ListDomainsFilter) Describe() []string {
	var out []string
	add := func(set bool, format string, args ...any) {
		if set {
			out = append(out, fmt.Sprintf(format, args...))
		}
	}
	add(df.NameLike != "", "Name contains %s", df.NameLike)
	add(df.NameEquals != "", "Name is %s", df.NameEquals)
	add(df.ClidEquals != "", "Registrar %s", df.ClidEquals)
	add(df.FamilyEquals != "", "Registrar family %s", df.FamilyEquals)
	add(df.TldEquals != "", "TLD %s", df.TldEquals)
	add(len(df.Statuses) > 0, "Status %s", strings.Join(df.Statuses, " and "))
	add(df.Lifecycle != "", "Lifecycle %s", df.Lifecycle)
	add(!df.CreatedAfter.IsZero(), "Created after %s", describeTime(df.CreatedAfter))
	add(!df.CreatedBefore.IsZero(), "Created before %s", describeTime(df.CreatedBefore))
	add(!df.ExpiresAfter.IsZero(), "Expires after %s", describeTime(df.ExpiresAfter))
	add(!df.ExpiresBefore.IsZero(), "Expires before %s", describeTime(df.ExpiresBefore))
	add(!df.TransferredAfter.IsZero(), "Transferred after %s", describeTime(df.TransferredAfter))
	add(df.ContactID != "", "Contact %s", df.ContactID)
	add(df.Nameserver != "", "Nameserver %s", df.Nameserver)
	add(df.NoNameservers, "No nameservers")
	add(df.DNSSEC != "", "DNSSEC %s", df.DNSSEC)
	add(df.RegistrationPhase != "", "Registration phase %s", df.RegistrationPhase)
	add(df.IDN, "IDN only")
	add(df.RoidGreaterThan != "", "RoID above %s", df.RoidGreaterThan)
	add(df.RoidLessThan != "", "RoID below %s", df.RoidLessThan)
	if by, desc := df.Sort(); df.SortBy != "" || desc {
		direction := "ascending"
		if desc {
			direction = "descending"
		}
		add(true, "Sorted by %s, %s", by, direction)
	}
	return out
}

// IsEmpty returns true if all filter criteria are zero/empty.
func (df ListDomainsFilter) IsEmpty() bool {
	return df.RoidGreaterThan == "" &&
		df.RoidLessThan == "" &&
		df.NameLike == "" &&
		df.NameEquals == "" &&
		df.TldEquals == "" &&
		df.ClidEquals == "" &&
		df.ExpiresBefore.IsZero() &&
		df.ExpiresAfter.IsZero() &&
		df.CreatedBefore.IsZero() &&
		df.CreatedAfter.IsZero() &&
		len(df.Statuses) == 0 &&
		df.Lifecycle == "" &&
		df.ContactID == "" &&
		df.Nameserver == "" &&
		!df.NoNameservers &&
		df.DNSSEC == "" &&
		df.RegistrationPhase == "" &&
		df.TransferredAfter.IsZero() &&
		df.FamilyEquals == "" &&
		!df.IDN
}

// DomainCount is how many domains a filter matches, as far as it was worth
// counting.
type DomainCount struct {
	Count int64
	// Capped: there are more than Count; counting stopped at
	// entities.DomainCountCap.
	Capped bool
	// Estimated: Count is the database's estimate of the whole table, not a
	// count of rows.
	Estimated bool
}
