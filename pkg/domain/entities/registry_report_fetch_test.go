package entities

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportMonth_Next(t *testing.T) {
	assert.Equal(t, ReportMonth{2026, time.September}, ReportMonth{2026, time.August}.Next())
	assert.Equal(t, ReportMonth{2027, time.January}, ReportMonth{2026, time.December}.Next())
}

func TestLastEndedReportMonth(t *testing.T) {
	assert.Equal(t, ReportMonth{2026, time.November}, LastEndedReportMonth(time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)))
	assert.Equal(t, ReportMonth{2026, time.December}, LastEndedReportMonth(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)))
	// The month is UTC's: late on the 31st in New York is the 1st in UTC.
	newYork := time.FixedZone("EST", -5*3600)
	assert.Equal(t, ReportMonth{2026, time.December}, LastEndedReportMonth(time.Date(2026, 12, 31, 21, 0, 0, 0, newYork)))
}

func TestNewRegistryReportRefs(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	july, august := ReportMonth{2026, time.July}, ReportMonth{2026, time.August}

	refs, err := NewRegistryReportRefs([]string{"Accountants", ".accountant", "accountants."}, july, august, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{
		{"accountant", july}, {"accountant", august}, {"accountants", july}, {"accountants", august},
	}, refs, "by TLD then month, each TLD once, as A-labels")

	refs, err = NewRegistryReportRefs([]string{"gym"}, ReportMonth{2025, time.November}, ReportMonth{2026, time.February}, now)
	require.NoError(t, err)
	require.Len(t, refs, 4, "a range runs over the year's end")
	assert.Equal(t, ReportMonth{2026, time.January}, refs[2].Month)

	idn, err := NewRegistryReportRefs([]string{"公司"}, july, july, now)
	require.NoError(t, err)
	assert.Equal(t, "xn--55qx5d", idn[0].TLD)

	for name, tc := range map[string]struct {
		tlds     []string
		from, to ReportMonth
		want     error
	}{
		"no TLD":                      {nil, july, august, ErrRegistryReportSelectionInvalid},
		"range ends before it starts": {[]string{"gym"}, august, july, ErrRegistryReportSelectionInvalid},
		"a month that has not ended":  {[]string{"gym"}, july, ReportMonth{2026, time.December}, ErrRegistryReportSelectionInvalid},
		"an invalid month":            {[]string{"gym"}, ReportMonth{2026, 13}, august, ErrRegistryReportSelectionInvalid},
		"not a TLD":                   {[]string{"example.com"}, july, august, ErrReferenceEntryInvalid},
		"a path, not a TLD":           {[]string{"../x"}, july, august, ErrReferenceEntryInvalid},
		"too many reports":            {[]string{"gym", "fit"}, ReportMonth{2001, time.January}, august, ErrRegistryReportSelectionInvalid},
	} {
		_, err := NewRegistryReportRefs(tc.tlds, tc.from, tc.to, now)
		assert.ErrorIs(t, err, tc.want, name)
	}

	// Exactly the limit is accepted.
	many := make([]string, RegistryReportSelectionMax/2)
	for i := range many {
		many[i] = "tld" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	refs, err = NewRegistryReportRefs(many, july, august, now)
	require.NoError(t, err)
	assert.Len(t, refs, RegistryReportSelectionMax)
	_, err = NewRegistryReportRefs(append(many, "onemore"), july, august, now)
	assert.ErrorIs(t, err, ErrRegistryReportSelectionInvalid)
}

func TestRegistryReportsDue(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	version := func(state RegistryReportFileState) []RegistryReportFile { return []RegistryReportFile{{State: state}} }
	coverage := []RegistryReportCoverage{
		{TLD: "accountants", Month: ReportMonth{2026, time.July}, Kind: RegistryReportKindTransactions, Versions: version(RegistryReportFilePublished)},
		{TLD: "accountants", Month: ReportMonth{2026, time.August}, Kind: RegistryReportKindTransactions, Versions: version(RegistryReportFilePublished)},
		// Quarantined in October: ICANN published it, so November is due.
		{TLD: "accountant", Month: ReportMonth{2026, time.October}, Kind: RegistryReportKindTransactions, Versions: version(RegistryReportFileQuarantined)},
		// Up to date: nothing is due.
		{TLD: "gym", Month: ReportMonth{2026, time.November}, Kind: RegistryReportKindTransactions, Versions: version(RegistryReportFilePublished)},
		// Another kind of report does not make a TLD followed.
		{TLD: "fit", Month: ReportMonth{2026, time.August}, Kind: "activity", Versions: version(RegistryReportFilePublished)},
		// Long behind: a year of months at most.
		{TLD: "old", Month: ReportMonth{2020, time.January}, Kind: RegistryReportKindTransactions, Versions: version(RegistryReportFilePublished)},
	}
	due := RegistryReportsDue(coverage, now)
	var got []string
	for _, ref := range due {
		got = append(got, ref.TLD+" "+ref.Month.String())
	}
	want := []string{"accountant 2026-11", "accountants 2026-09", "accountants 2026-10", "accountants 2026-11"}
	for m := (ReportMonth{2020, time.February}); len(want) < 4+12; m = m.Next() {
		want = append(want, "old "+m.String())
	}
	assert.Equal(t, want, got)

	// The list has no limit of its own: with more TLDs than one backfill
	// may ask for, the last by name are still on it.
	var many []RegistryReportCoverage
	for i := range RegistryReportSelectionMax {
		many = append(many, RegistryReportCoverage{TLD: fmt.Sprintf("tld%04d", i), Month: ReportMonth{2026, time.August}, Kind: RegistryReportKindTransactions, Versions: version(RegistryReportFilePublished)})
	}
	all := RegistryReportsDue(many, now)
	require.Len(t, all, 3*RegistryReportSelectionMax)
	assert.Equal(t, fmt.Sprintf("tld%04d", RegistryReportSelectionMax-1), all[len(all)-1].TLD)

	assert.Empty(t, RegistryReportsDue(nil, now), "nothing stored, nothing followed")
	assert.NotNil(t, RegistryReportsDue(nil, now))
}
