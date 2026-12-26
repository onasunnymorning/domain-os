package queries

import (
	"fmt"
	"net/url"
)

// ListRegistrarsFilter is a filter for the ListRegistrars query
type ListRegistrarsFilter struct {
	ClidLike         string
	NameLike         string
	NickNameLike     string
	GuridEquals      int
	EmailLike        string
	StatusEquals     string
	IANAStatusEquals string
	// ConnectionEquals keeps the registrars in one connection state
	// (ADR 0028): provisioned, onboarding or connected.
	ConnectionEquals string
	AutorenewEquals  string
	TLD              string
	// FamilyEquals keeps the members of the named registrar family.
	FamilyEquals string
	// NoFamily keeps the registrars that are in no family. With
	// FamilyEquals it matches nothing.
	NoFamily  bool
	SortBy    string
	SortOrder string
}

// ToQueryParams converts the Filter to a query string that can be appended to the URL
func (f ListRegistrarsFilter) ToQueryParams() string {
	queryString := ""
	if f.ClidLike != "" {
		queryString += "&clid_like=" + f.ClidLike
	}
	if f.NameLike != "" {
		queryString += "&name_like=" + f.NameLike
	}
	if f.NickNameLike != "" {
		queryString += "&nick_name_like=" + f.NickNameLike
	}
	if f.GuridEquals != 0 {
		queryString += fmt.Sprintf("&gur_id_equals=%d", f.GuridEquals)
	}
	if f.EmailLike != "" {
		queryString += "&email_like=" + f.EmailLike
	}
	if f.StatusEquals != "" {
		queryString += "&status_equals=" + f.StatusEquals
	}
	if f.IANAStatusEquals != "" {
		queryString += "&iana_status_equals=" + f.IANAStatusEquals
	}
	if f.ConnectionEquals != "" {
		queryString += "&connection_equals=" + f.ConnectionEquals
	}
	if f.AutorenewEquals != "" {
		queryString += "&autorenew_equals=" + f.AutorenewEquals
	}
	if f.TLD != "" {
		queryString += "&tld=" + f.TLD
	}
	if f.FamilyEquals != "" {
		queryString += "&family_equals=" + url.QueryEscape(f.FamilyEquals)
	}
	if f.NoFamily {
		queryString += "&no_family=true"
	}
	if f.SortBy != "" {
		queryString += "&sort_by=" + f.SortBy
	}
	if f.SortOrder != "" {
		queryString += "&sort_order=" + f.SortOrder
	}
	return queryString
}

// Describe says in words what the filter narrows the list to and how it is
// ordered, a phrase per criterion. It is what an export is marked with
// (ADR 0031); empty for the whole list in its default order.
func (f ListRegistrarsFilter) Describe() []string {
	var out []string
	add := func(set bool, format string, args ...any) {
		if set {
			out = append(out, fmt.Sprintf(format, args...))
		}
	}
	add(f.ClidLike != "", "Client ID contains %s", f.ClidLike)
	add(f.NameLike != "", "Name contains %s", f.NameLike)
	add(f.NickNameLike != "", "Nickname contains %s", f.NickNameLike)
	add(f.GuridEquals != 0, "IANA ID %d", f.GuridEquals)
	add(f.EmailLike != "", "Email contains %s", f.EmailLike)
	add(f.StatusEquals != "", "Status %s", f.StatusEquals)
	add(f.IANAStatusEquals != "", "IANA status %s", f.IANAStatusEquals)
	add(f.ConnectionEquals != "", "Connection %s", f.ConnectionEquals)
	add(f.AutorenewEquals != "", "Auto-renew %s", f.AutorenewEquals)
	add(f.TLD != "", "TLD %s", f.TLD)
	add(f.FamilyEquals != "", "Family %s", f.FamilyEquals)
	add(f.NoFamily, "In no family")
	// The order as the list applies it: by domains, descending unless
	// ascending is asked for. Any other order asked for is not one the list
	// has, and its rows are in the usual order, by client ID.
	if f.SortBy == "domain_count" {
		direction := "descending"
		if f.SortOrder == "asc" {
			direction = "ascending"
		}
		add(true, "Sorted by domains, %s", direction)
	}
	return out
}
