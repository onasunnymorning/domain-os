package reference

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var (
	transactionsJuly   = entities.ReportMonth{Year: 2026, Month: time.July}
	transactionsAugust = entities.ReportMonth{Year: 2026, Month: time.August}
)

// transactionsDirectory stands for IANA's registrar list as it was on
// 2026-12-21, when every IANA ID in the four fixtures was checked against
// it: all are registrars (accredited or terminated) but the reserved
// reporting IDs and ID 1, which IANA lists as "Reserved".
func transactionsDirectory(ianaID int) bool { return ianaID != 1 }

func transactionsFixture(t *testing.T, tld string, month entities.ReportMonth) []byte {
	t.Helper()
	body, err := os.ReadFile(fmt.Sprintf("testdata/%s-transactions-%s-en.csv", tld, month.Compact()))
	require.NoError(t, err)
	return body
}

func parseTransactionsFixture(t *testing.T, tld string, month entities.ReportMonth) *entities.RegistryTransactionsReport {
	t.Helper()
	report, err := ParseRegistryTransactions(transactionsFixture(t, tld, month), tld, month, transactionsDirectory)
	require.NoError(t, err)
	return report
}

// transactionsClassTotals sums a report's rows by class.
func transactionsClassTotals(report *entities.RegistryTransactionsReport) (domains map[entities.RegistryReportRowClass]int64, rows map[entities.RegistryReportRowClass]int) {
	domains, rows = map[entities.RegistryReportRowClass]int64{}, map[entities.RegistryReportRowClass]int{}
	for _, row := range report.Rows {
		domains[row.Class] += row.TotalDomains
		rows[row.Class]++
	}
	return domains, rows
}

func TestParseRegistryTransactions_RealFiles(t *testing.T) {
	const (
		sponsor      = entities.RegistryReportRowSponsor
		registry     = entities.RegistryReportRowRegistry
		test         = entities.RegistryReportRowTest
		monitoring   = entities.RegistryReportRowMonitoring
		unidentified = entities.RegistryReportRowUnidentified
	)
	for _, tc := range []struct {
		tld           string
		month         entities.ReportMonth
		reportedTotal int64
		domains       map[entities.RegistryReportRowClass]int64
		rows          map[entities.RegistryReportRowClass]int
	}{
		{"accountants", transactionsJuly, 1796,
			map[entities.RegistryReportRowClass]int64{sponsor: 1792, registry: 3, test: 0, monitoring: 1},
			map[entities.RegistryReportRowClass]int{sponsor: 1647, registry: 2, test: 2, monitoring: 1}},
		{"accountants", transactionsAugust, 1807,
			map[entities.RegistryReportRowClass]int64{sponsor: 1803, registry: 3, test: 0, monitoring: 1},
			map[entities.RegistryReportRowClass]int{sponsor: 1652, registry: 2, test: 2, monitoring: 1}},
		{"accountant", transactionsJuly, 1476,
			map[entities.RegistryReportRowClass]int64{sponsor: 1377, registry: 98, monitoring: 1, unidentified: 0},
			map[entities.RegistryReportRowClass]int{sponsor: 195, registry: 2, monitoring: 1, unidentified: 1}},
		{"accountant", transactionsAugust, 1621,
			map[entities.RegistryReportRowClass]int64{sponsor: 1522, registry: 98, monitoring: 1, unidentified: 0},
			map[entities.RegistryReportRowClass]int{sponsor: 197, registry: 2, monitoring: 1, unidentified: 1}},
	} {
		t.Run(tc.tld+" "+tc.month.String(), func(t *testing.T) {
			report := parseTransactionsFixture(t, tc.tld, tc.month)
			assert.Equal(t, tc.tld, report.TLD)
			assert.Equal(t, tc.month, report.Month)
			assert.Equal(t, tc.reportedTotal, report.ReportedTotal, "the Totals row, as ICANN publishes it")
			assert.Equal(t, tc.reportedTotal, report.RowTotal, "and the rows add up to it")
			assert.True(t, report.Reconciles())
			assert.False(t, report.Quarantine(), report.Problems)

			domains, rows := transactionsClassTotals(report)
			assert.Equal(t, tc.domains, domains)
			assert.Equal(t, tc.rows, rows)
			for i, row := range report.Rows {
				assert.NotEqual(t, entities.RegistryReportTotalsName, row.ReportedName, "the Totals row is never a row")
				if i > 0 {
					assert.Less(t, report.Rows[i-1].IANAID, row.IANAID, "rows are by IANA ID, each once")
				}
			}

			again := parseTransactionsFixture(t, tc.tld, tc.month)
			assert.Equal(t, report, again, "parsing the same bytes again gives the same report")
		})
	}

	t.Run("the two registries write the file differently", func(t *testing.T) {
		quoted := transactionsFixture(t, "accountants", transactionsAugust)
		assert.True(t, bytes.HasPrefix(quoted, []byte(`"registrar-name","iana-id",`)), ".accountants quotes every field")
		assert.True(t, bytes.HasPrefix(quoted[bytes.LastIndexByte(quoted, '\n')+1:], []byte(`"Totals","","1807",`)))
		bare := transactionsFixture(t, "accountant", transactionsAugust)
		assert.True(t, bytes.HasPrefix(bare, []byte("registrar-name,iana-id,")), ".accountant quotes only the registrars' names")
		assert.True(t, bytes.HasPrefix(bare[bytes.LastIndexByte(bare, '\n')+1:], []byte("Totals,,1621,")))
		for _, body := range [][]byte{quoted, bare} {
			assert.True(t, bytes.Contains(body, []byte("\r\n")), "both end lines with CRLF")
			assert.False(t, bytes.HasSuffix(body, []byte("\n")), "and leave the last line, the Totals row, without a line end")
		}
	})

	t.Run("the rows that are not registrars", func(t *testing.T) {
		byID := map[int]entities.RegistryReportRow{}
		report := parseTransactionsFixture(t, "accountant", transactionsAugust)
		for _, row := range report.Rows {
			byID[row.IANAID] = row
		}
		assert.Equal(t, entities.RegistryReportRow{IANAID: 9998, ReportedName: "Global Registry Services Limited", TotalDomains: 97, Class: registry}, byID[9998],
			"the registry operator holds 97 of 1,621 under 9998")
		assert.Equal(t, entities.RegistryReportRow{IANAID: 9999, ReportedName: "Global Registry Services Limited", TotalDomains: 1, Class: registry}, byID[9999])
		assert.Equal(t, entities.RegistryReportRow{IANAID: 9997, ReportedName: "ICANN SLA", TotalDomains: 1, Class: monitoring}, byID[9997])
		assert.Equal(t, entities.RegistryReportRow{IANAID: 10007, ReportedName: "Domain The Net Technologies, Ltd.", TotalDomains: 0, Class: sponsor}, byID[10007],
			"10007 is past the reserved block and is an accredited registrar")
		assert.Equal(t, []entities.RegistryReportRow{{IANAID: 1, ReportedName: "Server", TotalDomains: 0, Class: unidentified}}, report.Flagged(),
			"ID 1 is reserved at IANA and has no domains: kept and flagged, and the report is published")

		accountants := parseTransactionsFixture(t, "accountants", transactionsAugust)
		for _, row := range accountants.Rows {
			byID[row.IANAID] = row
		}
		assert.Equal(t, entities.RegistryReportRow{IANAID: 9995, ReportedName: "Pre-Delegation Testing 1", TotalDomains: 0, Class: test}, byID[9995])
		assert.Equal(t, entities.RegistryReportRow{IANAID: 9996, ReportedName: "Pre-Delegation Testing 2", TotalDomains: 0, Class: test}, byID[9996])
		assert.Equal(t, int64(1), byID[10007].TotalDomains, "and in .accountants 10007 sponsors a domain")
		assert.Empty(t, accountants.Flagged())
	})
}

// The first demonstration of Explore: .accountants and .accountant, the
// peers of the .accounting application, in the two months both have.
func TestParseRegistryTransactions_RealComparison(t *testing.T) {
	var reports []*entities.RegistryTransactionsReport
	for _, tld := range []string{"accountants", "accountant"} {
		for _, month := range []entities.ReportMonth{transactionsJuly, transactionsAugust} {
			reports = append(reports, parseTransactionsFixture(t, tld, month))
		}
	}
	type top struct {
		ianaID   int
		perTLD   []int64
		combined int64
		share    string
	}
	leaders := func(c *entities.ExploreComparison) []top {
		var out []top
		for _, row := range c.Rows[:5] {
			per := make([]int64, len(row.PerTLD))
			for i, cell := range row.PerTLD {
				per[i] = cell.Domains
			}
			out = append(out, top{row.IANAID, per, row.SponsoredDomains, row.Share.String()})
		}
		return out
	}

	t.Run(".accountants, August 2026", func(t *testing.T) {
		c, err := entities.NewExploreComparison([]string{"accountants"}, transactionsAugust, reports)
		require.NoError(t, err)
		require.Equal(t, entities.ExploreComparisonComplete, c.Status)
		assert.Equal(t, int64(1803), c.SponsoredDomains)
		assert.Equal(t, 84, c.SponsoringRegistrars)
		assert.Len(t, c.Rows, 1652, "every registrar the report lists, most with no domains")
		assert.Equal(t, []top{
			{146, []int64{290}, 290, "16.08%"},  // GoDaddy.com, LLC
			{1068, []int64{185}, 185, "10.26%"}, // NameCheap, Inc.
			{151, []int64{140}, 140, "7.76%"},   // InterNetX GmbH
			{83, []int64{82}, 82, "4.55%"},      // IONOS SE
			{3882, []int64{79}, 79, "4.38%"},    // Domain Science Kft.
		}, leaders(c))
		assert.Equal(t, "GoDaddy.com, LLC", c.Rows[0].ReportedName)
		assert.Equal(t, entities.ExploreConcentration{Included: 5, Domains: 776, Share: entities.NewExploreShare(776, 1803)}, c.TopFive)
		assert.Equal(t, "43.04%", c.TopFive.Share.String())
		assert.Equal(t, entities.ExploreReconciliation{ReportedTotal: 1807, EligibleDomains: 1803, ExcludedDomains: 4, Reconciles: true}, c.Reconciliation)
	})

	t.Run("both peers, August 2026", func(t *testing.T) {
		c, err := entities.NewExploreComparison([]string{"accountants", "accountant"}, transactionsAugust, reports)
		require.NoError(t, err)
		require.Equal(t, entities.ExploreComparisonComplete, c.Status)
		assert.Equal(t, int64(3325), c.SponsoredDomains)
		assert.Equal(t, 103, c.SponsoringRegistrars)
		assert.Equal(t, []top{
			{146, []int64{290, 203}, 493, "14.83%"},  // GoDaddy.com, LLC
			{1068, []int64{185, 163}, 348, "10.47%"}, // NameCheap, Inc.
			{472, []int64{51, 211}, 262, "7.88%"},    // Dynadot Inc
			{151, []int64{140, 16}, 156, "4.69%"},    // InterNetX GmbH
			{83, []int64{82, 73}, 155, "4.66%"},      // IONOS SE
		}, leaders(c))
		assert.Equal(t, "2/2", c.Rows[0].PeerCoverage.String())
		assert.Equal(t, "42.53%", c.TopFive.Share.String())
		assert.Equal(t, entities.ExploreReconciliation{ReportedTotal: 3428, EligibleDomains: 3325, ExcludedDomains: 103, Reconciles: true}, c.Reconciliation,
			"1,807 + 1,621 reported; 3,325 sponsored by registrars and 103 held under reserved IDs")
		assert.Equal(t, []entities.ExploreExcludedVolume{
			{Class: entities.RegistryReportRowRegistry, Domains: 101, Rows: 4},
			{Class: entities.RegistryReportRowTest, Domains: 0, Rows: 2},
			{Class: entities.RegistryReportRowMonitoring, Domains: 2, Rows: 2},
			{Class: entities.RegistryReportRowUnidentified, Domains: 0, Rows: 1},
		}, c.Excluded)
		assert.Equal(t, []entities.ExploreTLDResult{
			{TLD: "accountants", Available: true, ReportedTotal: 1807, SponsoredDomains: 1803, SponsoringRegistrars: 84, ExcludedDomains: 4},
			{TLD: "accountant", Available: true, ReportedTotal: 1621, SponsoredDomains: 1522, SponsoringRegistrars: 81, ExcludedDomains: 99},
		}, c.TLDs)
	})

	t.Run("the month changes the ranking", func(t *testing.T) {
		july, err := entities.NewExploreComparison([]string{"accountant"}, transactionsJuly, reports)
		require.NoError(t, err)
		august, err := entities.NewExploreComparison([]string{"accountant"}, transactionsAugust, reports)
		require.NoError(t, err)
		assert.Equal(t, top{146, []int64{198}, 198, "14.38%"}, leaders(july)[0], "GoDaddy leads .accountant in July")
		assert.Equal(t, top{472, []int64{60}, 60, "4.36%"}, leaders(july)[4], "with Dynadot fifth, at 60")
		assert.Equal(t, top{472, []int64{211}, 211, "13.86%"}, leaders(august)[0], "and Dynadot first in August, at 211")
	})

	t.Run("a month one peer lacks is unavailable", func(t *testing.T) {
		september := entities.ReportMonth{Year: 2026, Month: time.September}
		c, err := entities.NewExploreComparison([]string{"accountants", "accountant"}, september, reports)
		require.NoError(t, err)
		assert.Equal(t, entities.ExploreComparisonUnavailable, c.Status)
		assert.Equal(t, entities.ExploreReasonReportMissing, c.Reason)
	})
}

// transactionsFile builds a report file in .accountant's style from rows
// of name, IANA ID and total-domains; the other 36 counts are 0.
func transactionsFile(rows ...[3]string) []byte {
	var b strings.Builder
	b.WriteString(strings.Join(registryTransactionsHeader, ","))
	b.WriteString("\n")
	for _, row := range rows {
		fmt.Fprintf(&b, "%q,%s,%s%s\n", row[0], row[1], row[2], strings.Repeat(",0", 36))
	}
	return []byte(b.String())
}

func TestParseRegistryTransactions(t *testing.T) {
	june := entities.ReportMonth{Year: 2026, Month: time.June}
	known := func(id int) bool { return id == 100 || id == 200 }
	valid := func() [][3]string {
		return [][3]string{{"Registrar A", "100", "50"}, {"Registrar B", "200", "30"}, {"Registry", "9998", "7"}, {"Totals", "", "87"}}
	}
	parse := func(body []byte) (*entities.RegistryTransactionsReport, error) {
		return ParseRegistryTransactions(body, "peerone", june, known)
	}

	t.Run("a small file", func(t *testing.T) {
		report, err := parse(transactionsFile(valid()...))
		require.NoError(t, err)
		assert.Equal(t, int64(87), report.ReportedTotal)
		assert.Equal(t, []entities.RegistryReportRow{
			{IANAID: 100, ReportedName: "Registrar A", TotalDomains: 50, Class: entities.RegistryReportRowSponsor},
			{IANAID: 200, ReportedName: "Registrar B", TotalDomains: 30, Class: entities.RegistryReportRowSponsor},
			{IANAID: 9998, ReportedName: "Registry", TotalDomains: 7, Class: entities.RegistryReportRowRegistry},
		}, report.Rows)
		assert.False(t, report.Quarantine())
	})

	t.Run("a byte order mark and a Totals row that is not last are read", func(t *testing.T) {
		rows := valid()
		rows[0], rows[3] = rows[3], rows[0]
		report, err := parse(append(append([]byte{}, utf8BOM...), transactionsFile(rows...)...))
		require.NoError(t, err)
		assert.Equal(t, int64(87), report.ReportedTotal)
		assert.Len(t, report.Rows, 3)
	})

	t.Run("rows that do not add up to the Totals row: quarantined", func(t *testing.T) {
		rows := valid()
		rows[3][2] = "90"
		report, err := parse(transactionsFile(rows...))
		require.NoError(t, err, "the file is kept, not refused")
		assert.True(t, report.Quarantine())
		assert.Equal(t, []string{"the rows add up to 87 domains, the Totals row reports 90"}, report.Problems)
	})

	t.Run("domains under an ID IANA does not have as a registrar: quarantined", func(t *testing.T) {
		rows := append([][3]string{{"Who", "4242", "3"}}, valid()...)
		rows[4][2] = "90"
		report, err := parse(transactionsFile(rows...))
		require.NoError(t, err)
		assert.True(t, report.Reconciles())
		assert.True(t, report.Quarantine())
	})

	t.Run("the same ID with no domains: kept and flagged", func(t *testing.T) {
		report, err := parse(transactionsFile(append([][3]string{{"Who", "4242", "0"}}, valid()...)...))
		require.NoError(t, err)
		assert.False(t, report.Quarantine())
		assert.Len(t, report.Flagged(), 1)
	})

	header := strings.Join(registryTransactionsHeader, ",")
	body := string(transactionsFile(valid()...))
	swap := func(old, replacement string) []byte {
		require.Contains(t, body, old)
		return []byte(strings.Replace(body, old, replacement, 1))
	}
	for name, tc := range map[string]struct {
		body []byte
		want error
	}{
		"an empty file":              {nil, entities.ErrRegistryReportHeader},
		"no header":                  {[]byte(strings.TrimPrefix(body, header+"\n")), entities.ErrRegistryReportHeader},
		"a column missing":           {swap(",attempted-adds\n", "\n"), entities.ErrRegistryReportHeader},
		"a column added":             {swap(",attempted-adds\n", ",attempted-adds,new-column\n"), entities.ErrRegistryReportHeader},
		"a column renamed":           {swap("total-domains", "domains"), entities.ErrRegistryReportHeader},
		"two columns swapped":        {swap("total-domains,total-nameservers", "total-nameservers,total-domains"), entities.ErrRegistryReportHeader},
		"a header in capitals":       {swap("registrar-name", "Registrar-Name"), entities.ErrRegistryReportHeader},
		"another report's header":    {[]byte("operational-registrars,ramp-up-registrars\n1,2\n"), entities.ErrRegistryReportHeader},
		"no Totals row":              {swap("\"Totals\",,87"+strings.Repeat(",0", 36)+"\n", ""), entities.ErrRegistryReportTotals},
		"two Totals rows":            {[]byte(body + "Totals,,87" + strings.Repeat(",0", 36) + "\n"), entities.ErrRegistryReportTotals},
		"a row with no ID":           {swap(`"Registrar B",200,`, `"Registrar B",,`), entities.ErrRegistryReportRowInvalid},
		"an ID that is not a number": {swap(`"Registrar B",200,`, `"Registrar B",2OO,`), entities.ErrRegistryReportRowInvalid},
		"an ID of 0":                 {swap(`"Registrar B",200,`, `"Registrar B",0,`), entities.ErrRegistryReportRowInvalid},
		"a negative ID":              {swap(`"Registrar B",200,`, `"Registrar B",-200,`), entities.ErrRegistryReportRowInvalid},
		"an ID listed twice":         {swap(`"Registrar B",200,`, `"Registrar B",100,`), entities.ErrRegistryReportDuplicateRegistrar},
		"a negative count":           {swap(",200,30,", ",200,-30,"), entities.ErrRegistryReportRowInvalid},
		"a fractional count":         {swap(",200,30,", ",200,30.5,"), entities.ErrRegistryReportRowInvalid},
		"a count with a separator":   {swap(",200,30,", `,200,"1,030",`), entities.ErrRegistryReportRowInvalid},
		"a count with a sign":        {swap(",200,30,", ",200,+30,"), entities.ErrRegistryReportRowInvalid},
		"an empty count":             {swap(",200,30,", ",200,,"), entities.ErrRegistryReportRowInvalid},
		"a count too long":           {swap(",200,30,", ",200,1234567890123,"), entities.ErrRegistryReportRowInvalid},
		"a negative count in a column that is not kept": {swap(",200,30,0,", ",200,30,-1,"), entities.ErrRegistryReportRowInvalid},
		"a negative reported total":                     {swap(",,87,", ",,-87,"), entities.ErrRegistryReportRowInvalid},
		"a short row":                                   {swap(`"Registrar B",200,30,0,`, `"Registrar B",200,30,`), entities.ErrRegistryReportRowInvalid},
		"a long row":                                    {swap(`"Registrar B",200,30,`, `"Registrar B",200,30,0,`), entities.ErrRegistryReportRowInvalid},
		"a quote left open":                             {swap(`"Registrar B"`, `"Registrar B`), entities.ErrReferenceMalformed},
		"bytes that are not UTF-8":                      {swap("Registrar B", "Registrar \xff"), entities.ErrReferenceMalformed},
		"a file over the limit":                         {bytes.Repeat([]byte("x"), entities.RegistryReportMaxBytes+1), entities.ErrReferenceResponseLarge},
	} {
		t.Run("refused: "+name, func(t *testing.T) {
			report, err := parse(tc.body)
			assert.ErrorIs(t, err, tc.want)
			assert.Nil(t, report)
		})
	}

	t.Run("refused: a TLD or month that is not one", func(t *testing.T) {
		_, err := ParseRegistryTransactions(transactionsFile(valid()...), "co.uk", june, known)
		assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		_, err = ParseRegistryTransactions(transactionsFile(valid()...), "peerone", entities.ReportMonth{}, known)
		assert.ErrorIs(t, err, entities.ErrReportMonthInvalid)
	})
}
