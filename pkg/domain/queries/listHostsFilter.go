package queries

import (
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ListHostsFilter narrows and orders the hosts list (ADR 0034). The list
// and its count take this one type, so they cannot disagree about what a
// filter matches. Every field set must hold (they are ANDed).
type ListHostsFilter struct {
	// RoidGreaterThan and RoidLessThan bound the ROID.
	RoidGreaterThan string
	RoidLessThan    string
	// Search keeps the hosts whose name contains this text, whatever its
	// case. It is at least entities.HostSearchMinLength characters.
	Search string `json:",omitempty"`
	// NameEquals keeps the hosts with exactly this name: one for each
	// registrar that made it.
	NameEquals string `json:",omitempty"`
	// ClidEquals keeps the hosts this registrar sponsors.
	ClidEquals string
	// Address keeps the hosts that have this IP address.
	Address string `json:",omitempty"`
	// Statuses keeps the hosts that carry every one of these statuses
	// (entities.HostFilterStatuses).
	Statuses []string `json:",omitempty"`
	// Usage keeps the hosts something uses, or those nothing does.
	Usage entities.HostUsageFilter `json:",omitempty"`
	// CreatedBefore and CreatedAfter bound the creation date.
	CreatedBefore time.Time
	CreatedAfter  time.Time

	// SortOrder is asc (the default, oldest ROID first) or desc. It orders
	// the list and is not a criterion: IsEmpty ignores it.
	SortOrder string `json:",omitempty"`
}

// Validate refuses a filter the list cannot take, with
// entities.ErrInvalidHostFilter.
func (f ListHostsFilter) Validate() error {
	if f.Search != "" && utf8.RuneCountInString(strings.TrimSpace(f.Search)) < entities.HostSearchMinLength {
		return fmt.Errorf("%w: search for at least %d characters", entities.ErrInvalidHostFilter, entities.HostSearchMinLength)
	}
	if f.Address != "" {
		if _, err := netip.ParseAddr(f.Address); err != nil {
			return fmt.Errorf("%w: %q is not an IP address", entities.ErrInvalidHostFilter, f.Address)
		}
	}
	for _, status := range f.Statuses {
		if !entities.ValidHostFilterStatus(status) {
			return fmt.Errorf("%w: %q is not a host status the list is narrowed by", entities.ErrInvalidHostFilter, status)
		}
	}
	if f.Usage != "" && !f.Usage.Valid() {
		return fmt.Errorf("%w: usage is %q or %q", entities.ErrInvalidHostFilter, entities.HostUsageUsed, entities.HostUsageUnused)
	}
	if f.SortOrder != "" && f.SortOrder != "asc" && f.SortOrder != "desc" {
		return fmt.Errorf("%w: sort order is asc or desc", entities.ErrInvalidHostFilter)
	}
	return nil
}

// Descending says whether the list runs from the newest ROID down.
func (f ListHostsFilter) Descending() bool {
	return f.SortOrder == "desc"
}

// HostName is the name NameEquals asks for as a host's is stored: lower
// case, without the root's dot.
func (f ListHostsFilter) HostName() string {
	return NormalizeHostName(f.NameEquals)
}

// NormalizeHostName is a host name as it is stored: lower case, without the
// root's dot.
func NormalizeHostName(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
}

// ToQueryParams converts the Filter to a query string that can be appended to the URL
func (f ListHostsFilter) ToQueryParams() string {
	var queryParams string
	add := func(set bool, key, value string) {
		if set {
			queryParams += "&" + key + "=" + url.QueryEscape(value)
		}
	}
	add(f.RoidGreaterThan != "", "roid_greater_than", f.RoidGreaterThan)
	add(f.RoidLessThan != "", "roid_less_than", f.RoidLessThan)
	add(f.Search != "", "q", f.Search)
	add(f.NameEquals != "", "name_equals", f.NameEquals)
	add(f.ClidEquals != "", "clid_equals", f.ClidEquals)
	add(f.Address != "", "address", f.Address)
	add(len(f.Statuses) > 0, "status", strings.Join(f.Statuses, ","))
	add(f.Usage != "", "usage", string(f.Usage))
	add(!f.CreatedAfter.IsZero(), "created_after", f.CreatedAfter.Format(time.RFC3339))
	add(!f.CreatedBefore.IsZero(), "created_before", f.CreatedBefore.Format(time.RFC3339))
	add(f.SortOrder != "", "sort_order", f.SortOrder)
	return queryParams
}

// IsEmpty returns true if no criterion is set. The order is not one.
func (f ListHostsFilter) IsEmpty() bool {
	return f.RoidGreaterThan == "" &&
		f.RoidLessThan == "" &&
		f.Search == "" &&
		f.NameEquals == "" &&
		f.ClidEquals == "" &&
		f.Address == "" &&
		len(f.Statuses) == 0 &&
		f.Usage == "" &&
		f.CreatedBefore.IsZero() &&
		f.CreatedAfter.IsZero()
}

// Describe says in words what the filter narrows the list to and how it is
// ordered, a phrase per criterion. It is what an export is marked with
// (ADR 0031); empty for the whole list in its default order.
func (f ListHostsFilter) Describe() []string {
	var out []string
	add := func(set bool, format string, args ...any) {
		if set {
			out = append(out, fmt.Sprintf(format, args...))
		}
	}
	add(f.Search != "", "Name contains %s", f.Search)
	add(f.NameEquals != "", "Name %s", f.HostName())
	add(f.ClidEquals != "", "Registrar %s", f.ClidEquals)
	add(f.Address != "", "Address %s", f.Address)
	add(len(f.Statuses) > 0, "Status %s", strings.Join(f.Statuses, ", "))
	add(f.Usage == entities.HostUsageUsed, "In use")
	add(f.Usage == entities.HostUsageUnused, "Unused")
	add(!f.CreatedAfter.IsZero(), "Created after %s", f.CreatedAfter.UTC().Format(time.RFC3339))
	add(!f.CreatedBefore.IsZero(), "Created before %s", f.CreatedBefore.UTC().Format(time.RFC3339))
	add(f.RoidGreaterThan != "", "RoID above %s", f.RoidGreaterThan)
	add(f.RoidLessThan != "", "RoID below %s", f.RoidLessThan)
	add(f.Descending(), "Newest first")
	return out
}

// HostCount is how many hosts a filter matches, as far as it was worth
// counting.
type HostCount struct {
	Count int64
	// Capped: there are more than Count; counting stopped at
	// entities.HostCountCap and the database had no better figure.
	Capped bool
	// Estimated: more than entities.HostCountCap match, and Count is the
	// database's estimate of how many, not a count of rows.
	Estimated bool
}

// ListHostNamesFilter narrows and orders the host names list (ADR 0034):
// the names hosts carry, each with how many registrars hold one and how
// many domains use them.
type ListHostNamesFilter struct {
	// Search keeps the names that contain this text, whatever its case. It
	// is at least entities.HostSearchMinLength characters.
	Search string `json:",omitempty"`
	// Shared keeps the names more than one registrar holds a host of.
	Shared bool `json:",omitempty"`
	// Usage keeps the names some domain uses, or those none does.
	Usage entities.HostUsageFilter `json:",omitempty"`
	// SortBy is the figure the list runs down from:
	// entities.HostNameSortDomains (the default) or HostNameSortHosts.
	SortBy entities.HostNameSort `json:",omitempty"`
}

// Validate refuses a filter the list cannot take, with
// entities.ErrInvalidHostFilter.
func (f ListHostNamesFilter) Validate() error {
	if f.Search != "" && utf8.RuneCountInString(strings.TrimSpace(f.Search)) < entities.HostSearchMinLength {
		return fmt.Errorf("%w: search for at least %d characters", entities.ErrInvalidHostFilter, entities.HostSearchMinLength)
	}
	if f.Usage != "" && !f.Usage.Valid() {
		return fmt.Errorf("%w: usage is %q or %q", entities.ErrInvalidHostFilter, entities.HostUsageUsed, entities.HostUsageUnused)
	}
	if f.SortBy != "" && !f.SortBy.Valid() {
		return fmt.Errorf("%w: sort by %q or %q", entities.ErrInvalidHostFilter, entities.HostNameSortDomains, entities.HostNameSortHosts)
	}
	return nil
}

// Sort is the order the list is in: SortBy, or by domains when unset.
func (f ListHostNamesFilter) Sort() entities.HostNameSort {
	if f.SortBy == "" {
		return entities.HostNameSortDomains
	}
	return f.SortBy
}

// ToQueryParams converts the Filter to a query string that can be appended to the URL
func (f ListHostNamesFilter) ToQueryParams() string {
	var queryParams string
	add := func(set bool, key, value string) {
		if set {
			queryParams += "&" + key + "=" + url.QueryEscape(value)
		}
	}
	add(f.Search != "", "q", f.Search)
	add(f.Shared, "shared", "true")
	add(f.Usage != "", "usage", string(f.Usage))
	add(f.SortBy != "", "sort_by", string(f.SortBy))
	return queryParams
}

// HostNameBatch is what one call of the count of host names did: the range
// of names it counted and where the next call starts.
type HostNameBatch struct {
	// Next is the last name counted; the next call counts the names after
	// it. Empty when the range held no name.
	Next string
	// Done says the range reached the end of the hosts.
	Done bool
	// Names is how many names the range held, Changed how many of them
	// had figures that differ from those kept, Removed how many kept names
	// of the range no host carries any more.
	Names   int64
	Changed int64
	Removed int64
}

// HostNamePage is one page of the host names list.
type HostNamePage struct {
	Names []*entities.HostNameUsage
	// Cursor is where the next page starts; empty on the last.
	Cursor string
	// Counted is the last complete pass of the count the figures come
	// from; nil when none has finished.
	Counted *entities.HostNameCount
}

// HostNameProgress is how far a pass of the count of host names has come:
// the last name counted and the figures so far. A pass that stopped goes on
// from it.
type HostNameProgress struct {
	After string
	Count entities.HostNameCount
}
