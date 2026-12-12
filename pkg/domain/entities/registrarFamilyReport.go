package entities

import (
	"cmp"
	"slices"
	"time"
)

// RegistrarFamilyReportFilter narrows the domains a family report counts.
// The zero filter counts every domain.
type RegistrarFamilyReportFilter struct {
	// TLD counts only the domains of this TLD.
	TLD string `json:"tld,omitempty"`
	// CreatedAfter and CreatedBefore count only the domains created in
	// (CreatedAfter, CreatedBefore); a zero time leaves that side open.
	CreatedAfter  time.Time `json:"created_after,omitzero"`
	CreatedBefore time.Time `json:"created_before,omitzero"`
}

// RegistrarFamilyDomainCount is the domains the registrars of one family
// sponsor, as a repository counts them. Family is empty for the registrars
// that are in no family.
type RegistrarFamilyDomainCount struct {
	Family string
	// Registrars is how many of its registrars sponsor at least one of
	// the domains counted.
	Registrars int64
	Domains    int64
}

// RegistrarFamilyReport is the domains under management by registrar family
// (ADR 0025): how concentrated the registrars are.
type RegistrarFamilyReport struct {
	Filter RegistrarFamilyReportFilter `json:"filter"`
	// Domains is every domain counted, the families' and the rest.
	Domains int64 `json:"domains"`
	// Families has every family, the largest first; one with no domains
	// is listed with none.
	Families []RegistrarFamilyReportRow `json:"families"`
	// Unaffiliated is the registrars that are in no family, together.
	Unaffiliated RegistrarFamilyReportRow `json:"unaffiliated"`
}

// RegistrarFamilyReportRow is one family's line of the report.
type RegistrarFamilyReportRow struct {
	// Family and DisplayName are empty on the unaffiliated row.
	Family      string `json:"family,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	// Members is how many registrars the family has; absent on the
	// unaffiliated row, where only those with domains are known.
	Members int `json:"members,omitempty"`
	// ActiveRegistrars is how many of them sponsor at least one of the
	// domains counted.
	ActiveRegistrars int64 `json:"active_registrars"`
	Domains          int64 `json:"domains"`
	// Share is Domains as a fraction of the report's, 0 to 1.
	Share float64 `json:"share"`
}

// NewRegistrarFamilyReport builds the report from the families and the
// counts by family. A count for a family that is not in families (deleted
// between the two reads) is counted as unaffiliated, which is what its
// registrars now are.
func NewRegistrarFamilyReport(filter RegistrarFamilyReportFilter, families []*RegistrarFamily, counts []RegistrarFamilyDomainCount) *RegistrarFamilyReport {
	rep := &RegistrarFamilyReport{Filter: filter, Families: make([]RegistrarFamilyReportRow, len(families))}
	row := map[string]*RegistrarFamilyReportRow{}
	for i, f := range families {
		rep.Families[i] = RegistrarFamilyReportRow{Family: f.Name, DisplayName: f.DisplayName, Members: len(f.Members)}
		row[f.Name] = &rep.Families[i]
	}
	for _, c := range counts {
		rep.Domains += c.Domains
		r, ok := row[c.Family]
		if !ok || c.Family == "" {
			r = &rep.Unaffiliated
		}
		r.ActiveRegistrars += c.Registrars
		r.Domains += c.Domains
	}
	share := func(r *RegistrarFamilyReportRow) {
		if rep.Domains > 0 {
			r.Share = float64(r.Domains) / float64(rep.Domains)
		}
	}
	for i := range rep.Families {
		share(&rep.Families[i])
	}
	share(&rep.Unaffiliated)
	slices.SortFunc(rep.Families, func(a, b RegistrarFamilyReportRow) int {
		return cmp.Or(cmp.Compare(b.Domains, a.Domains), cmp.Compare(a.Family, b.Family))
	})
	return rep
}
