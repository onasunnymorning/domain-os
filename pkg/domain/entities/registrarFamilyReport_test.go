package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewRegistrarFamilyReport(t *testing.T) {
	families := []*RegistrarFamily{
		{Name: "acme", DisplayName: "Acme Group", Members: []ClIDType{"rar-a", "rar-b", "rar-c"}},
		{Name: "big", Members: []ClIDType{"rar-d"}},
		{Name: "empty", Members: []ClIDType{"rar-e"}},
	}
	rep := NewRegistrarFamilyReport(RegistrarFamilyReportFilter{TLD: "example"}, families, []RegistrarFamilyDomainCount{
		{Family: "acme", Registrars: 2, Domains: 30},
		{Family: "big", Registrars: 1, Domains: 50},
		{Family: "", Registrars: 4, Domains: 15},
		{Family: "deleted-meanwhile", Registrars: 1, Domains: 5},
	})

	assert.Equal(t, "example", rep.Filter.TLD)
	assert.Equal(t, int64(100), rep.Domains)
	assert.Equal(t, []RegistrarFamilyReportRow{
		{Family: "big", Members: 1, ActiveRegistrars: 1, Domains: 50, Share: 0.5},
		{Family: "acme", DisplayName: "Acme Group", Members: 3, ActiveRegistrars: 2, Domains: 30, Share: 0.3},
		{Family: "empty", Members: 1},
	}, rep.Families, "the largest first; a family with no domains is listed")
	assert.Equal(t, RegistrarFamilyReportRow{ActiveRegistrars: 5, Domains: 20, Share: 0.2}, rep.Unaffiliated, "with the family that is gone")

	// No domains at all: shares are 0, not NaN.
	none := NewRegistrarFamilyReport(RegistrarFamilyReportFilter{}, families, nil)
	assert.Zero(t, none.Domains)
	assert.Len(t, none.Families, 3)
	assert.Equal(t, "acme", none.Families[0].Family, "by name when the domains are equal")
	assert.Zero(t, none.Families[0].Share)
	assert.Zero(t, none.Unaffiliated.Share)
}
