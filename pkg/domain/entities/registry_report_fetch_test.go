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

	transactions, activity := []string{RegistryReportKindTransactions}, []string{RegistryReportKindActivity}
	refs, err := NewRegistryReportRefs([]string{"Accountants", ".accountant", "accountants."}, transactions, july, august, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{
		{TLD: "accountant", Month: july, Kind: RegistryReportKindTransactions}, {TLD: "accountant", Month: august, Kind: RegistryReportKindTransactions},
		{TLD: "accountants", Month: july, Kind: RegistryReportKindTransactions}, {TLD: "accountants", Month: august, Kind: RegistryReportKindTransactions},
	}, refs, "by TLD then month, each TLD once, as A-labels")

	// With no kind named, both: a TLD's transactions reports, then its
	// activity reports.
	refs, err = NewRegistryReportRefs([]string{"gym", "fit"}, nil, july, august, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{
		{TLD: "fit", Month: july, Kind: RegistryReportKindTransactions}, {TLD: "fit", Month: august, Kind: RegistryReportKindTransactions},
		{TLD: "fit", Month: july, Kind: RegistryReportKindActivity}, {TLD: "fit", Month: august, Kind: RegistryReportKindActivity},
		{TLD: "gym", Month: july, Kind: RegistryReportKindTransactions}, {TLD: "gym", Month: august, Kind: RegistryReportKindTransactions},
		{TLD: "gym", Month: july, Kind: RegistryReportKindActivity}, {TLD: "gym", Month: august, Kind: RegistryReportKindActivity},
	}, refs)

	// Kinds are read in any case and order, each once.
	refs, err = NewRegistryReportRefs([]string{"gym"}, []string{" Activity ", "transactions", "activity"}, july, july, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{{TLD: "gym", Month: july, Kind: RegistryReportKindTransactions}, {TLD: "gym", Month: july, Kind: RegistryReportKindActivity}}, refs)
	refs, err = NewRegistryReportRefs([]string{"gym"}, activity, july, july, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{{TLD: "gym", Month: july, Kind: RegistryReportKindActivity}}, refs)
	_, err = NewRegistryReportRefs([]string{"gym"}, []string{"zone"}, july, july, now)
	assert.ErrorIs(t, err, ErrRegistryReportKindInvalid)

	refs, err = NewRegistryReportRefs([]string{"gym"}, transactions, ReportMonth{2025, time.November}, ReportMonth{2026, time.February}, now)
	require.NoError(t, err)
	require.Len(t, refs, 4, "a range runs over the year's end")
	assert.Equal(t, ReportMonth{2026, time.January}, refs[2].Month)

	idn, err := NewRegistryReportRefs([]string{"公司"}, transactions, july, july, now)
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
		_, err := NewRegistryReportRefs(tc.tlds, transactions, tc.from, tc.to, now)
		assert.ErrorIs(t, err, tc.want, name)
	}

	// Exactly the limit is accepted.
	many := make([]string, RegistryReportSelectionMax/2)
	for i := range many {
		many[i] = "tld" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	refs, err = NewRegistryReportRefs(many, transactions, july, august, now)
	require.NoError(t, err)
	assert.Len(t, refs, RegistryReportSelectionMax)
	_, err = NewRegistryReportRefs(append(many, "onemore"), transactions, july, august, now)
	assert.ErrorIs(t, err, ErrRegistryReportSelectionInvalid)
	// Both kinds count: the same TLDs and months are twice the reports.
	_, err = NewRegistryReportRefs(many, nil, july, august, now)
	assert.ErrorIs(t, err, ErrRegistryReportSelectionInvalid)
	refs, err = NewRegistryReportRefs(many, nil, july, july, now)
	require.NoError(t, err)
	assert.Len(t, refs, RegistryReportSelectionMax)

	// A reference with no kind is a transactions report's.
	assert.Equal(t, RegistryReportKindTransactions, RegistryReportRef{TLD: "gym", Month: july}.ReportKind())
	assert.Equal(t, "gym activity 2026-07", RegistryReportRef{TLD: "gym", Month: july, Kind: RegistryReportKindActivity}.String())
}

func TestRegistryReportsDue(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	version := func(state RegistryReportFileState) []RegistryReportFile { return []RegistryReportFile{{State: state}} }
	stored := func(tld string, month ReportMonth, kind string, state RegistryReportFileState) RegistryReportCoverage {
		return RegistryReportCoverage{TLD: tld, Month: month, Kind: kind, Versions: version(state)}
	}
	tx, act := RegistryReportKindTransactions, RegistryReportKindActivity
	november := ReportMonth{2026, time.November}
	coverage := []RegistryReportCoverage{
		// Transactions to August, activity to October: each kind goes on
		// from its own latest month.
		stored("accountants", ReportMonth{2026, time.July}, tx, RegistryReportFilePublished),
		stored("accountants", ReportMonth{2026, time.August}, tx, RegistryReportFilePublished),
		stored("accountants", ReportMonth{2026, time.October}, act, RegistryReportFilePublished),
		// Quarantined in October: ICANN published it, so November is due.
		// No activity report yet: it is asked for from the TLD's earliest
		// month stored.
		stored("accountant", ReportMonth{2026, time.October}, tx, RegistryReportFileQuarantined),
		// Up to date in both kinds: nothing is due.
		stored("gym", november, tx, RegistryReportFilePublished),
		stored("gym", november, act, RegistryReportFilePublished),
		// An activity report alone makes a TLD followed, for both kinds.
		stored("fit", ReportMonth{2026, time.October}, act, RegistryReportFilePublished),
		// A kind this version does not know is not followed.
		stored("odd", ReportMonth{2026, time.August}, "zone", RegistryReportFilePublished),
		// A month with no version is not stored.
		{TLD: "none", Month: ReportMonth{2026, time.August}, Kind: tx},
	}
	var got []string
	for _, ref := range RegistryReportsDue(coverage, now) {
		got = append(got, ref.String())
	}
	assert.Equal(t, []string{
		"accountant transactions 2026-11",
		"accountant activity 2026-10", "accountant activity 2026-11",
		"accountants transactions 2026-09", "accountants transactions 2026-10", "accountants transactions 2026-11",
		"accountants activity 2026-11",
		"fit transactions 2026-10", "fit transactions 2026-11",
		"fit activity 2026-11",
	}, got)

	// Long behind: a year of months at most, per kind.
	old := RegistryReportsDue([]RegistryReportCoverage{stored("old", ReportMonth{2020, time.January}, tx, RegistryReportFilePublished)}, now)
	require.Len(t, old, 2*12)
	assert.Equal(t, RegistryReportRef{TLD: "old", Month: ReportMonth{2020, time.February}, Kind: tx}, old[0])
	assert.Equal(t, RegistryReportRef{TLD: "old", Month: ReportMonth{2021, time.January}, Kind: tx}, old[11])
	// The other kind starts at the earliest month stored, that month
	// included.
	// It is marked leading, every month of it: nothing of the kind is
	// stored, so a run does not stop at a month ICANN does not have.
	assert.Equal(t, RegistryReportRef{TLD: "old", Month: ReportMonth{2020, time.January}, Kind: act, Leading: true}, old[12])
	assert.True(t, old[23].Leading)
	for _, ref := range RegistryReportsDue(coverage, now) {
		leading := ref.String() == "accountant activity 2026-10" || ref.String() == "accountant activity 2026-11" ||
			ref.String() == "fit transactions 2026-10" || ref.String() == "fit transactions 2026-11"
		assert.Equal(t, leading, ref.Leading, ref.String())
	}

	// The list has no limit of its own: with more TLDs than one backfill
	// may ask for, the last by name are still on it.
	var many []RegistryReportCoverage
	for i := range RegistryReportSelectionMax {
		tld := fmt.Sprintf("tld%04d", i)
		many = append(many, stored(tld, ReportMonth{2026, time.August}, tx, RegistryReportFilePublished), stored(tld, ReportMonth{2026, time.August}, act, RegistryReportFilePublished))
	}
	all := RegistryReportsDue(many, now)
	require.Len(t, all, 2*3*RegistryReportSelectionMax)
	assert.Equal(t, fmt.Sprintf("tld%04d", RegistryReportSelectionMax-1), all[len(all)-1].TLD)

	assert.Empty(t, RegistryReportsDue(nil, now), "nothing stored, nothing followed")
	assert.NotNil(t, RegistryReportsDue(nil, now))
}

func TestNewRegistryReportRefsFromDelegation(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	tx := []string{RegistryReportKindTransactions}
	delegated := map[string]time.Time{
		"gym": time.Date(2026, 9, 19, 0, 0, 0, 0, time.UTC),
		"fit": time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC),
		"com": time.Date(1985, 1, 1, 0, 0, 0, 0, time.UTC),
		"old": time.Date(2010, 1, 15, 0, 0, 0, 0, time.UTC),
	}
	september, october, november := ReportMonth{2026, time.September}, ReportMonth{2026, time.October}, ReportMonth{2026, time.November}

	// Each TLD from the month it was delegated, that month included, to the
	// last month asked for; ordered by TLD whatever the order they came in.
	refs, err := NewRegistryReportRefsFromDelegation([]string{"GYM", "fit", "gym."}, tx, delegated, november, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{
		{TLD: "fit", Month: october, Kind: RegistryReportKindTransactions}, {TLD: "fit", Month: november, Kind: RegistryReportKindTransactions},
		{TLD: "gym", Month: september, Kind: RegistryReportKindTransactions}, {TLD: "gym", Month: october, Kind: RegistryReportKindTransactions},
		{TLD: "gym", Month: november, Kind: RegistryReportKindTransactions},
	}, refs)

	refs, err = NewRegistryReportRefsFromDelegation([]string{"fit"}, nil, delegated, october, now)
	require.NoError(t, err)
	assert.Equal(t, []RegistryReportRef{{TLD: "fit", Month: october, Kind: RegistryReportKindTransactions}, {TLD: "fit", Month: october, Kind: RegistryReportKindActivity}}, refs, "both kinds when none is named")

	assert.Equal(t, ReportMonth{2001, time.January}, FirstRegistryReportMonth(delegated["com"]), "no earlier than the first month a report can cover")
	assert.Equal(t, ReportMonth{2014, time.February}, FirstRegistryReportMonth(time.Date(2014, 2, 19, 0, 0, 0, 0, time.UTC)))

	// From January 2001 to November 2026 is 311 months, and from January
	// 2010 it is 203: each is a run of one kind, neither is one of both
	// kinds, and the two together are more than one run of one kind.
	for _, name := range []string{"com", "old"} {
		refs, err = NewRegistryReportRefsFromDelegation([]string{name}, tx, delegated, november, now)
		require.NoError(t, err, name)
		assert.LessOrEqual(t, len(refs), RegistryReportSelectionMax, name)
	}
	assert.Len(t, refs, 203)

	for name, tc := range map[string]struct {
		tlds  []string
		kinds []string
		to    ReportMonth
		want  error
	}{
		"no TLD":                       {nil, tx, november, ErrRegistryReportSelectionInvalid},
		"no delegation date":           {[]string{"gym", "yoga"}, tx, november, ErrRegistryReportSelectionInvalid},
		"delegated after the range":    {[]string{"fit"}, tx, september, ErrRegistryReportSelectionInvalid},
		"a month that has not ended":   {[]string{"gym"}, tx, ReportMonth{2026, time.December}, ErrRegistryReportSelectionInvalid},
		"more than one run asks for":   {[]string{"com"}, nil, november, ErrRegistryReportSelectionInvalid},
		"not a TLD":                    {[]string{"a.b"}, tx, november, ErrReferenceEntryInvalid},
		"too many over several TLDs":   {[]string{"old", "com"}, tx, november, ErrRegistryReportSelectionInvalid},
		"a last month that is not one": {[]string{"gym"}, tx, ReportMonth{2026, 13}, ErrRegistryReportSelectionInvalid},
	} {
		_, err := NewRegistryReportRefsFromDelegation(tc.tlds, tc.kinds, delegated, tc.to, now)
		assert.ErrorIs(t, err, tc.want, name)
	}
	_, err = NewRegistryReportRefsFromDelegation([]string{"gym"}, []string{"zone"}, delegated, november, now)
	assert.ErrorIs(t, err, ErrRegistryReportKindInvalid)

	assert.True(t, IsRegistryReportFromEarliest(" Earliest "))
	assert.False(t, IsRegistryReportFromEarliest("2026-07"))
}
