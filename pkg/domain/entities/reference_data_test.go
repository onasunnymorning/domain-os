package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeReferenceTLDName(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"amsterdam", "amsterdam"},
		{" .Amsterdam. ", "amsterdam"},
		{"COM", "com"},
		{"在线", "xn--3ds443g"},
		{"xn--3ds443g", "xn--3ds443g"},
		{"рф", "xn--p1ai"},
	} {
		got, err := NormalizeReferenceTLDName(tc.in)
		require.NoError(t, err, tc.in)
		assert.Equal(t, tc.want, got, tc.in)
	}
	for _, in := range []string{"", " . ", "co.uk", "a b", strings.Repeat("a", 64)} {
		_, err := NormalizeReferenceTLDName(in)
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid, in)
	}
}

func TestNewGTLDContract(t *testing.T) {
	day := time.Date(2014, 12, 25, 0, 0, 0, 0, time.UTC)

	c, err := NewGTLDContract(GTLDContract{Name: " Amsterdam ", RegistryOperator: " Gemeente Amsterdam ", OperatorCountryCode: "nl", DelegatedOn: &day})
	require.NoError(t, err)
	assert.Equal(t, "amsterdam", c.Name)
	assert.Equal(t, "Gemeente Amsterdam", c.RegistryOperator)
	assert.Equal(t, "NL", c.OperatorCountryCode)
	assert.True(t, c.Active())

	idn, err := NewGTLDContract(GTLDContract{Name: "xn--3ds443g"})
	require.NoError(t, err)
	assert.Equal(t, "在线", idn.ULabel, "the U-label is derived when the publisher leaves it out")
	assert.False(t, idn.Active(), "not delegated")

	removed := GTLDContract{Name: "abarth", ContractTerminated: true, DelegatedOn: &day, RemovedOn: &day}
	assert.False(t, removed.Active())

	_, err = NewGTLDContract(GTLDContract{Name: ""})
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
	odd, err := NewGTLDContract(GTLDContract{Name: "example", RegistryOperator: "Example B.V.", OperatorCountryCode: "NLD"})
	require.NoError(t, err, "a country code in a form this registry does not store does not cost the entry")
	assert.Empty(t, odd.OperatorCountryCode)
	assert.Equal(t, "Example B.V.", odd.RegistryOperator)
	_, err = NewGTLDContract(GTLDContract{Name: "example", RegistryOperator: strings.Repeat("x", 256)})
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
}

func TestNewGTLDContractSet(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	gen := now.Add(-20 * time.Hour)

	set, err := NewGTLDContractSet([]GTLDContract{{Name: "net"}, {Name: "com"}}, 1, gen, "https://example/gtlds.json", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"com", "net"}, []string{set.Contracts[0].Name, set.Contracts[1].Name})
	assert.Equal(t, ReferenceSetStatus{Source: ReferenceSourceICANNGTLDs, GeneratedAt: gen, FetchedAt: now, URL: "https://example/gtlds.json", Entries: 2, Rejected: 1}, set.Status())

	_, err = NewGTLDContractSet([]GTLDContract{{Name: "com"}}, 0, time.Time{}, "u", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
	_, err = NewGTLDContractSet([]GTLDContract{{Name: "com"}, {Name: "com"}}, 0, gen, "u", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
	_, err = NewGTLDContractSet(nil, 0, gen, "u", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed, "an empty file would wipe what is stored")
	_, err = NewGTLDContractSet([]GTLDContract{{Name: "com"}}, 2, gen, "u", now)
	assert.ErrorIs(t, err, ErrReferenceEntriesRejects)
}

func TestReferenceSetStatus_Supersedes(t *testing.T) {
	gen := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
	stored := &ReferenceSetStatus{GeneratedAt: gen}
	assert.True(t, ReferenceSetStatus{GeneratedAt: gen}.Supersedes(nil), "nothing stored")
	assert.True(t, ReferenceSetStatus{GeneratedAt: gen.Add(time.Second)}.Supersedes(stored))
	assert.False(t, ReferenceSetStatus{GeneratedAt: gen}.Supersedes(stored), "the same generation")
	assert.False(t, ReferenceSetStatus{GeneratedAt: gen.Add(-time.Hour)}.Supersedes(stored), "never backwards")
}

func TestCheckReferenceReplacement(t *testing.T) {
	for _, tc := range []struct {
		name            string
		stored, fetched int
		allowShrink     bool
		refused         bool
	}{
		{"a first load", 0, 4500, false, false},
		{"a first load of one entry", 0, 1, false, false},
		{"the same size", 4500, 4500, false, false},
		{"a longer list", 4500, 4600, false, false},
		{"a few entries shorter", 4500, 4490, false, false},
		{"exactly a tenth shorter", 4500, 4050, false, false},
		{"more than a tenth shorter", 4500, 4049, false, true},
		{"half the list", 4500, 2250, false, true},
		{"half the list, forced", 4500, 2250, true, false},
		{"an empty list", 4500, 0, false, true},
		{"an empty list, forced", 4500, 0, true, true},
		{"an empty first load", 0, 0, false, true},
		{"a short list replacing a short list", 3, 2, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckReferenceReplacement(tc.stored, tc.fetched, tc.allowShrink)
			if tc.refused {
				assert.ErrorIs(t, err, ErrReferenceShrunk)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
