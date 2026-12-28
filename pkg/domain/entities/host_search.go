package entities

import (
	"errors"
	"net/netip"
	"slices"
	"time"
)

// What the hosts list can be narrowed by, what a row of it holds, what is
// known about where a host is used, and the figures kept per host name
// (ADR 0034). The list and its count share one filter
// (queries.ListHostsFilter), so a value refused here is refused by both.

var (
	// ErrInvalidHostFilter: a filter, order or cursor of the hosts list, or
	// of the host names list, is not one the list takes.
	ErrInvalidHostFilter = errors.New("invalid host filter")
	// ErrHostSearchTimeout: the search ran longer than the list allows and
	// was stopped. Narrower filters make it finish.
	ErrHostSearchTimeout = errors.New("the host search took too long and was stopped; narrow the filters")
	// ErrHostNameNotCounted: no figures are kept for the host name. Either
	// no host has it, or the hosts that do were made since the last count.
	ErrHostNameNotCounted = errors.New("no figures are kept for this host name")
)

const (
	// HostCountCap is where counting stops: the hosts a filter matches, and
	// the domains that use one host. Past it the answer says there are
	// more, or gives an estimate, and does not read on.
	HostCountCap = 100_000
	// HostListLinkCap is where a row of the list stops counting the domains
	// that use its host. A page counts for every row, so the cap is far
	// lower than HostCountCap; the host's own usage counts further.
	HostListLinkCap = 1_000
	// HostSearchMinLength is the shortest text the list searches for.
	// Shorter text cannot use the search index, and would read every host.
	HostSearchMinLength = 3
)

// HostUsageFilter narrows the list by whether anything uses a host.
type HostUsageFilter string

const (
	// HostUsageUsed: a domain has the host as a nameserver, or an open
	// launch application of the host's registrar names it.
	HostUsageUsed HostUsageFilter = "used"
	// HostUsageUnused: nothing uses the host. It is what a registrar may
	// delete over EPP.
	HostUsageUnused HostUsageFilter = "unused"
)

// Valid says whether the list can be narrowed by u.
func (u HostUsageFilter) Valid() bool {
	return u == HostUsageUsed || u == HostUsageUnused
}

// HostFilterStatuses are the statuses the list can be narrowed by. Linked is
// not one of them: whether a host is used is worked out from the domains
// (see HostUsageFilter).
var HostFilterStatuses = []string{
	HostStatusOK,
	HostStatusPendingCreate,
	HostStatusPendingUpdate,
	HostStatusPendingTransfer,
	HostStatusPendingDelete,
	HostStatusClientDeleteProhibited,
	HostStatusClientUpdateProhibited,
	HostStatusServerDeleteProhibited,
	HostStatusServerUpdateProhibited,
}

// ValidHostFilterStatus says whether the list can be narrowed by status.
func ValidHostFilterStatus(status string) bool {
	return slices.Contains(HostFilterStatuses, status)
}

// HostListItem is a host as the list shows it: its name, whose it is, its
// addresses and how much uses it.
type HostListItem struct {
	RoID      RoidType     `json:"RoID"`
	Name      DomainName   `json:"Name"`
	Addresses []netip.Addr `json:"Addresses"`
	// ClID is the sponsoring registrar.
	ClID      ClIDType  `json:"ClID"`
	CreatedAt time.Time `json:"CrDate"`
	UpdatedAt time.Time `json:"UpDate"`
	// Domains is how many domains have the host as a nameserver, counted
	// as far as HostListLinkCap. When DomainsCapped, there are more.
	Domains       int64 `json:"Domains"`
	DomainsCapped bool  `json:"DomainsCapped"`
	// Used says a domain or an open launch application uses the host.
	Used bool `json:"Used"`
}

// HostUsage is where a host is used: how many domains have it as a
// nameserver, how many open launch applications name it, and how many host
// objects carry its name.
//
// The domain figures are read from at most HostCountCap domains. When
// Capped, more domains than that use the host: Domains is the cap and
// OtherRegistrarDomains describes the domains read, not all of them.
type HostUsage struct {
	RoID RoidType   `json:"RoID"`
	Name DomainName `json:"Name"`
	// ClID is the host's sponsoring registrar.
	ClID    ClIDType `json:"ClID"`
	Domains int64    `json:"Domains"`
	// OtherRegistrarDomains is how many of those domains are sponsored by
	// a registrar other than the host's.
	OtherRegistrarDomains int64 `json:"OtherRegistrarDomains"`
	Capped                bool  `json:"Capped"`
	// OpenApplications is how many launch applications not yet final name
	// the host (ADR 0024 §3).
	OpenApplications int64 `json:"OpenApplications"`
	// SameName is how many host objects carry this name, this one
	// included: one for each registrar that made it.
	SameName int64 `json:"SameName"`
}

// Used says whether anything uses the host.
func (u HostUsage) Used() bool {
	return u.Domains > 0 || u.OpenApplications > 0
}

// HostNameUsage is what is kept for one host name, whichever registrars
// hold a host object of that name: how many do, and how many domains use
// them together. It is counted by the refresh-host-names schedule, so it is
// as old as CountedAt says; the hosts themselves are the hosts list.
type HostNameUsage struct {
	Name DomainName `json:"Name"`
	// Hosts is how many host objects carry the name. A registrar has at
	// most one, so it is also how many registrars do.
	Hosts int64 `json:"Hosts"`
	// Domains is how many nameserver links those hosts have together. A
	// domain is linked to a name once, so it is how many domains use it.
	Domains int64 `json:"Domains"`
	// CountedAt is when the name was last counted. The stored time is when
	// its figures last changed; the service reports the last complete pass
	// when that is later.
	CountedAt time.Time `json:"CountedAt"`
}

// HostNameSort is an order of the host names list.
type HostNameSort string

const (
	// HostNameSortDomains: the names most domains use first.
	HostNameSortDomains HostNameSort = "domains"
	// HostNameSortHosts: the names most registrars hold first.
	HostNameSortHosts HostNameSort = "hosts"
)

// Valid says whether the host names list has the order s.
func (s HostNameSort) Valid() bool {
	return s == HostNameSortDomains || s == HostNameSortHosts
}

// HostNameCount is one pass of the count of host names: what it wrote and
// when it ran.
type HostNameCount struct {
	StartedAt   time.Time `json:"StartedAt"`
	CompletedAt time.Time `json:"CompletedAt"`
	// Names is how many host names the pass read.
	Names int64 `json:"Names"`
	// Changed is how many of them had figures that differ from those kept.
	Changed int64 `json:"Changed"`
	// Removed is how many kept names no host carries any more.
	Removed int64 `json:"Removed"`
}
