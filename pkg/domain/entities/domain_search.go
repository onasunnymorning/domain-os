package entities

import (
	"errors"
	"slices"
)

// What the domains list can be narrowed by and ordered on, beyond the plain
// column filters. The list, its count and its export share one filter
// (queries.ListDomainsFilter), so a value refused here is refused by all
// three.

var (
	// ErrInvalidDomainFilter: a filter, sort or cursor of the domains list
	// is not one the list takes.
	ErrInvalidDomainFilter = errors.New("invalid domain filter")
	// ErrDomainSearchTimeout: the search ran longer than the list allows
	// and was stopped. Narrower filters make it finish.
	ErrDomainSearchTimeout = errors.New("the domain search took too long and was stopped; narrow the filters")
)

// DomainLifecycle names a stage of a domain's life the list can be narrowed
// to. Stages are decided against the clock when the list is read.
type DomainLifecycle string

const (
	// DomainLifecycleExpired: past its expiry date and not being deleted.
	DomainLifecycleExpired DomainLifecycle = "expired"
	// DomainLifecycleAddGrace: inside the add grace period.
	DomainLifecycleAddGrace DomainLifecycle = "add_grace"
	// DomainLifecycleRenewGrace: inside the renew grace period.
	DomainLifecycleRenewGrace DomainLifecycle = "renew_grace"
	// DomainLifecycleAutoRenewGrace: inside the auto-renew grace period.
	DomainLifecycleAutoRenewGrace DomainLifecycle = "auto_renew_grace"
	// DomainLifecycleTransferGrace: inside the transfer grace period.
	DomainLifecycleTransferGrace DomainLifecycle = "transfer_grace"
	// DomainLifecycleRedemption: deleted and still restorable.
	DomainLifecycleRedemption DomainLifecycle = "redemption"
	// DomainLifecyclePendingPurge: deleted, no longer restorable, not yet purged.
	DomainLifecyclePendingPurge DomainLifecycle = "pending_purge"
	// DomainLifecyclePendingRestore: a restore was requested and its report is awaited.
	DomainLifecyclePendingRestore DomainLifecycle = "pending_restore"
)

// DomainLifecycles are the stages the list can be narrowed to.
var DomainLifecycles = []DomainLifecycle{
	DomainLifecycleExpired, DomainLifecycleAddGrace, DomainLifecycleRenewGrace, DomainLifecycleAutoRenewGrace,
	DomainLifecycleTransferGrace, DomainLifecycleRedemption, DomainLifecyclePendingPurge, DomainLifecyclePendingRestore,
}

// Valid reports whether l is a stage the list knows.
func (l DomainLifecycle) Valid() bool { return slices.Contains(DomainLifecycles, l) }

// DomainSort is what the domains list is ordered on. The ROID is the
// default, and the tie-break of every other order.
type DomainSort string

const (
	DomainSortRoID    DomainSort = "roid"
	DomainSortName    DomainSort = "name"
	DomainSortExpiry  DomainSort = "expiry"
	DomainSortCreated DomainSort = "created"
)

// DomainSorts are the orders the list takes.
var DomainSorts = []DomainSort{DomainSortRoID, DomainSortName, DomainSortExpiry, DomainSortCreated}

// Valid reports whether s is an order the list knows.
func (s DomainSort) Valid() bool { return slices.Contains(DomainSorts, s) }

const (
	// DomainDNSSECSigned keeps domains with at least one DS record,
	// DomainDNSSECUnsigned those with none.
	DomainDNSSECSigned   = "signed"
	DomainDNSSECUnsigned = "unsigned"

	// DomainCountCap is where counting the domains a filter matches stops:
	// past it the count says "more than this" instead of reading on.
	DomainCountCap = 100_000
)
