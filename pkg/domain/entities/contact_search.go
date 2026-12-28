package entities

import (
	"errors"
	"slices"
	"time"
)

// What the contacts list can be narrowed by, what a row of it holds, and
// what is known about where a contact is used (ADR 0033). The list and its
// count share one filter (queries.ListContactsFilter), so a value refused
// here is refused by both.

var (
	// ErrInvalidContactFilter: a filter, order or cursor of the contacts
	// list is not one the list takes.
	ErrInvalidContactFilter = errors.New("invalid contact filter")
	// ErrContactSearchTimeout: the search ran longer than the list allows
	// and was stopped. Narrower filters make it finish.
	ErrContactSearchTimeout = errors.New("the contact search took too long and was stopped; narrow the filters")
)

const (
	// ContactCountCap is where counting stops: the contacts a filter
	// matches, and the domains that use one contact. Past it the answer
	// says there are more, or gives an estimate, and does not read on.
	ContactCountCap = 100_000
	// ContactSearchMinLength is the shortest text the list searches for.
	// Shorter text cannot use the search index, and would read every
	// contact.
	ContactSearchMinLength = 3
)

// ContactUsageFilter narrows the list by whether anything uses a contact.
type ContactUsageFilter string

const (
	// ContactUsageUsed: a domain names the contact in some role, or an
	// open launch application does.
	ContactUsageUsed ContactUsageFilter = "used"
	// ContactUsageUnused: nothing names the contact. It is what a
	// registrar may delete over EPP.
	ContactUsageUnused ContactUsageFilter = "unused"
)

// Valid says whether the list can be narrowed by u.
func (u ContactUsageFilter) Valid() bool {
	return u == ContactUsageUsed || u == ContactUsageUnused
}

// ContactFilterStatuses are the statuses the list can be narrowed by. Linked
// is not one of them: it is not stored but worked out from the domains (see
// ContactUsageFilter).
var ContactFilterStatuses = []ContactStatusType{
	ContactStatusOK,
	ContactStatusPendingCreate,
	ContactStatusPendingUpdate,
	ContactStatusPendingTransfer,
	ContactStatusPendingDelete,
	ContactStatusClientDeleteProhibited,
	ContactStatusClientUpdateProhibited,
	ContactStatusClientTransferProhibited,
	ContactStatusServerDeleteProhibited,
	ContactStatusServerUpdateProhibited,
	ContactStatusServerTransferProhibited,
}

// ValidContactFilterStatus says whether the list can be narrowed by status.
func ValidContactFilterStatus(status string) bool {
	return slices.Contains(ContactFilterStatuses, ContactStatusType(status))
}

// ContactListItem is a contact as the list shows it: enough to recognise it
// and say whose it is. It leaves out the authorisation code and the rest of
// the postal detail, which the contact itself carries.
type ContactListItem struct {
	ID   ClIDType `json:"ID"`
	RoID RoidType `json:"RoID"`
	// Name and Org are the internationalised form's, or the localised
	// form's where there is no internationalised one.
	Name  string `json:"Name"`
	Org   string `json:"Org"`
	Email string `json:"Email"`
	// CC is the country code, taken the same way as Name.
	CC string `json:"CC"`
	// ClID is the sponsoring registrar.
	ClID      ClIDType  `json:"ClID"`
	CreatedAt time.Time `json:"CrDate"`
	UpdatedAt time.Time `json:"UpDate"`
	// Used says a domain or an open launch application names the contact.
	Used bool `json:"Used"`
}

// ContactUsage is where a contact is used: how many domains name it, by
// role, and how many open launch applications do.
//
// The domain figures are read from at most ContactCountCap domains. When
// Capped, more domains than that name the contact: Domains is the cap and
// the figures per role and OtherRegistrarDomains describe the domains read,
// not all of them.
type ContactUsage struct {
	ContactID ClIDType `json:"ContactID"`
	// ClID is the contact's sponsoring registrar.
	ClID ClIDType `json:"ClID"`
	// Domains is how many domains name the contact in any role. A domain
	// that names it in two roles counts once here and once in each role.
	Domains    int64 `json:"Domains"`
	Registrant int64 `json:"Registrant"`
	Admin      int64 `json:"Admin"`
	Tech       int64 `json:"Tech"`
	Billing    int64 `json:"Billing"`
	// OtherRegistrarDomains is how many of those domains are sponsored by
	// a registrar other than the contact's.
	OtherRegistrarDomains int64 `json:"OtherRegistrarDomains"`
	Capped                bool  `json:"Capped"`
	// OpenApplications is how many launch applications not yet final name
	// the contact (ADR 0024 §3).
	OpenApplications int64 `json:"OpenApplications"`
}

// Used says whether anything names the contact.
func (u ContactUsage) Used() bool {
	return u.Domains > 0 || u.OpenApplications > 0
}
