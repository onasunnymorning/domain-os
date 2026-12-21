package entities

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The acceptance fixture of the Explore brief (section 4): synthetic, June.
//
//	Eligible sponsor   Peer One   Peer Two   Combined   Share
//	Registrar B              30         35         65   54.17%
//	Registrar A              50          0         50   41.67%
//	Registrar C               0          5          5    4.17%
//	Total                    80         40        120
const (
	exploreRegistrarA = 100
	exploreRegistrarB = 200
	exploreRegistrarC = 300
	explorePeerOne    = "peerone"
	explorePeerTwo    = "peertwo"
)

var (
	exploreMay  = ReportMonth{Year: 2026, Month: time.May}
	exploreJune = ReportMonth{Year: 2026, Month: time.June}
)

func exploreKnown(id int) bool {
	return id == exploreRegistrarA || id == exploreRegistrarB || id == exploreRegistrarC
}

// exploreReport builds a report whose Totals row is the sum of its rows.
func exploreReport(t *testing.T, tld string, month ReportMonth, rows ...RegistryReportRow) *RegistryTransactionsReport {
	t.Helper()
	var total int64
	for _, row := range rows {
		total += row.TotalDomains
	}
	report, err := NewRegistryTransactionsReport(tld, month, total, rows, exploreKnown)
	require.NoError(t, err)
	require.False(t, report.Quarantine(), report.Problems)
	return report
}

func exploreSponsor(id int, domains int64) RegistryReportRow {
	return RegistryReportRow{IANAID: id, ReportedName: map[int]string{exploreRegistrarA: "Registrar A", exploreRegistrarB: "Registrar B", exploreRegistrarC: "Registrar C"}[id], TotalDomains: domains}
}

// Peer One lists C with a count of 0, as a real report lists every
// accredited registrar; Peer Two lists A the same way.
func explorePeerOneJune(t *testing.T, extra ...RegistryReportRow) *RegistryTransactionsReport {
	rows := append([]RegistryReportRow{exploreSponsor(exploreRegistrarA, 50), exploreSponsor(exploreRegistrarB, 30), exploreSponsor(exploreRegistrarC, 0)}, extra...)
	return exploreReport(t, explorePeerOne, exploreJune, rows...)
}

func explorePeerTwoJune(t *testing.T, b int64) *RegistryTransactionsReport {
	return exploreReport(t, explorePeerTwo, exploreJune, exploreSponsor(exploreRegistrarA, 0), exploreSponsor(exploreRegistrarB, b), exploreSponsor(exploreRegistrarC, 5))
}

// exploreRow is what the fixture's table says about one registrar.
type exploreRow struct {
	rank     int
	ianaID   int
	perTLD   []int64
	combined int64
	share    string
	coverage string
}

func assertExploreRows(t *testing.T, want []exploreRow, got []ExploreRegistrarRow) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, w := range want {
		g := got[i]
		per := make([]int64, len(g.PerTLD))
		for j, cell := range g.PerTLD {
			per[j] = cell.Domains
		}
		assert.Equal(t, w, exploreRow{g.Rank, g.IANAID, per, g.SponsoredDomains, g.Share.String(), g.PeerCoverage.String()}, "row %d", i+1)
	}
}

func TestNewExploreComparison_AcceptanceFixture(t *testing.T) {
	both := []string{explorePeerOne, explorePeerTwo}

	t.Run("bullet 1: three sponsors, B leads with 65 of 120", func(t *testing.T) {
		c, err := NewExploreComparison(both, exploreJune, []*RegistryTransactionsReport{explorePeerOneJune(t), explorePeerTwoJune(t, 35)})
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonComplete, c.Status)
		assert.Empty(t, c.Reason)
		assert.Equal(t, both, c.Selection)
		assert.Equal(t, exploreJune, c.Month)
		assert.Equal(t, int64(120), c.SponsoredDomains)
		assert.Equal(t, 3, c.SponsoringRegistrars, "three unique sponsors")
		assertExploreRows(t, []exploreRow{
			{1, exploreRegistrarB, []int64{30, 35}, 65, "54.17%", "2/2"},
			{2, exploreRegistrarA, []int64{50, 0}, 50, "41.67%", "1/2"},
			{3, exploreRegistrarC, []int64{0, 5}, 5, "4.17%", "1/2"},
		}, c.Rows)
		assert.Equal(t, "Registrar B", c.Rows[0].ReportedName)

		var basisPoints int64
		for _, row := range c.Rows {
			bp, ok := row.Share.BasisPoints()
			require.True(t, ok)
			basisPoints += bp
		}
		assert.Equal(t, int64(10001), basisPoints, "rounded shares may sum to 100.01%")

		assert.Equal(t, []ExploreTLDResult{
			{TLD: explorePeerOne, Available: true, ReportedTotal: 80, SponsoredDomains: 80, SponsoringRegistrars: 2},
			{TLD: explorePeerTwo, Available: true, ReportedTotal: 40, SponsoredDomains: 40, SponsoringRegistrars: 2},
		}, c.TLDs)
		assert.Equal(t, ExploreConcentration{Included: 3, Domains: 120, Share: NewExploreShare(120, 120)}, c.TopFive,
			"fewer than five sponsors: all of them, and the number included is shown")
		assert.Equal(t, "100.00%", c.TopFive.Share.String())
		assert.Equal(t, ExploreReconciliation{ReportedTotal: 120, EligibleDomains: 120, Reconciles: true}, c.Reconciliation)
		assert.Equal(t, []ExploreExcludedVolume{
			{Class: RegistryReportRowRegistry}, {Class: RegistryReportRowTest}, {Class: RegistryReportRowMonitoring}, {Class: RegistryReportRowUnidentified},
		}, c.Excluded, "every excluded class is listed, with 0")

		assert.Equal(t, ExploreCell{Domains: 0, Reported: true}, c.Rows[1].PerTLD[1], "A's 0 in Peer Two is a reported count and stays visible")
	})

	t.Run("bullet 2: without Peer Two, A leads with 50 of 80; restored, B leads again", func(t *testing.T) {
		reports := []*RegistryTransactionsReport{explorePeerOneJune(t), explorePeerTwoJune(t, 35)}

		c, err := NewExploreComparison([]string{explorePeerOne}, exploreJune, reports)
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonComplete, c.Status)
		assert.Equal(t, int64(80), c.SponsoredDomains)
		assert.Equal(t, 2, c.SponsoringRegistrars, "two sponsors remain")
		assertExploreRows(t, []exploreRow{
			{1, exploreRegistrarA, []int64{50}, 50, "62.50%", "1/1"},
			{2, exploreRegistrarB, []int64{30}, 30, "37.50%", "1/1"},
			{3, exploreRegistrarC, []int64{0}, 0, "0.00%", "0/1"},
		}, c.Rows)
		assert.True(t, c.Rows[2].Share.Available, "C's verified 0 stays visible as 0.00%, not as unavailable")
		assert.Equal(t, 2, c.TopFive.Included, "a registrar with no domains is not one of the largest")

		restored, err := NewExploreComparison([]string{explorePeerOne, explorePeerTwo}, exploreJune, reports)
		require.NoError(t, err)
		assert.Equal(t, exploreRegistrarB, restored.Rows[0].IANAID)
		assert.Equal(t, "54.17%", restored.Rows[0].Share.String())
	})

	t.Run("bullet 3: seven registry-held domains reconcile to 127, the denominator stays 120", func(t *testing.T) {
		peerOne := explorePeerOneJune(t, RegistryReportRow{IANAID: 9998, ReportedName: "Registry Operator acts as Registrar (9998)", TotalDomains: 7})
		require.Equal(t, int64(87), peerOne.ReportedTotal)

		c, err := NewExploreComparison(both, exploreJune, []*RegistryTransactionsReport{peerOne, explorePeerTwoJune(t, 35)})
		require.NoError(t, err)
		assert.Equal(t, ExploreReconciliation{ReportedTotal: 127, EligibleDomains: 120, ExcludedDomains: 7, Reconciles: true}, c.Reconciliation)
		assert.Equal(t, int64(120), c.SponsoredDomains, "the commercial denominator")
		assert.Equal(t, 3, c.SponsoringRegistrars)
		assert.Equal(t, ExploreExcludedVolume{Class: RegistryReportRowRegistry, Domains: 7, Rows: 1}, c.Excluded[0])
		assert.Equal(t, ExploreTLDResult{TLD: explorePeerOne, Available: true, ReportedTotal: 87, SponsoredDomains: 80, SponsoringRegistrars: 2, ExcludedDomains: 7}, c.TLDs[0])
		assertExploreRows(t, []exploreRow{
			{1, exploreRegistrarB, []int64{30, 35}, 65, "54.17%", "2/2"},
			{2, exploreRegistrarA, []int64{50, 0}, 50, "41.67%", "1/2"},
			{3, exploreRegistrarC, []int64{0, 5}, 5, "4.17%", "1/2"},
		}, c.Rows)
	})

	t.Run("bullet 4: Peer Two withheld makes June unavailable; corrected, it is 110 and 50%, and a repeat changes nothing", func(t *testing.T) {
		// Withheld: there is a May report for Peer Two, and no June one.
		peerTwoMay := exploreReport(t, explorePeerTwo, exploreMay, exploreSponsor(exploreRegistrarB, 34), exploreSponsor(exploreRegistrarC, 4))
		withheld, err := NewExploreComparison(both, exploreJune, []*RegistryTransactionsReport{explorePeerOneJune(t), peerTwoMay})
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonUnavailable, withheld.Status)
		assert.Equal(t, ExploreReasonReportMissing, withheld.Reason)
		assert.Equal(t, []ExploreTLDResult{
			{TLD: explorePeerOne, Available: true},
			{TLD: explorePeerTwo, Available: false, Reason: ExploreReasonReportMissing},
		}, withheld.TLDs, "it says which peer is missing, and shows no count for the other")
		assert.Zero(t, withheld.SponsoredDomains, "May is never added to June")
		assert.Zero(t, withheld.SponsoringRegistrars)
		assert.Empty(t, withheld.Rows)
		assert.Empty(t, withheld.Excluded)
		assert.Equal(t, "Unavailable", withheld.TopFive.Share.String())
		assert.Equal(t, ExploreReconciliation{}, withheld.Reconciliation)

		// Corrected: a new complete version of Peer Two with B at 25.
		corrected := []*RegistryTransactionsReport{explorePeerOneJune(t), peerTwoMay, explorePeerTwoJune(t, 25)}
		c, err := NewExploreComparison(both, exploreJune, corrected)
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonComplete, c.Status)
		assert.Equal(t, int64(110), c.SponsoredDomains)
		assertExploreRows(t, []exploreRow{
			{1, exploreRegistrarB, []int64{30, 25}, 55, "50.00%", "2/2"},
			{2, exploreRegistrarA, []int64{50, 0}, 50, "45.45%", "1/2"},
			{3, exploreRegistrarC, []int64{0, 5}, 5, "4.55%", "1/2"},
		}, c.Rows)

		// Reprocessed: the same reports again, built anew and in another
		// order, give the same answer field for field.
		again, err := NewExploreComparison(both, exploreJune, []*RegistryTransactionsReport{explorePeerTwoJune(t, 25), explorePeerOneJune(t), peerTwoMay})
		require.NoError(t, err)
		assert.Equal(t, c, again)
	})
}

func TestNewExploreComparison(t *testing.T) {
	t.Run("ties are ranked by IANA ID, lowest first", func(t *testing.T) {
		report := exploreReport(t, explorePeerOne, exploreJune, exploreSponsor(exploreRegistrarC, 10), exploreSponsor(exploreRegistrarA, 10), exploreSponsor(exploreRegistrarB, 10))
		c, err := NewExploreComparison([]string{explorePeerOne}, exploreJune, []*RegistryTransactionsReport{report})
		require.NoError(t, err)
		assertExploreRows(t, []exploreRow{
			{1, exploreRegistrarA, []int64{10}, 10, "33.33%", "1/1"},
			{2, exploreRegistrarB, []int64{10}, 10, "33.33%", "1/1"},
			{3, exploreRegistrarC, []int64{10}, 10, "33.33%", "1/1"},
		}, c.Rows)
	})

	t.Run("the concentration covers five registrars when there are more", func(t *testing.T) {
		known := func(int) bool { return true }
		var rows []RegistryReportRow
		for id := 1001; id <= 1007; id++ {
			rows = append(rows, RegistryReportRow{IANAID: id, TotalDomains: int64(id - 1000)}) // 1..7, sum 28
		}
		report, err := NewRegistryTransactionsReport(explorePeerOne, exploreJune, 28, rows, known)
		require.NoError(t, err)
		c, err := NewExploreComparison([]string{explorePeerOne}, exploreJune, []*RegistryTransactionsReport{report})
		require.NoError(t, err)
		assert.Equal(t, 7, c.SponsoringRegistrars)
		assert.Equal(t, ExploreConcentration{Included: 5, Domains: 25, Share: NewExploreShare(25, 28)}, c.TopFive)
		assert.Equal(t, "89.29%", c.TopFive.Share.String())
	})

	t.Run("with no sponsored domains every share is unavailable, and the zeros stay", func(t *testing.T) {
		report := exploreReport(t, explorePeerOne, exploreJune, exploreSponsor(exploreRegistrarA, 0),
			RegistryReportRow{IANAID: 9999, ReportedName: "Registry", TotalDomains: 4})
		c, err := NewExploreComparison([]string{explorePeerOne}, exploreJune, []*RegistryTransactionsReport{report})
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonComplete, c.Status, "a month with no sponsors is an answer, not a missing one")
		assert.Zero(t, c.SponsoredDomains)
		assert.Zero(t, c.SponsoringRegistrars)
		require.Len(t, c.Rows, 1)
		assert.Equal(t, "Unavailable", c.Rows[0].Share.String())
		assert.Equal(t, ExploreCell{Reported: true}, c.Rows[0].PerTLD[0])
		assert.Equal(t, ExploreConcentration{}, c.TopFive)
		assert.Equal(t, "Unavailable", c.TopFive.Share.String())
		assert.Equal(t, ExploreReconciliation{ReportedTotal: 4, ExcludedDomains: 4, Reconciles: true}, c.Reconciliation)
	})

	t.Run("a registrar one report does not list has an unreported 0 there", func(t *testing.T) {
		one := exploreReport(t, explorePeerOne, exploreJune, exploreSponsor(exploreRegistrarA, 5))
		two := exploreReport(t, explorePeerTwo, exploreJune, exploreSponsor(exploreRegistrarB, 5))
		c, err := NewExploreComparison([]string{explorePeerOne, explorePeerTwo}, exploreJune, []*RegistryTransactionsReport{one, two})
		require.NoError(t, err)
		assert.Equal(t, []ExploreCell{{Domains: 5, Reported: true}, {}}, c.Rows[0].PerTLD)
		assert.Equal(t, "1/2", c.Rows[0].PeerCoverage.String())
	})

	t.Run("excluded volumes are summed by class across the selection", func(t *testing.T) {
		one := exploreReport(t, explorePeerOne, exploreJune, exploreSponsor(exploreRegistrarA, 5),
			RegistryReportRow{IANAID: 9998, TotalDomains: 97}, RegistryReportRow{IANAID: 9999, TotalDomains: 1},
			RegistryReportRow{IANAID: 9997, TotalDomains: 1}, RegistryReportRow{IANAID: 1, ReportedName: "Server"})
		two := exploreReport(t, explorePeerTwo, exploreJune, exploreSponsor(exploreRegistrarA, 5),
			RegistryReportRow{IANAID: 9994, TotalDomains: 2}, RegistryReportRow{IANAID: 9995}, RegistryReportRow{IANAID: 9996}, RegistryReportRow{IANAID: 9997, TotalDomains: 1})
		c, err := NewExploreComparison([]string{explorePeerOne, explorePeerTwo}, exploreJune, []*RegistryTransactionsReport{one, two})
		require.NoError(t, err)
		assert.Equal(t, []ExploreExcludedVolume{
			{Class: RegistryReportRowRegistry, Domains: 100, Rows: 3},
			{Class: RegistryReportRowTest, Domains: 0, Rows: 2},
			{Class: RegistryReportRowMonitoring, Domains: 2, Rows: 2},
			{Class: RegistryReportRowUnidentified, Domains: 0, Rows: 1},
		}, c.Excluded)
		assert.Equal(t, ExploreReconciliation{ReportedTotal: 112, EligibleDomains: 10, ExcludedDomains: 102, Reconciles: true}, c.Reconciliation)
		assert.Len(t, c.Rows, 1, "no excluded ID is a row of the ranking")
	})

	t.Run("a quarantined report makes the month unavailable", func(t *testing.T) {
		bad, err := NewRegistryTransactionsReport(explorePeerTwo, exploreJune, 41, []RegistryReportRow{exploreSponsor(exploreRegistrarB, 35), exploreSponsor(exploreRegistrarC, 5)}, exploreKnown)
		require.NoError(t, err)
		require.True(t, bad.Quarantine())
		c, err := NewExploreComparison([]string{explorePeerOne, explorePeerTwo}, exploreJune, []*RegistryTransactionsReport{explorePeerOneJune(t), bad})
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonUnavailable, c.Status)
		assert.Equal(t, ExploreReasonReportQuarantined, c.Reason)
		assert.Empty(t, c.Rows)
	})

	t.Run("a report that does not add up and says nothing about it is not used either", func(t *testing.T) {
		// As read back from storage without its problems, not built by
		// the constructor.
		silent := &RegistryTransactionsReport{TLD: explorePeerTwo, Month: exploreJune, ReportedTotal: 90, RowTotal: 87,
			Rows: []RegistryReportRow{{IANAID: exploreRegistrarB, TotalDomains: 87, Class: RegistryReportRowSponsor}}}
		require.False(t, silent.Quarantine())
		c, err := NewExploreComparison([]string{explorePeerOne, explorePeerTwo}, exploreJune, []*RegistryTransactionsReport{explorePeerOneJune(t), silent})
		require.NoError(t, err)
		assert.Equal(t, ExploreComparisonUnavailable, c.Status)
		assert.Equal(t, ExploreReasonReportQuarantined, c.Reason)
	})

	t.Run("a row of a class this version does not know is listed as unidentified", func(t *testing.T) {
		report := &RegistryTransactionsReport{TLD: explorePeerOne, Month: exploreJune, ReportedTotal: 12, RowTotal: 12, Rows: []RegistryReportRow{
			{IANAID: exploreRegistrarA, TotalDomains: 5, Class: RegistryReportRowSponsor},
			{IANAID: 9000, TotalDomains: 4, Class: "escrow"},
			{IANAID: 9001, TotalDomains: 3},
		}}
		c, err := NewExploreComparison([]string{explorePeerOne}, exploreJune, []*RegistryTransactionsReport{report})
		require.NoError(t, err)
		assert.Equal(t, ExploreExcludedVolume{Class: RegistryReportRowUnidentified, Domains: 7, Rows: 2}, c.Excluded[3])
		var listed int64
		for _, volume := range c.Excluded {
			listed += volume.Domains
		}
		assert.Equal(t, c.Reconciliation.ExcludedDomains, listed, "the classes listed add up to what is excluded")
		assert.True(t, c.Reconciliation.Reconciles)
	})

	t.Run("the reason is the first selected TLD's, and every TLD has its own", func(t *testing.T) {
		bad, err := NewRegistryTransactionsReport(explorePeerTwo, exploreJune, 41, []RegistryReportRow{exploreSponsor(exploreRegistrarB, 35)}, exploreKnown)
		require.NoError(t, err)
		c, err := NewExploreComparison([]string{"peerthree", explorePeerTwo}, exploreJune, []*RegistryTransactionsReport{bad, nil})
		require.NoError(t, err)
		assert.Equal(t, ExploreReasonReportMissing, c.Reason)
		assert.Equal(t, []ExploreTLDResult{
			{TLD: "peerthree", Reason: ExploreReasonReportMissing},
			{TLD: explorePeerTwo, Reason: ExploreReasonReportQuarantined},
		}, c.TLDs)
	})

	t.Run("the selection is normalised, kept in order and counted once", func(t *testing.T) {
		reports := []*RegistryTransactionsReport{explorePeerOneJune(t), explorePeerTwoJune(t, 35)}
		c, err := NewExploreComparison([]string{".PeerTwo", "peerone", "PEERTWO."}, exploreJune, reports)
		require.NoError(t, err)
		assert.Equal(t, []string{explorePeerTwo, explorePeerOne}, c.Selection)
		assert.Equal(t, int64(120), c.SponsoredDomains, "a TLD named twice is summed once")
		assert.Equal(t, []int64{35, 30}, []int64{c.Rows[0].PerTLD[0].Domains, c.Rows[0].PerTLD[1].Domains}, "cells follow the selection's order")
	})

	t.Run("refused", func(t *testing.T) {
		reports := []*RegistryTransactionsReport{explorePeerOneJune(t)}

		_, err := NewExploreComparison(nil, exploreJune, reports)
		assert.ErrorIs(t, err, ErrExploreSelectionInvalid, "nothing selected")

		_, err = NewExploreComparison([]string{"a", "b", "c", "d", "e", "f"}, exploreJune, reports)
		assert.ErrorIs(t, err, ErrExploreSelectionInvalid, "six TLDs")

		_, err = NewExploreComparison([]string{"co.uk"}, exploreJune, reports)
		assert.ErrorIs(t, err, ErrExploreSelectionInvalid, "not a TLD")
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid)

		_, err = NewExploreComparison([]string{explorePeerOne}, ReportMonth{}, reports)
		assert.ErrorIs(t, err, ErrReportMonthInvalid)

		_, err = NewExploreComparison([]string{explorePeerOne}, exploreJune, []*RegistryTransactionsReport{explorePeerOneJune(t), explorePeerOneJune(t)})
		assert.ErrorIs(t, err, ErrExploreReportAmbiguous, "two versions of one report")
	})
}

func TestExploreComparison_JSON(t *testing.T) {
	reports := []*RegistryTransactionsReport{explorePeerOneJune(t)}

	t.Run("an unavailable comparison carries no count at all", func(t *testing.T) {
		c, err := NewExploreComparison([]string{explorePeerOne, explorePeerTwo}, exploreJune, reports)
		require.NoError(t, err)
		out, err := json.Marshal(c)
		require.NoError(t, err)
		assert.JSONEq(t, `{
			"selection": ["peerone", "peertwo"], "month": "2026-06", "status": "unavailable", "reason": "report_missing",
			"tlds": [{"tld": "peerone", "available": true}, {"tld": "peertwo", "available": false, "reason": "report_missing"}]
		}`, string(out), "a count that was not calculated is absent, not 0")
	})

	t.Run("a complete one carries its counts, zeros included, and each share rounded", func(t *testing.T) {
		c, err := NewExploreComparison([]string{explorePeerOne}, exploreJune, reports)
		require.NoError(t, err)
		out, err := json.Marshal(c)
		require.NoError(t, err)
		var got struct {
			Status           string `json:"status"`
			SponsoredDomains *int64 `json:"sponsoredDomains"`
			Rows             []struct {
				IANAID           int    `json:"ianaId"`
				SponsoredDomains *int64 `json:"sponsoredDomains"`
				Share            struct {
					Available   bool   `json:"available"`
					BasisPoints *int64 `json:"basisPoints"`
					Percent     string `json:"percent"`
				} `json:"share"`
			} `json:"rows"`
			Excluded []struct {
				Domains *int64 `json:"domains"`
			} `json:"excluded"`
		}
		require.NoError(t, json.Unmarshal(out, &got))
		assert.Equal(t, "complete", got.Status)
		require.NotNil(t, got.SponsoredDomains)
		assert.Equal(t, int64(80), *got.SponsoredDomains)
		require.Len(t, got.Rows, 3)
		assert.Equal(t, "62.50%", got.Rows[0].Share.Percent)
		require.NotNil(t, got.Rows[0].Share.BasisPoints)
		assert.Equal(t, int64(6250), *got.Rows[0].Share.BasisPoints)
		require.NotNil(t, got.Rows[2].SponsoredDomains, "C's reported 0 is written")
		assert.Zero(t, *got.Rows[2].SponsoredDomains)
		assert.Equal(t, "0.00%", got.Rows[2].Share.Percent)
		require.Len(t, got.Excluded, 4)
		require.NotNil(t, got.Excluded[0].Domains, "and so is an excluded volume of 0")
	})

	t.Run("an unavailable share has no rounded value", func(t *testing.T) {
		out, err := json.Marshal(NewExploreShare(5, 0))
		require.NoError(t, err)
		assert.JSONEq(t, `{"available": false, "numerator": 0, "denominator": 0}`, string(out))
		out, err = json.Marshal(NewExploreShare(0, 120))
		require.NoError(t, err)
		assert.JSONEq(t, `{"available": true, "numerator": 0, "denominator": 120, "basisPoints": 0, "percent": "0.00%"}`, string(out))
	})
}

func TestExploreShare(t *testing.T) {
	for _, tc := range []struct {
		numerator, denominator int64
		want                   string
	}{
		{65, 120, "54.17%"}, {50, 120, "41.67%"}, {5, 120, "4.17%"},
		{50, 80, "62.50%"}, {55, 110, "50.00%"},
		{0, 120, "0.00%"}, {120, 120, "100.00%"},
		{1, 3, "33.33%"}, {2, 3, "66.67%"},
		{1, 20000, "0.01%"}, // exactly half a basis point rounds up
		{1, 20001, "0.00%"},
		{0, 0, "Unavailable"}, {5, 0, "Unavailable"},
	} {
		assert.Equal(t, tc.want, NewExploreShare(tc.numerator, tc.denominator).String(), "%d of %d", tc.numerator, tc.denominator)
	}
	_, ok := NewExploreShare(0, 0).BasisPoints()
	assert.False(t, ok)
	assert.Equal(t, ExploreShare{}, NewExploreShare(5, 0), "an unavailable share carries no counts")
}
