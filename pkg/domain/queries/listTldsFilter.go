package queries

import "net/url"

// ListTldsFilter is the struct that contains the filter for the list tld query
type ListTldsFilter struct {
	// NameLike does a like search on the Name
	NameLike string
	// TypeEquals does an equals search on the Type
	TypeEquals string
	// RyIDEquals does an equals search on the RyID
	RyIDEquals string
	// WithoutCounts leaves each TLD's domain and registrar counts out (they
	// are then 0): for a caller that only needs the TLDs, such as a
	// selector, so that listing them does not count every domain.
	WithoutCounts bool
}

// ToQueryParams converts the Filter to a query string that can be appended
// to a URL that already has parameters: each one set is "&name=value",
// escaped, under the name the list endpoint reads it by.
func (f ListTldsFilter) ToQueryParams() string {
	queryString := ""
	if f.NameLike != "" {
		queryString += "&name_like=" + url.QueryEscape(f.NameLike)
	}
	if f.TypeEquals != "" {
		queryString += "&type_equals=" + url.QueryEscape(f.TypeEquals)
	}
	if f.RyIDEquals != "" {
		queryString += "&ryid_equals=" + url.QueryEscape(f.RyIDEquals)
	}
	if f.WithoutCounts {
		queryString += "&counts=false"
	}
	return queryString
}
