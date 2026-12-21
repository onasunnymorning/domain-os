package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIANARegistrarProvision(t *testing.T) {
	for _, tc := range []struct {
		name   string
		entry  IANARegistrar
		clid   ClIDType
		status RegistrarStatus
	}{
		{"an accredited registrar may transact once connected", IANARegistrar{GurID: 292, Name: "MarkMonitor Inc.", Status: IANARegistrarStatusAccredited}, "292-markmonitor", RegistrarStatusOK},
		{"a terminated one is a sponsor that may not", IANARegistrar{GurID: 381, Name: "Gone Registrar, LLC", Status: IANARegistrarStatusTerminated}, "381-gone-registr", RegistrarStatusTerminated},
		{"an unknown status is read-only", IANARegistrar{GurID: 4000, Name: "Somebody", Status: IANARegistrarStatusUnknown}, "4000-somebody", RegistrarStatusReadonly},
		{"a reserved ID this platform keeps an account for", IANARegistrar{GurID: 9997, Name: "Reserved for ICANN's Registry SLA Monitoring System transactions reporting", Status: IANARegistrarStatusReserved}, "9997-sla-monitor", RegistrarStatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := tc.entry.Provision()
			require.NoError(t, err)
			assert.Equal(t, tc.clid, p.ClID)
			assert.Equal(t, tc.status, p.Status)
			assert.Equal(t, tc.entry.Status, p.IANAStatus)
		})
	}
	for _, gurID := range []int{1, 9994, 9998, 9999} {
		_, err := IANARegistrar{GurID: gurID, Name: "Reserved", Status: IANARegistrarStatusReserved}.Provision()
		assert.ErrorIs(t, err, ErrDirectoryRegistrarReserved, gurID)
	}
}

func TestProvisionConnection(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want RegistrarConnection
	}{
		{"", RegistrarConnectionProvisioned},
		{"provisioned", RegistrarConnectionProvisioned},
		{"Onboarding", RegistrarConnectionOnboarding},
	} {
		got, err := ProvisionConnection(tc.in)
		require.NoError(t, err, tc.in)
		assert.Equal(t, tc.want, got, tc.in)
	}
	_, err := ProvisionConnection("connected")
	assert.ErrorIs(t, err, ErrProvisionedConnected)
	_, err = ProvisionConnection("live")
	assert.ErrorIs(t, err, ErrInvalidRegistrarConnection)
}
