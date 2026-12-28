package queries

import (
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ListContactsFilter narrows and orders the contacts list. The list and its
// count take this one type, so they cannot disagree about what a filter
// matches. Every field set must hold (they are ANDed).
type ListContactsFilter struct {
	// RoidGreaterThan and RoidLessThan bound the ROID.
	RoidGreaterThan string
	RoidLessThan    string
	// Search keeps the contacts whose ID, email, name or organisation
	// contains this text, whatever its case. It is at least
	// entities.ContactSearchMinLength characters.
	Search string `json:",omitempty"`
	// IDEquals keeps the contact with exactly this ID.
	IDEquals string `json:",omitempty"`
	// ClidEquals keeps the contacts this registrar sponsors.
	ClidEquals string
	// CountryEquals keeps the contacts with an address in this country
	// (ISO 3166-1 alpha-2).
	CountryEquals string `json:",omitempty"`
	// Statuses keeps the contacts that carry every one of these statuses
	// (entities.ContactFilterStatuses).
	Statuses []string `json:",omitempty"`
	// Usage keeps the contacts something uses, or those nothing does.
	Usage entities.ContactUsageFilter `json:",omitempty"`
	// CreatedBefore and CreatedAfter bound the creation date.
	CreatedBefore time.Time
	CreatedAfter  time.Time

	// SortOrder is asc (the default, oldest ROID first) or desc. It orders
	// the list and is not a criterion: IsEmpty ignores it.
	SortOrder string `json:",omitempty"`
}

// Validate refuses a filter the list cannot take, with
// entities.ErrInvalidContactFilter.
func (f ListContactsFilter) Validate() error {
	if f.Search != "" && utf8.RuneCountInString(strings.TrimSpace(f.Search)) < entities.ContactSearchMinLength {
		return fmt.Errorf("%w: search for at least %d characters", entities.ErrInvalidContactFilter, entities.ContactSearchMinLength)
	}
	if f.CountryEquals != "" {
		if _, err := entities.NewCCType(f.CountryEquals); err != nil {
			return fmt.Errorf("%w: %q is not a country code", entities.ErrInvalidContactFilter, f.CountryEquals)
		}
	}
	for _, status := range f.Statuses {
		if !entities.ValidContactFilterStatus(status) {
			return fmt.Errorf("%w: %q is not a contact status the list is narrowed by", entities.ErrInvalidContactFilter, status)
		}
	}
	if f.Usage != "" && !f.Usage.Valid() {
		return fmt.Errorf("%w: usage is %q or %q", entities.ErrInvalidContactFilter, entities.ContactUsageUsed, entities.ContactUsageUnused)
	}
	if f.SortOrder != "" && f.SortOrder != "asc" && f.SortOrder != "desc" {
		return fmt.Errorf("%w: sort order is asc or desc", entities.ErrInvalidContactFilter)
	}
	return nil
}

// Descending says whether the list runs from the newest ROID down.
func (f ListContactsFilter) Descending() bool {
	return f.SortOrder == "desc"
}

// ToQueryParams converts the Filter to a query string that can be appended to the URL
func (f ListContactsFilter) ToQueryParams() string {
	var queryParams string
	add := func(set bool, key, value string) {
		if set {
			queryParams += "&" + key + "=" + url.QueryEscape(value)
		}
	}
	add(f.RoidGreaterThan != "", "roid_greater_than", f.RoidGreaterThan)
	add(f.RoidLessThan != "", "roid_less_than", f.RoidLessThan)
	add(f.Search != "", "q", f.Search)
	add(f.IDEquals != "", "id_equals", f.IDEquals)
	add(f.ClidEquals != "", "clid_equals", f.ClidEquals)
	add(f.CountryEquals != "", "country_equals", f.CountryEquals)
	add(len(f.Statuses) > 0, "status", strings.Join(f.Statuses, ","))
	add(f.Usage != "", "usage", string(f.Usage))
	add(!f.CreatedAfter.IsZero(), "created_after", f.CreatedAfter.Format(time.RFC3339))
	add(!f.CreatedBefore.IsZero(), "created_before", f.CreatedBefore.Format(time.RFC3339))
	add(f.SortOrder != "", "sort_order", f.SortOrder)
	return queryParams
}

// IsEmpty returns true if no criterion is set. The order is not one.
func (f ListContactsFilter) IsEmpty() bool {
	return f.RoidGreaterThan == "" &&
		f.RoidLessThan == "" &&
		f.Search == "" &&
		f.IDEquals == "" &&
		f.ClidEquals == "" &&
		f.CountryEquals == "" &&
		len(f.Statuses) == 0 &&
		f.Usage == "" &&
		f.CreatedBefore.IsZero() &&
		f.CreatedAfter.IsZero()
}

// Describe says in words what the filter narrows the list to and how it is
// ordered, a phrase per criterion. It is what an export is marked with
// (ADR 0031); empty for the whole list in its default order.
func (f ListContactsFilter) Describe() []string {
	var out []string
	add := func(set bool, format string, args ...any) {
		if set {
			out = append(out, fmt.Sprintf(format, args...))
		}
	}
	add(f.Search != "", "ID, email, name or organisation contains %s", f.Search)
	add(f.IDEquals != "", "ID %s", f.IDEquals)
	add(f.ClidEquals != "", "Registrar %s", f.ClidEquals)
	add(f.CountryEquals != "", "Country %s", strings.ToUpper(f.CountryEquals))
	add(len(f.Statuses) > 0, "Status %s", strings.Join(f.Statuses, ", "))
	add(f.Usage == entities.ContactUsageUsed, "In use")
	add(f.Usage == entities.ContactUsageUnused, "Unused")
	add(!f.CreatedAfter.IsZero(), "Created after %s", f.CreatedAfter.UTC().Format(time.RFC3339))
	add(!f.CreatedBefore.IsZero(), "Created before %s", f.CreatedBefore.UTC().Format(time.RFC3339))
	add(f.RoidGreaterThan != "", "RoID above %s", f.RoidGreaterThan)
	add(f.RoidLessThan != "", "RoID below %s", f.RoidLessThan)
	add(f.Descending(), "Newest first")
	return out
}

// ContactCount is how many contacts a filter matches, as far as it was
// worth counting.
type ContactCount struct {
	Count int64
	// Capped: there are more than Count; counting stopped at
	// entities.ContactCountCap and the database had no better figure.
	Capped bool
	// Estimated: more than entities.ContactCountCap match, and Count is
	// the database's estimate of how many, not a count of rows.
	Estimated bool
}
