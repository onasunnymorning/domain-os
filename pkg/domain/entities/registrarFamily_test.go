package entities

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRegistrarFamily(t *testing.T) {
	f, err := NewRegistrarFamily("acme", "  Acme Group ", " the Acme accreditations ", []ClIDType{"rar-b", "rar-a", "rar-b"})
	require.NoError(t, err)
	assert.Equal(t, []ClIDType{"rar-a", "rar-b"}, f.Members, "sorted, without repeats")
	assert.Equal(t, "Acme Group", f.DisplayName)
	assert.Equal(t, "the Acme accreditations", f.Description)
	assert.Empty(t, f.EPPPolicy, "a new family only groups")
	assert.Equal(t, "Acme Group", f.Label())
	assert.Equal(t, "acme", (&RegistrarFamily{Name: "acme"}).Label(), "the name, without a display name")

	assert.True(t, f.SameMembers([]ClIDType{"rar-b", "rar-a"}), "in any order")
	assert.False(t, f.SameMembers([]ClIDType{"rar-a"}))
	assert.False(t, f.SameMembers([]ClIDType{"rar-a", "rar-b", "rar-c"}))
	assert.True(t, (&RegistrarFamily{}).SameMembers(nil))

	_, err = NewRegistrarFamily("Acme", "", "", nil)
	assert.ErrorIs(t, err, ErrInvalidRegistrarFamily)
	_, err = NewRegistrarFamily("acme", "", "", []ClIDType{"x"})
	assert.ErrorIs(t, err, ErrInvalidRegistrarFamily, "a ClID too short")
	_, err = NewRegistrarFamily("acme", strings.Repeat("é", RegistrarFamilyDisplayNameMax), "", nil)
	assert.NoError(t, err, "the limit is in characters, not bytes")
	_, err = NewRegistrarFamily("acme", strings.Repeat("a", RegistrarFamilyDisplayNameMax+1), "", nil)
	assert.ErrorIs(t, err, ErrInvalidRegistrarFamily)
}
