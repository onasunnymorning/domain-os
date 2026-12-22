package entities

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewExploreSearch(t *testing.T) {
	t.Run("a leading dot is dropped and the text is lower-cased", func(t *testing.T) {
		s, err := NewExploreSearch("  .Accounting ")
		require.NoError(t, err)
		assert.Equal(t, ExploreSearch{Text: "accounting", ApplicationID: "ACCOUNTING", Label: "accounting"}, s)
	})
	t.Run("an application ID is read in upper case, however it was typed", func(t *testing.T) {
		s, err := NewExploreSearch("gel2647t-t42189")
		require.NoError(t, err)
		assert.Equal(t, "GEL2647T-T42189", s.ApplicationID)
		assert.Zero(t, s.IANAID)
	})
	t.Run("a number is an IANA ID, and one digit is enough for one", func(t *testing.T) {
		s, err := NewExploreSearch("472")
		require.NoError(t, err)
		assert.Equal(t, 472, s.IANAID)
		s, err = NewExploreSearch("9")
		require.NoError(t, err)
		assert.Equal(t, 9, s.IANAID)
	})
	t.Run("a U-label and its A-label are one label", func(t *testing.T) {
		u, err := NewExploreSearch("官网")
		require.NoError(t, err)
		a, err := NewExploreSearch("XN--KBT444F")
		require.NoError(t, err)
		assert.Equal(t, "xn--kbt444f", u.Label)
		assert.Equal(t, u.Label, a.Label)
	})
	t.Run("a name of several words is no identifier", func(t *testing.T) {
		s, err := NewExploreSearch("Binky Moon")
		require.NoError(t, err)
		assert.Equal(t, ExploreSearch{Text: "binky moon"}, s)
	})
	t.Run("refused, and the refusal never repeats what was typed", func(t *testing.T) {
		for _, raw := range []string{"", " ", ".", "z", strings.Repeat("secretword", 7), "secret\x00word", "secret\xffword"} {
			_, err := NewExploreSearch(raw)
			require.ErrorIs(t, err, ErrExploreSearchInvalid, "%q", raw)
			assert.NotContains(t, err.Error(), "secret")
		}
	})
}

func TestGTLDApplicationExploreSearchable(t *testing.T) {
	for _, tc := range []struct {
		kind, status string
		want         bool
	}{
		{"New gTLD", "Active", true},
		{"New gTLD", "Withdrawn", true},
		{"New gTLD with Variants", "Active", true},
		{"New gTLD", "Deactivated", false},
		{"Replacement String", "Deactivated", false},
		{"Replacement String", "Active", false},
		{"replacement string", "Active", false},
	} {
		assert.Equal(t, tc.want, GTLDApplication{Type: tc.kind, Status: tc.status}.ExploreSearchable(), "%s, %s", tc.kind, tc.status)
	}
}

func TestExploreOrganisationSlug(t *testing.T) {
	slug := ExploreOrganisationSlug("Binky Moon, LLC")
	assert.Regexp(t, `^binky-moon-llc-[0-9a-f]{10}$`, slug)
	assert.Equal(t, slug, ExploreOrganisationSlug("Binky Moon, LLC"), "the same name is the same slug")

	// Only an identical name is the same organisation (D6).
	for _, other := range []string{"Binky Moon LLC", "Binky Moon, LLC.", "binky moon, llc", "Binky Moon, LLC "} {
		assert.NotEqual(t, slug, ExploreOrganisationSlug(other), other)
	}
	// A name with no ASCII letter or digit is its tag alone.
	assert.Regexp(t, `^[0-9a-f]{10}$`, ExploreOrganisationSlug("北京域名注册"))
	assert.NotEqual(t, ExploreOrganisationSlug("北京域名注册"), ExploreOrganisationSlug("北京域名"))
	// The readable part is bounded.
	assert.LessOrEqual(t, len(ExploreOrganisationSlug(strings.Repeat("Very Long Name ", 20))), exploreSlugWords+11)
}

func exploreCoverage(tld string, month ReportMonth, state RegistryReportFileState) RegistryReportCoverage {
	c := RegistryReportCoverage{TLD: tld, Month: month, Kind: RegistryReportKindTransactions, State: state}
	if state == RegistryReportFilePublished {
		c.Published = &RegistryReportFile{TLD: tld, Month: month, State: state}
	}
	return c
}

func TestNewExploreAvailability(t *testing.T) {
	jun, jul, aug, sep := ReportMonth{2026, 6}, ReportMonth{2026, 7}, ReportMonth{2026, 8}, ReportMonth{2026, 9}
	known := func(tld string) bool { return tld != "nosuchtld" }
	published := RegistryReportFilePublished
	both := []RegistryReportCoverage{
		exploreCoverage("accountants", jul, published), exploreCoverage("accountants", aug, published),
		exploreCoverage("accountant", aug, published), exploreCoverage("accountant", jul, published),
		// Another TLD and another kind are not this selection's.
		exploreCoverage("gym", sep, published),
		{TLD: "accountant", Month: sep, Kind: "activity", State: published, Published: &RegistryReportFile{}},
	}

	t.Run("the month asked for is published for every TLD", func(t *testing.T) {
		a, err := NewExploreAvailability([]string{"Accountants", ".accountant", "accountants"}, &aug, known, both)
		require.NoError(t, err)
		assert.Equal(t, []string{"accountants", "accountant"}, a.Selection)
		assert.True(t, a.RequestedPublished)
		require.NotNil(t, a.Common)
		assert.Equal(t, aug, *a.Common)
		assert.Empty(t, a.Reason)
		assert.Equal(t, []ReportMonth{jul, aug}, a.TLDs[1].Months, "oldest first, whatever order they were stored in")
		assert.Equal(t, ExploreMonthPublished, a.TLDs[0].State)
	})

	t.Run("no month asked for: the latest month they share", func(t *testing.T) {
		a, err := NewExploreAvailability([]string{"accountants", "accountant"}, nil, known, both)
		require.NoError(t, err)
		assert.False(t, a.RequestedPublished)
		require.NotNil(t, a.Common)
		assert.Equal(t, aug, *a.Common)
		assert.Empty(t, a.TLDs[0].State)
	})

	t.Run("a peer whose latest month is older: an older month is shared", func(t *testing.T) {
		coverage := []RegistryReportCoverage{
			exploreCoverage("accountants", jul, published), exploreCoverage("accountants", aug, published),
			exploreCoverage("accountant", jul, published),
		}
		a, err := NewExploreAvailability([]string{"accountants", "accountant"}, &aug, known, coverage)
		require.NoError(t, err)
		assert.False(t, a.RequestedPublished)
		require.NotNil(t, a.Common)
		assert.Equal(t, jul, *a.Common)
		assert.Equal(t, ExploreMonthNotPublished, a.TLDs[1].State)
		assert.Empty(t, a.Reason)
	})

	t.Run("why there is no month", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			selection []string
			requested *ReportMonth
			coverage  []RegistryReportCoverage
			want      ExploreAvailabilityReason
			state     ExploreMonthState // of the last selected TLD
		}{
			{"a name that is not a gTLD", []string{"accountants", "nosuchtld"}, &aug, both, ExploreReasonUnknownTLD, ExploreMonthUnknownTLD},
			{"the month is quarantined", []string{"accountants", "accountant"}, &aug,
				[]RegistryReportCoverage{exploreCoverage("accountants", aug, published), exploreCoverage("accountant", aug, RegistryReportFileQuarantined)},
				ExploreReasonQuarantined, ExploreMonthQuarantined},
			{"the month was withdrawn", []string{"accountants", "accountant"}, &aug,
				[]RegistryReportCoverage{exploreCoverage("accountants", aug, published), exploreCoverage("accountant", aug, RegistryReportFileWithdrawn)},
				ExploreReasonWithdrawn, ExploreMonthWithdrawn},
			{"a TLD with no report at all", []string{"accountants", "accountant"}, &aug,
				[]RegistryReportCoverage{exploreCoverage("accountants", aug, published)}, ExploreReasonNotYetPublished, ExploreMonthNotPublished},
			{"the month is after what is published", []string{"accountants", "accountant"}, &sep,
				[]RegistryReportCoverage{exploreCoverage("accountants", aug, published), exploreCoverage("accountant", jul, published)},
				ExploreReasonNotYetPublished, ExploreMonthNotPublished},
			{"months that never meet", []string{"accountants", "accountant"}, &jun,
				[]RegistryReportCoverage{exploreCoverage("accountants", aug, published), exploreCoverage("accountant", jul, published)},
				ExploreReasonNoCommonMonth, ExploreMonthNotPublished},
			{"no month asked for and none shared", []string{"accountants", "accountant"}, nil,
				[]RegistryReportCoverage{exploreCoverage("accountants", aug, published), exploreCoverage("accountant", jul, published)},
				ExploreReasonNoCommonMonth, ""},
		} {
			a, err := NewExploreAvailability(tc.selection, tc.requested, known, tc.coverage)
			require.NoError(t, err, tc.name)
			assert.Nil(t, a.Common, tc.name)
			assert.False(t, a.RequestedPublished, tc.name)
			assert.Equal(t, tc.want, a.Reason, tc.name)
			assert.Equal(t, tc.state, a.TLDs[len(a.TLDs)-1].State, tc.name)
		}
	})

	t.Run("a TLD ICANN's list lacks has no months, whatever is stored under its name", func(t *testing.T) {
		a, err := NewExploreAvailability([]string{"nosuchtld"}, nil, known, []RegistryReportCoverage{exploreCoverage("nosuchtld", aug, published)})
		require.NoError(t, err)
		assert.Empty(t, a.TLDs[0].Months)
		assert.Nil(t, a.Common)
	})

	t.Run("refused as the comparison refuses", func(t *testing.T) {
		_, err := NewExploreAvailability(nil, nil, known, nil)
		require.ErrorIs(t, err, ErrExploreSelectionInvalid)
		_, err = NewExploreAvailability([]string{"a", "b", "c", "d", "e", "f"}, nil, known, nil)
		require.ErrorIs(t, err, ErrExploreSelectionInvalid)
		_, err = NewExploreAvailability([]string{"accountants"}, &ReportMonth{2026, 13}, known, nil)
		require.ErrorIs(t, err, ErrReportMonthInvalid)
		sel, err := ExploreSelection([]string{".Accountants", "accountant", "ACCOUNTANTS"})
		require.NoError(t, err)
		assert.Equal(t, []string{"accountants", "accountant"}, sel)
	})
}
