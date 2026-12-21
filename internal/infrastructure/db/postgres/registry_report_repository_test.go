package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The acceptance fixture of the Explore brief (section 4), as files:
// Peer One has A 50, B 30, C 0; Peer Two has A 0, B 35, C 5.
const (
	reportRegistrarA = 100
	reportRegistrarB = 200
	reportRegistrarC = 300
	reportPeerOne    = "peerone"
	reportPeerTwo    = "peertwo"
)

var (
	reportMay  = entities.ReportMonth{Year: 2026, Month: time.May}
	reportJune = entities.ReportMonth{Year: 2026, Month: time.June}
	reportJuly = entities.ReportMonth{Year: 2026, Month: time.July}
	reportAug  = entities.ReportMonth{Year: 2026, Month: time.August}
)

func reportFixture(t *testing.T, tld string, month entities.ReportMonth) []byte {
	t.Helper()
	body, err := os.ReadFile(fmt.Sprintf("../../reference/testdata/%s-transactions-%s-en.csv", tld, month.Compact()))
	require.NoError(t, err)
	return body
}

// reportFile writes a transactions report with the real header, the given
// total-domains per IANA ID and a Totals row reporting total.
func reportFile(t *testing.T, total int64, domains ...[2]int64) []byte {
	t.Helper()
	real := reportFixture(t, "accountant", reportAug)
	header, _, found := bytes.Cut(real, []byte("\r\n"))
	require.True(t, found)
	columns := bytes.Count(header, []byte(",")) + 1
	zeros := strings.Repeat(",0", columns-3)
	var b bytes.Buffer
	b.Write(header)
	b.WriteString("\r\n")
	for _, d := range domains {
		fmt.Fprintf(&b, "\"Registrar %d, Inc.\",%d,%d%s\r\n", d[0], d[0], d[1], zeros)
	}
	fmt.Fprintf(&b, "Totals,,%d%s", total, zeros)
	return b.Bytes()
}

func peerOneJune(t *testing.T) []byte {
	return reportFile(t, 80, [2]int64{reportRegistrarA, 50}, [2]int64{reportRegistrarB, 30}, [2]int64{reportRegistrarC, 0})
}

func peerTwoJune(t *testing.T, b int64) []byte {
	return reportFile(t, b+5, [2]int64{reportRegistrarA, 0}, [2]int64{reportRegistrarB, b}, [2]int64{reportRegistrarC, 5})
}

// reportDirectory stands for IANA's list: every ID is a registrar but 1,
// which IANA has as Reserved (see the parser's tests).
func reportDirectory(ianaID int) bool { return ianaID != 1 }

func receiveReport(t *testing.T, body []byte, tld string, month entities.ReportMonth) *entities.ReceivedRegistryReport {
	t.Helper()
	report, err := reference.ParseRegistryTransactions(body, tld, month, reportDirectory)
	require.NoError(t, err)
	received, err := entities.NewReceivedRegistryReport(report, body,
		fmt.Sprintf("https://www.icann.org/sites/default/files/mrr/%s/%s-transactions-%s-en.csv", tld, tld, month.Compact()),
		time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), reference.RegistryTransactionsParserVersion)
	require.NoError(t, err)
	return received
}

// reportTables counts the rows of the three tables, to show what a call
// did not write.
func reportTables(t *testing.T, db *gorm.DB) [3]int64 {
	t.Helper()
	var n [3]int64
	for i, model := range []interface{}{&RegistryReportFileRecord{}, &RegistryReportFactRecord{}, &RegistryReportOriginalRecord{}} {
		require.NoError(t, db.Model(model).Count(&n[i]).Error)
	}
	return n
}

// TestRegistryReportRepository runs the versioned report store against the
// migrated test database, inside a transaction that is rolled back. Every
// comparison is made by entities.NewExploreComparison from what the
// repository returns, as the service will make it.
func TestRegistryReportRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewRegistryReportRepository(tx)
	for _, model := range []interface{}{&RegistryReportOriginalRecord{}, &RegistryReportFactRecord{}, &RegistryReportFileRecord{}} {
		require.NoError(t, deleteAll(tx, model))
	}
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	peers := []string{reportPeerOne, reportPeerTwo}

	store := func(t *testing.T, body []byte, tld string, month entities.ReportMonth, at time.Time) *entities.RegistryReportStored {
		t.Helper()
		stored, err := repo.Store(ctx, receiveReport(t, body, tld, month), at)
		require.NoError(t, err)
		return stored
	}
	compare := func(t *testing.T, selection []string, month entities.ReportMonth) *entities.ExploreComparison {
		t.Helper()
		published, err := repo.PublishedTransactionsReports(ctx, selection, month)
		require.NoError(t, err)
		c, err := entities.NewExploreComparison(selection, month, entities.RegistryReportsOf(published))
		require.NoError(t, err)
		return c
	}
	// juneOf asserts the June comparison of the two peers: the combined
	// sponsored domains, and registrar B's count and share.
	juneOf := func(t *testing.T, total, b int64, share string) {
		t.Helper()
		c := compare(t, peers, reportJune)
		require.Equal(t, entities.ExploreComparisonComplete, c.Status, c.Reason)
		assert.Equal(t, total, c.SponsoredDomains)
		for _, row := range c.Rows {
			if row.IANAID == reportRegistrarB {
				assert.Equal(t, b, row.SponsoredDomains)
				assert.Equal(t, share, row.Share.String())
				return
			}
		}
		t.Fatal("registrar B is not in the comparison")
	}
	coverageOf := func(t *testing.T, tld string, month entities.ReportMonth) entities.RegistryReportCoverage {
		t.Helper()
		coverage, err := repo.Coverage(ctx, []string{tld})
		require.NoError(t, err)
		for _, c := range coverage {
			if c.Month == month {
				return c
			}
		}
		t.Fatalf("no coverage for %s %s", tld, month)
		return entities.RegistryReportCoverage{}
	}
	states := func(c entities.RegistryReportCoverage) []entities.RegistryReportFileState {
		out := []entities.RegistryReportFileState{}
		for _, v := range c.Versions {
			out = append(out, v.State)
		}
		return out
	}

	var peerOne, first, corrected *entities.RegistryReportStored

	t.Run("nothing stored: nothing published, no coverage", func(t *testing.T) {
		reports, err := repo.PublishedTransactionsReports(ctx, peers, reportJune)
		require.NoError(t, err)
		assert.Empty(t, reports)
		coverage, err := repo.Coverage(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, coverage)
	})

	t.Run("a first valid file is version 1, published, with its rows and its bytes", func(t *testing.T) {
		body := peerOneJune(t)
		peerOne = store(t, body, reportPeerOne, reportJune, at)
		require.True(t, peerOne.Created)
		assert.Nil(t, peerOne.Superseded)
		f := peerOne.File
		sum := sha256.Sum256(body)
		assert.NotZero(t, f.ID)
		assert.Equal(t, 1, f.Version)
		assert.Equal(t, entities.RegistryReportFilePublished, f.State)
		assert.Equal(t, hex.EncodeToString(sum[:]), f.SHA256)
		assert.Equal(t, int64(len(body)), f.ByteSize)
		assert.Equal(t, int64(80), f.ReportedTotal)
		assert.Equal(t, int64(80), f.RowTotal)
		assert.Equal(t, reference.RegistryTransactionsParserVersion, f.ParserVersion)
		require.NotNil(t, f.PublishedAt)
		assert.True(t, at.Equal(*f.PublishedAt))

		c := coverageOf(t, reportPeerOne, reportJune)
		require.NotNil(t, c.Published)
		assert.Equal(t, f, *c.Published, "what is read back is what was stored")
		assert.Equal(t, entities.RegistryReportFilePublished, c.State)

		original, err := repo.Original(ctx, f.ID)
		require.NoError(t, err)
		assert.Equal(t, body, original, "the bytes are kept as received")

		reports, err := repo.PublishedTransactionsReports(ctx, []string{".PeerOne"}, reportJune)
		require.NoError(t, err)
		require.Len(t, reports, 1)
		assert.Equal(t, f, reports[0].File, "the report comes with the version it was read from")
		assert.Equal(t, &entities.RegistryTransactionsReport{TLD: reportPeerOne, Month: reportJune, ReportedTotal: 80, RowTotal: 80, Rows: []entities.RegistryReportRow{
			{IANAID: reportRegistrarA, ReportedName: "Registrar 100, Inc.", TotalDomains: 50, Class: entities.RegistryReportRowSponsor},
			{IANAID: reportRegistrarB, ReportedName: "Registrar 200, Inc.", TotalDomains: 30, Class: entities.RegistryReportRowSponsor},
			{IANAID: reportRegistrarC, ReportedName: "Registrar 300, Inc.", TotalDomains: 0, Class: entities.RegistryReportRowSponsor},
		}}, reports[0].Report, "a registrar reported with no domains is a stored row")
	})

	t.Run("the same file again is a no-op", func(t *testing.T) {
		before := reportTables(t, tx)
		again := store(t, peerOneJune(t), reportPeerOne, reportJune, at.Add(time.Hour))
		assert.False(t, again.Created)
		assert.Nil(t, again.Superseded)
		assert.Equal(t, peerOne.File, again.File, "the stored version is returned as it was, its publication time included")
		assert.Equal(t, before, reportTables(t, tx), "nothing is written")
		assert.Equal(t, []entities.RegistryReportFileState{entities.RegistryReportFilePublished}, states(coverageOf(t, reportPeerOne, reportJune)))
	})

	t.Run("Peer Two withheld: its May report does not make June available", func(t *testing.T) {
		store(t, reportFile(t, 38, [2]int64{reportRegistrarB, 34}, [2]int64{reportRegistrarC, 4}), reportPeerTwo, reportMay, at)
		c := compare(t, peers, reportJune)
		assert.Equal(t, entities.ExploreComparisonUnavailable, c.Status)
		assert.Equal(t, entities.ExploreReasonReportMissing, c.Reason)
		assert.Zero(t, c.SponsoredDomains, "no number is given, Peer One's included")
		assert.Empty(t, c.Rows)
		require.Len(t, c.TLDs, 2)
		assert.True(t, c.TLDs[0].Available)
		assert.False(t, c.TLDs[1].Available)
		assert.Equal(t, entities.ExploreReasonReportMissing, c.TLDs[1].Reason)
	})

	t.Run("Peer Two with B at 35: 120 combined, B at 54.17%", func(t *testing.T) {
		first = store(t, peerTwoJune(t, 35), reportPeerTwo, reportJune, at)
		require.True(t, first.Created)
		assert.Equal(t, 1, first.File.Version, "versions count per TLD and month: May's is another report")
		juneOf(t, 120, 65, "54.17%")
	})

	t.Run("corrected with B at 25: version 2 is published, version 1 superseded, 110 combined and B at 50%", func(t *testing.T) {
		corrected = store(t, peerTwoJune(t, 25), reportPeerTwo, reportJune, at.Add(24*time.Hour))
		require.True(t, corrected.Created)
		assert.Equal(t, 2, corrected.File.Version)
		assert.Equal(t, entities.RegistryReportFilePublished, corrected.File.State)
		require.NotNil(t, corrected.Superseded)
		assert.Equal(t, first.File.ID, corrected.Superseded.ID)

		c := coverageOf(t, reportPeerTwo, reportJune)
		assert.Equal(t, []entities.RegistryReportFileState{entities.RegistryReportFileSuperseded, entities.RegistryReportFilePublished}, states(c))
		require.NotNil(t, c.Versions[0].SupersededBy)
		assert.Equal(t, corrected.File.ID, *c.Versions[0].SupersededBy)
		require.NotNil(t, c.Versions[0].PublishedAt)
		assert.True(t, at.Equal(*c.Versions[0].PublishedAt), "when it was published stays on the superseded version")
		assert.Equal(t, corrected.File, *c.Published)
		juneOf(t, 110, 55, "50.00%")
	})

	t.Run("the correction again changes nothing, and neither does the version it replaced", func(t *testing.T) {
		before := reportTables(t, tx)
		covered := coverageOf(t, reportPeerTwo, reportJune)

		again := store(t, peerTwoJune(t, 25), reportPeerTwo, reportJune, at.Add(48*time.Hour))
		assert.False(t, again.Created)
		assert.Equal(t, corrected.File, again.File)

		// The superseded bytes arriving again are not a new version and do
		// not put the old numbers back: the result says they are superseded.
		old := store(t, peerTwoJune(t, 35), reportPeerTwo, reportJune, at.Add(48*time.Hour))
		assert.False(t, old.Created)
		assert.Equal(t, entities.RegistryReportFileSuperseded, old.File.State)

		assert.Equal(t, before, reportTables(t, tx))
		assert.Equal(t, covered, coverageOf(t, reportPeerTwo, reportJune))
		juneOf(t, 110, 55, "50.00%")
	})

	t.Run("a file that does not add up is quarantined and does not replace the published version", func(t *testing.T) {
		// B at 20 and a Totals row that still reports 30.
		body := reportFile(t, 30, [2]int64{reportRegistrarA, 0}, [2]int64{reportRegistrarB, 20}, [2]int64{reportRegistrarC, 5})
		bad := store(t, body, reportPeerTwo, reportJune, at.Add(72*time.Hour))
		require.True(t, bad.Created)
		assert.Equal(t, 3, bad.File.Version)
		assert.Equal(t, entities.RegistryReportFileQuarantined, bad.File.State)
		assert.Nil(t, bad.Superseded)
		assert.Nil(t, bad.File.PublishedAt)
		assert.Equal(t, int64(30), bad.File.ReportedTotal)
		assert.Equal(t, int64(25), bad.File.RowTotal)
		require.Len(t, bad.File.Problems, 1)
		assert.Contains(t, bad.File.Problems[0], "add up to 25")

		c := coverageOf(t, reportPeerTwo, reportJune)
		assert.Equal(t, []entities.RegistryReportFileState{entities.RegistryReportFileSuperseded, entities.RegistryReportFilePublished, entities.RegistryReportFileQuarantined}, states(c))
		assert.Equal(t, entities.RegistryReportFilePublished, c.State)
		assert.Equal(t, corrected.File, *c.Published)
		assert.Equal(t, bad.File, c.Versions[2], "the problems are stored with the version")
		juneOf(t, 110, 55, "50.00%")

		original, err := repo.Original(ctx, bad.File.ID)
		require.NoError(t, err)
		assert.Equal(t, body, original, "what was received is kept for whoever looks into it")

		_, err = repo.Withdraw(ctx, bad.File.ID, at)
		assert.ErrorIs(t, err, entities.ErrRegistryReportFileTransition, "only a published version is withdrawn")
	})

	t.Run("domains under an ID that is not a registrar: quarantined, and the month has no published version", func(t *testing.T) {
		bad := store(t, reportFile(t, 12, [2]int64{reportRegistrarA, 10}, [2]int64{1, 2}), "peerthree", reportJune, at)
		assert.Equal(t, entities.RegistryReportFileQuarantined, bad.File.State)
		c := coverageOf(t, "peerthree", reportJune)
		assert.Nil(t, c.Published)
		assert.Equal(t, entities.RegistryReportFileQuarantined, c.State)

		cmp := compare(t, []string{reportPeerOne, "peerthree"}, reportJune)
		assert.Equal(t, entities.ExploreComparisonUnavailable, cmp.Status, "a quarantined version is never read as a report")

		// A valid file for the month is then the first published version.
		good := store(t, reportFile(t, 10, [2]int64{reportRegistrarA, 10}), "peerthree", reportJune, at)
		assert.Equal(t, 2, good.File.Version)
		assert.Equal(t, entities.RegistryReportFilePublished, good.File.State)
		assert.Nil(t, good.Superseded, "a quarantined version is not superseded: it never was published")
	})

	t.Run("a received report changed by hand is refused, and nothing is written", func(t *testing.T) {
		before := reportTables(t, tx)
		body := reportFile(t, 7, [2]int64{reportRegistrarA, 7})
		changed := map[string]func(r *entities.ReceivedRegistryReport){
			"no state":                  func(r *entities.ReceivedRegistryReport) { r.File.State = "" },
			"a state it never was in":   func(r *entities.ReceivedRegistryReport) { r.File.State = entities.RegistryReportFileSuperseded },
			"another file's digest":     func(r *entities.ReceivedRegistryReport) { r.File.SHA256 = strings.Repeat("0", 64) },
			"other bytes":               func(r *entities.ReceivedRegistryReport) { r.Body = append([]byte{}, r.Body[1:]...) },
			"another TLD than its rows": func(r *entities.ReceivedRegistryReport) { r.File.TLD = "peerfour" },
			"no report":                 func(r *entities.ReceivedRegistryReport) { r.Report = nil },
		}
		for name, change := range changed {
			received := receiveReport(t, body, "peerthree", reportMay)
			change(received)
			_, err := repo.Store(ctx, received, at)
			assert.ErrorIs(t, err, entities.ErrRegistryReportFileInvalid, name)
		}
		assert.Equal(t, before, reportTables(t, tx))
	})

	t.Run("the database refuses a state or a month it could not read back", func(t *testing.T) {
		for column, value := range map[string]string{"state": "deleted", "report_month": "2026-13"} {
			bad := toRegistryReportFileRecord(corrected.File)
			bad.ID, bad.Version, bad.SHA256 = 0, 98, strings.Repeat("1", 64)
			if column == "state" {
				bad.State = value
			} else {
				bad.ReportMonth = value
			}
			err := tx.Transaction(func(sp *gorm.DB) error { return sp.Create(&bad).Error })
			require.Error(t, err, column)
			assert.Contains(t, err.Error(), "chk_reference_registry_report_files_"+column)
		}
	})

	t.Run("the database allows one published version per report", func(t *testing.T) {
		second := toRegistryReportFileRecord(corrected.File)
		second.ID, second.Version, second.SHA256 = 0, 99, strings.Repeat("0", 64)
		err := tx.Transaction(func(sp *gorm.DB) error { return sp.Create(&second).Error })
		require.Error(t, err)
		assert.Contains(t, err.Error(), "uq_reference_registry_report_published")
	})

	t.Run("withdrawing the correction publishes the version it replaced", func(t *testing.T) {
		when := at.Add(96 * time.Hour)
		withdrawn, err := repo.Withdraw(ctx, corrected.File.ID, when)
		require.NoError(t, err)
		assert.Equal(t, entities.RegistryReportFileWithdrawn, withdrawn.File.State)
		require.NotNil(t, withdrawn.File.WithdrawnAt)
		assert.True(t, when.Equal(*withdrawn.File.WithdrawnAt))
		require.NotNil(t, withdrawn.Republished)
		assert.Equal(t, first.File.ID, withdrawn.Republished.ID)

		c := coverageOf(t, reportPeerTwo, reportJune)
		assert.Equal(t, []entities.RegistryReportFileState{entities.RegistryReportFilePublished, entities.RegistryReportFileWithdrawn, entities.RegistryReportFileQuarantined}, states(c))
		require.NotNil(t, c.Published)
		assert.Equal(t, *withdrawn.Republished, *c.Published)
		assert.Nil(t, c.Published.SupersededBy)
		assert.True(t, when.Equal(*c.Published.PublishedAt), "it is the published version since the withdrawal")
		assert.Equal(t, withdrawn.File, c.Versions[1])
		juneOf(t, 120, 65, "54.17%")

		_, err = repo.Withdraw(ctx, corrected.File.ID, when)
		assert.ErrorIs(t, err, entities.ErrRegistryReportFileTransition, "a withdrawn version is not withdrawn twice")
	})

	t.Run("the withdrawn file arriving again stays withdrawn", func(t *testing.T) {
		before := reportTables(t, tx)
		again := store(t, peerTwoJune(t, 25), reportPeerTwo, reportJune, at.Add(120*time.Hour))
		assert.False(t, again.Created)
		assert.Equal(t, entities.RegistryReportFileWithdrawn, again.File.State)
		assert.Equal(t, before, reportTables(t, tx))
		juneOf(t, 120, 65, "54.17%")
	})

	t.Run("withdrawing a version with no predecessor leaves the month with none", func(t *testing.T) {
		withdrawn, err := repo.Withdraw(ctx, first.File.ID, at.Add(144*time.Hour))
		require.NoError(t, err)
		assert.Nil(t, withdrawn.Republished)

		c := coverageOf(t, reportPeerTwo, reportJune)
		assert.Nil(t, c.Published)
		assert.Equal(t, []entities.RegistryReportFileState{entities.RegistryReportFileWithdrawn, entities.RegistryReportFileWithdrawn, entities.RegistryReportFileQuarantined}, states(c))
		assert.Equal(t, entities.ExploreComparisonUnavailable, compare(t, peers, reportJune).Status)

		// Peer One and Peer Two's May report are untouched.
		assert.Equal(t, entities.RegistryReportFilePublished, coverageOf(t, reportPeerOne, reportJune).State)
		assert.Equal(t, entities.RegistryReportFilePublished, coverageOf(t, reportPeerTwo, reportMay).State)

		// A new valid file is published; nothing is superseded by it.
		next := store(t, peerTwoJune(t, 26), reportPeerTwo, reportJune, at.Add(168*time.Hour))
		assert.Equal(t, 4, next.File.Version)
		assert.Equal(t, entities.RegistryReportFilePublished, next.File.State)
		assert.Nil(t, next.Superseded)
		juneOf(t, 111, 56, "50.45%")
	})

	t.Run("what is not stored", func(t *testing.T) {
		_, err := repo.Withdraw(ctx, 1<<40, at)
		assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound)
		_, err = repo.Original(ctx, 1<<40)
		assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound)
		_, err = repo.Store(ctx, nil, at)
		assert.ErrorIs(t, err, entities.ErrRegistryReportFileInvalid)
		_, err = repo.PublishedTransactionsReports(ctx, []string{"not a tld"}, reportJune)
		assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		_, err = repo.PublishedTransactionsReports(ctx, peers, entities.ReportMonth{})
		assert.ErrorIs(t, err, entities.ErrReportMonthInvalid)
	})

	t.Run("the four real files store and read back to their reported totals", func(t *testing.T) {
		// SHA-256 and totals as recorded in the fixtures' PROVENANCE.md.
		files := []struct {
			tld    string
			month  entities.ReportMonth
			sha256 string
			rows   int
			total  int64
		}{
			{"accountants", reportJuly, "15d1819918bde4d5286961b363461180b35e050f86612341ae635f37b3721c89", 1652, 1796},
			{"accountants", reportAug, "6a5b978a896b02c22fb4ecc33a21c936e49b0c1e9118fab617d03148370cd116", 1657, 1807},
			{"accountant", reportJuly, "0ac19d0ee12f6843d27a93cf42ac5325d6b282ca7089809813c00b76d9c110dc", 199, 1476},
			{"accountant", reportAug, "7c65bfd0dd126362efed34f9187834b42cba8984a378f10d1c43fcf1e7a0e977", 201, 1621},
		}
		for _, f := range files {
			body := reportFixture(t, f.tld, f.month)
			received := receiveReport(t, body, f.tld, f.month)
			stored, err := repo.Store(ctx, received, at)
			require.NoError(t, err)
			require.True(t, stored.Created)
			assert.Equal(t, entities.RegistryReportFilePublished, stored.File.State, "%s %s: %v", f.tld, f.month, stored.File.Problems)
			assert.Equal(t, f.sha256, stored.File.SHA256)
			assert.Equal(t, f.total, stored.File.ReportedTotal)
			assert.Equal(t, f.total, stored.File.RowTotal)

			reports, err := repo.PublishedTransactionsReports(ctx, []string{f.tld}, f.month)
			require.NoError(t, err)
			require.Len(t, reports, 1)
			assert.Equal(t, stored.File, reports[0].File)
			assert.Equal(t, received.Report, reports[0].Report, "%s %s reads back as it was parsed, every row in its class", f.tld, f.month)
			assert.Len(t, reports[0].Report.Rows, f.rows)
			assert.Equal(t, f.total, reports[0].Report.ReportedTotal)
			assert.True(t, reports[0].Report.Reconciles())

			original, err := repo.Original(ctx, stored.File.ID)
			require.NoError(t, err)
			assert.True(t, bytes.Equal(body, original), "%s %s: the original is kept byte for byte", f.tld, f.month)
		}

		both := []string{"accountants", "accountant"}
		july, august := compare(t, both, reportJuly), compare(t, both, reportAug)
		require.Equal(t, entities.ExploreComparisonComplete, july.Status)
		require.Equal(t, entities.ExploreComparisonComplete, august.Status)
		assert.Equal(t, int64(3169), july.SponsoredDomains)
		assert.Equal(t, int64(3325), august.SponsoredDomains, "1,807 + 1,621 reported, less 103 held under reserved IDs")
		assert.Equal(t, 103, august.SponsoringRegistrars)
		assert.True(t, august.Reconciliation.Reconciles)
		assert.Equal(t, 146, august.Rows[0].IANAID)
		assert.Equal(t, int64(493), august.Rows[0].SponsoredDomains)
		assert.Equal(t, "14.83%", august.Rows[0].Share.String())

		// ID 1 has no domains in .accountant and is not a registrar: it is
		// stored as unidentified and the file is published (ADR 0029, D4).
		reports, err := repo.PublishedTransactionsReports(ctx, []string{"accountant"}, reportAug)
		require.NoError(t, err)
		require.Len(t, reports[0].Report.Flagged(), 1)
		assert.Equal(t, 1, reports[0].Report.Flagged()[0].IANAID)

		coverage, err := repo.Coverage(ctx, both)
		require.NoError(t, err)
		require.Len(t, coverage, 4)
		got := []string{}
		for _, c := range coverage {
			got = append(got, c.TLD+" "+c.Month.String()+" "+string(c.State))
		}
		assert.Equal(t, []string{"accountant 2026-07 published", "accountant 2026-08 published", "accountants 2026-07 published", "accountants 2026-08 published"}, got)

		all, err := repo.Coverage(ctx, nil)
		require.NoError(t, err)
		assert.Len(t, all, 8, "with no TLD named, every stored report is listed")
	})
}

// Two different valid files for one report stored at once are two
// versions, one published and one superseded: the lock makes the second
// wait for the first, where without it both would find nothing published
// and one would fail on the index. This test commits, so it cleans up.
func TestRegistryReportRepository_ConcurrentStore(t *testing.T) {
	db := getTestDB()
	ctx := context.Background()
	repo := NewRegistryReportRepository(db)
	const tld = "storedatonce"
	cleanup := func() {
		ids := db.Model(&RegistryReportFileRecord{}).Where("tld = ?", tld).Select("id")
		require.NoError(t, db.Where("file_id IN (?)", ids).Delete(&RegistryReportOriginalRecord{}).Error)
		require.NoError(t, db.Where("tld = ?", tld).Delete(&RegistryReportFactRecord{}).Error)
		require.NoError(t, db.Where("tld = ?", tld).Delete(&RegistryReportFileRecord{}).Error)
	}
	cleanup()
	t.Cleanup(cleanup)

	const writers = 6
	received := make([]*entities.ReceivedRegistryReport, writers)
	for i := range received {
		b := int64(10 + i)
		received[i] = receiveReport(t, reportFile(t, b, [2]int64{reportRegistrarB, b}), tld, reportJune)
	}
	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := range received {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = repo.Store(ctx, received[i], time.Now())
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	coverage, err := repo.Coverage(ctx, []string{tld})
	require.NoError(t, err)
	require.Len(t, coverage, 1)
	require.Len(t, coverage[0].Versions, writers)
	published := 0
	for i, v := range coverage[0].Versions {
		assert.Equal(t, i+1, v.Version)
		if v.State == entities.RegistryReportFilePublished {
			published++
			continue
		}
		assert.Equal(t, entities.RegistryReportFileSuperseded, v.State)
		assert.NotNil(t, v.SupersededBy)
	}
	assert.Equal(t, 1, published)
	assert.Equal(t, writers, coverage[0].Published.Version, "the last version stored is the published one")
}
