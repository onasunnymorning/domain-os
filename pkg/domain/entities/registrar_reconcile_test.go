package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReconcileRegistrar(t *testing.T) {
	entry := IANARegistrar{GurID: 292, Name: "MarkMonitor  Inc.", Status: IANARegistrarStatusAccredited}
	for _, tc := range []struct {
		name       string
		rarName    string
		ianaStatus IANARegistrarStatus
		entry      IANARegistrar
		want       RegistrarReconciliation
	}{
		{"in step", "MarkMonitor Inc.", IANARegistrarStatusAccredited, entry, RegistrarReconciliation{}},
		{"the second holder of a name keeps its suffix", "MarkMonitor Inc. (IANA 292)", IANARegistrarStatusAccredited, entry, RegistrarReconciliation{}},
		{"a renamed registrar is a proposal", "Mark Monitor", IANARegistrarStatusAccredited, entry, RegistrarReconciliation{ProposedName: "MarkMonitor Inc."}},
		{"a new termination", "MarkMonitor Inc.", IANARegistrarStatusAccredited,
			IANARegistrar{GurID: 292, Name: "MarkMonitor Inc.", Status: IANARegistrarStatusTerminated},
			RegistrarReconciliation{IANAStatus: IANARegistrarStatusTerminated, Terminated: true}},
		{"a termination already recorded opens nothing", "MarkMonitor Inc.", IANARegistrarStatusTerminated,
			IANARegistrar{GurID: 292, Name: "MarkMonitor Inc.", Status: IANARegistrarStatusTerminated},
			RegistrarReconciliation{}},
		{"reinstated", "MarkMonitor Inc.", IANARegistrarStatusTerminated, entry,
			RegistrarReconciliation{IANAStatus: IANARegistrarStatusAccredited}},
		{"an entry with no status or name says nothing", "MarkMonitor Inc.", IANARegistrarStatusAccredited,
			IANARegistrar{GurID: 292}, RegistrarReconciliation{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ReconcileRegistrar(tc.rarName, tc.ianaStatus, tc.entry)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.want != RegistrarReconciliation{}, got.Changed())
		})
	}
}

func TestNewRegistrarTerminationCase(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	c, err := NewRegistrarTerminationCase("381-gone", 381, "Gone Registrar LLC", []TerminationCaseTLDCount{
		{TLD: "example", Domains: 120}, {TLD: "empty", Domains: 0}, {TLD: "shop", Domains: 3}, {Domains: 9},
	}, now)
	require.NoError(t, err)
	assert.Equal(t, []TerminationCaseTLDCount{{TLD: "example", Domains: 120}, {TLD: "shop", Domains: 3}}, c.Domains)
	assert.Equal(t, int64(123), c.TotalDomains())
	assert.True(t, c.IsOpen())
	assert.Equal(t, time.UTC, c.OpenedAt.Location())

	_, err = NewRegistrarTerminationCase("", 381, "Gone", nil, now)
	assert.ErrorIs(t, err, ErrInvalidTerminationCase)
}
