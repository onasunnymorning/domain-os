package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRegistrarConnection(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want RegistrarConnection
	}{
		{"provisioned", RegistrarConnectionProvisioned},
		{"Onboarding", RegistrarConnectionOnboarding},
		{" CONNECTED ", RegistrarConnectionConnected},
	} {
		got, err := ParseRegistrarConnection(tc.in)
		require.NoError(t, err, tc.in)
		assert.Equal(t, tc.want, got, tc.in)
	}
	for _, in := range []string{"", "ok", "connected!", "active"} {
		_, err := ParseRegistrarConnection(in)
		assert.ErrorIs(t, err, ErrInvalidRegistrarConnection, in)
	}
	assert.Len(t, RegistrarConnections(), 3)
	for _, c := range RegistrarConnections() {
		assert.True(t, c.IsValid(), c)
	}
}

// A registrar is created as a sponsor of record and connects through
// SetConnection alone (ADR 0028).
func TestRegistrarConnection(t *testing.T) {
	r, err := NewRegistrar("my-registrar-007", "My Registrar", "abuse@registrar.example", 123, [2]*RegistrarPostalInfo{
		{Type: "int", Address: &Address{City: "Amsterdam", CountryCode: "NL"}},
	})
	require.NoError(t, err)
	assert.Equal(t, RegistrarConnectionProvisioned, r.Connection)
	assert.False(t, r.IsConnected())

	require.NoError(t, r.SetConnection(RegistrarConnectionOnboarding))
	assert.False(t, r.IsConnected(), "onboarding is not connected")
	require.NoError(t, r.SetConnection(RegistrarConnectionConnected))
	assert.True(t, r.IsConnected())
	copied := r.DeepCopy()
	assert.Equal(t, RegistrarConnectionConnected, copied.Connection, "a copy keeps the state")
	assert.Equal(t, RegistrarConnectionConnected, r.GetListRegistrarItem().Connection)

	require.ErrorIs(t, r.SetConnection("live"), ErrInvalidRegistrarConnection)
	require.ErrorIs(t, r.SetConnection(""), ErrInvalidRegistrarConnection)
	assert.True(t, r.IsConnected(), "a refused state changes nothing")
	require.NoError(t, r.SetConnection(RegistrarConnectionProvisioned), "a registrar can be taken back")

	r.Connection = "live"
	require.ErrorIs(t, r.Validate(), ErrInvalidRegistrarConnection)
	r.Connection = ""
	require.NoError(t, r.Validate(), "unset reads as provisioned")
	assert.Equal(t, RegistrarConnectionProvisioned, r.Connection.OrProvisioned())
	assert.Equal(t, RegistrarConnectionProvisioned, r.GetListRegistrarItem().Connection)
}
