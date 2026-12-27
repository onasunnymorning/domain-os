package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The addresses are compared one by one, per host name: hosts are per
// registrar, so what is counted is how many of a name's hosts have the
// address.
func TestDiffHostAddresses(t *testing.T) {
	t.Run("what is stored is what was staged", func(t *testing.T) {
		assert.Empty(t, diffHostAddresses(
			[]stagedHostAddress{
				{"ns1.a.example", "rar-one", "192.0.2.1"},
				{"ns1.a.example", "rar-two", "192.0.2.1"},
				{"ns1.a.example", "rar-one", "2001:db8::1"},
			},
			[]storedHostAddress{
				{"ns1.a.example", "192.0.2.1", []string{"1-rar-one", "2-rar-two"}},
				{"ns1.a.example", "2001:db8::1", []string{"1-rar-one"}},
			}))
	})

	t.Run("an address written two ways is one address", func(t *testing.T) {
		assert.Empty(t, diffHostAddresses(
			[]stagedHostAddress{
				{"NS1.a.example", "rar-one", "2001:DB8:0:0:0:0:0:1"},
				{"ns1.a.example", "rar-one", " 2001:db8::1 "},
			},
			[]storedHostAddress{{"ns1.a.example", "2001:db8::1/128", []string{"rar-one"}}}))
	})

	t.Run("the ones that differ are named, by host and address", func(t *testing.T) {
		got := diffHostAddresses(
			[]stagedHostAddress{
				{"ns1.b.example", "rar-one", "192.0.2.7"},
				{"ns1.b.example", "rar-one", "v4"},
				{"ns1.a.example", "rar-one", "192.0.2.1"},
				{"ns1.a.example", "rar-two", "192.0.2.1"},
			},
			[]storedHostAddress{
				{"ns1.a.example", "192.0.2.1", []string{"rar-one"}},
				{"ns01.shared.test", "198.51.100.3", []string{"rar-two", "rar-one"}},
			})
		assert.Equal(t, []HostAddressDifference{
			{Host: "ns01.shared.test", Address: "198.51.100.3", Stored: 2, Registrars: []string{"rar-one", "rar-two"}},
			{Host: "ns1.a.example", Address: "192.0.2.1", Staged: 2, Stored: 1, Registrars: []string{"rar-one"}},
			{Host: "ns1.b.example", Address: "192.0.2.7", Staged: 1},
			{Host: "ns1.b.example", Address: "v4", Staged: 1, NotAnAddress: true},
		}, got)
	})

	// One missing and one extra leave the counts equal.
	t.Run("equal counts do not hide a difference", func(t *testing.T) {
		got := diffHostAddresses(
			[]stagedHostAddress{{"ns1.a.example", "rar-one", "192.0.2.1"}},
			[]storedHostAddress{{"ns1.a.example", "192.0.2.2", []string{"rar-one"}}})
		assert.Len(t, got, 2)
	})
}
