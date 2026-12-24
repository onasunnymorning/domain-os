package activities

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
)

type discardLogger struct{}

func (discardLogger) Info(string, ...interface{}) {}
func (discardLogger) Warn(string, ...interface{}) {}

// The table is services.StagedDomainTransfersTable, spelled out so that the
// test SQL is constant.
const stagedTransfersDDL = `CREATE TABLE domain_transfers (
	id INTEGER PRIMARY KEY AUTOINCREMENT, domain_name TEXT NOT NULL, status TEXT,
	re_rr TEXT, re_date TEXT, ac_rr TEXT, ac_date TEXT, ex_date TEXT)`

// stagedForTransferChecks is a staged database with two mapped registrars,
// "gaining" and "losing", and the transfers table unless withoutTable.
func stagedForTransferChecks(t *testing.T, withoutTable bool) *sql.DB {
	t.Helper()
	require.Equal(t, "domain_transfers", services.StagedDomainTransfersTable)
	db := setupMockStagedDB(t)
	t.Cleanup(func() { db.Close() })
	_, err := db.Exec(`
		CREATE TABLE registrar_mapping (escrow_id TEXT PRIMARY KEY, registrar_clid TEXT, name TEXT, gurid INTEGER);
		INSERT INTO registrar_mapping (escrow_id, registrar_clid) VALUES ('E1', 'gaining'), ('E2', 'losing'), ('E3', '')`)
	require.NoError(t, err)
	if !withoutTable {
		_, err = db.Exec(stagedTransfersDDL)
		require.NoError(t, err)
	}
	return db
}

// addDomain stages a domain sponsored by clid with statuses.
func addDomain(t *testing.T, db *sql.DB, name, clid string, statuses ...string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO domains (name, clid) VALUES (?, ?)`, name, clid)
	require.NoError(t, err)
	for _, s := range statuses {
		_, err := db.Exec(`INSERT INTO domain_statuses (domain_name, status) VALUES (?, ?)`, name, s)
		require.NoError(t, err)
	}
}

// addTransfer stages a transfer block of name.
func addTransfer(t *testing.T, db *sql.DB, name, status, reRr, acRr string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO domain_transfers (domain_name, status, re_rr, re_date, ac_rr, ac_date, ex_date)
		VALUES (?, ?, ?, '2026-03-01T10:00:00Z', ?, '2026-03-06T10:00:00Z', '2028-01-01T00:00:00Z')`, name, status, reRr, acRr)
	require.NoError(t, err)
}

func TestStageMappedTable_MapsBothRegistrarsOfATransfer(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "ryde.db")
	src, err := sql.Open("sqlite", srcPath)
	require.NoError(t, err)
	_, err = src.Exec(stagedTransfersDDL)
	require.NoError(t, err)
	_, err = src.Exec(`INSERT INTO domain_transfers (domain_name, status, re_rr, ac_rr) VALUES
		('moving.example', 'pending', 'E1', ' e2 '),
		('stuck.example', 'pending', 'E9', 'E2')`)
	require.NoError(t, err)
	require.NoError(t, src.Close())

	db, err := sql.Open("sqlite", filepath.Join(dir, "staged.db"))
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1) // the mapping lookup is a temporary table, which one connection holds
	_, err = db.Exec(`ATTACH DATABASE ? AS src`, srcPath)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TEMP TABLE _mapping (eid TEXT, registrar_clid TEXT);
		INSERT INTO _mapping VALUES ('e1', 'gaining'), ('e2', 'losing')`)
	require.NoError(t, err)

	require.NoError(t, stageMappedTable(db, discardLogger{}, services.StagedDomainTransfersTable, []string{"re_rr", "ac_rr"}, nil))
	require.NoError(t, stageMappedTable(db, discardLogger{}, "not_in_the_deposit", []string{"clid"}, nil), "a table the source lacks is skipped")

	got := map[string][2]string{}
	rows, err := db.Query(`SELECT domain_name, re_rr, ac_rr FROM domain_transfers`)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var name string
		var rr [2]string
		require.NoError(t, rows.Scan(&name, &rr[0], &rr[1]))
		got[name] = rr
	}
	assert.Equal(t, map[string][2]string{
		"moving.example": {"gaining", "losing"},
		"stuck.example":  {"E9", "losing"}, // an unmapped registrar keeps the deposit's ID, for QA to name
	}, got)
}

func TestCheckPendingTransfers(t *testing.T) {
	t.Run("no domain is pendingTransfer", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		addDomain(t, db, "a.example", "losing", "ok")
		addTransfer(t, db, "a.example", "serverApproved", "losing", "gaining")
		summary := map[string]int64{}

		check, err := checkPendingTransfers(db, summary)
		require.NoError(t, err)

		assert.Equal(t, qaRulePendingTransfers, check.Rule)
		assert.Equal(t, dataqa.SeverityError, check.Severity)
		assert.True(t, check.Passed, check.Message)
		assert.Zero(t, check.AffectedCount)
		assert.Nil(t, check.SampledItems)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer": 0, "transfers": 1, "transfers_pending": 0, "transfers_imported": 0,
			"transfers_status_serverApproved": 1,
		}, summary)
	})

	// The shape of the deposit this check was written for: every
	// pendingTransfer domain has a pending transfer block, with both
	// registrars mapped, and the import loads none of them.
	t.Run("every pendingTransfer domain has a block and none is imported", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		const n = 60
		for i := 0; i < n; i++ {
			name := fmt.Sprintf("moving%02d.example", i)
			addDomain(t, db, name, "losing", "pendingTransfer", "clientDeleteProhibited")
			addTransfer(t, db, name, "pending", "gaining", "losing")
		}
		addDomain(t, db, "quiet.example", "losing", "ok")
		summary := map[string]int64{}

		check, err := checkPendingTransfers(db, summary)
		require.NoError(t, err)

		assert.False(t, check.Passed, "a pendingTransfer domain with no transfer record must block ingestion")
		assert.Equal(t, n, check.AffectedCount)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer":                  n,
			"transfer_rows":                             n,
			"pending_transfer_rows":                     n,
			"pending_domains_without_transfer_row":      0,
			"pending_rows_without_domain_status":        0,
			"pending_rows_with_unmapped_registrar":      0,
			"pending_rows_acting_registrar_not_sponsor": 0,
			"transfers_imported":                        0,
		}, check.Detail)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer": n, "transfers": n, "transfers_pending": n, "transfers_imported": 0,
			"transfers_status_pending": n,
		}, summary)
		assert.Contains(t, check.Message, "60 domain(s) are pendingTransfer and the import loads no transfer records")
		samples := check.SampledItems.([]map[string]string)
		assert.Len(t, samples, dataqa.MaxSampledItems)
		assert.Equal(t, map[string]string{
			"domain": "moving00.example", "transferInDeposit": "pending",
			"requestingRegistrar": "gaining", "actingRegistrar": "losing", "actionDate": "2026-03-06T10:00:00Z",
		}, samples[0])

		report := dataqa.NewQAReport("escrow-staging", "k", nil)
		report.AddCheck(check)
		assert.False(t, report.Passed)
	})

	t.Run("what the deposit cannot account for is counted", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		addDomain(t, db, "fine.example", "losing", "pendingTransfer")
		addTransfer(t, db, "fine.example", "pending", "gaining", "losing")
		// pendingTransfer with no block, and with a block that is not pending.
		addDomain(t, db, "norow.example", "losing", "pending_transfer")
		addDomain(t, db, "answered.example", "losing", "PendingTransfer")
		addTransfer(t, db, "answered.example", "clientRejected", "gaining", "losing")
		// A pending block for a domain that is not pendingTransfer, and for one
		// that is not in the deposit.
		addDomain(t, db, "nostatus.example", "losing", "ok")
		addTransfer(t, db, "nostatus.example", "pending", "gaining", "losing")
		addTransfer(t, db, "gone.example", "pending", "gaining", "losing")
		// A requesting registrar that is not mapped.
		addDomain(t, db, "unmapped.example", "losing", "pendingTransfer")
		addTransfer(t, db, "unmapped.example", "pending", "E9", "losing")
		// An acting registrar that is not the sponsor.
		addDomain(t, db, "wrongactor.example", "losing", "pendingTransfer")
		addTransfer(t, db, "wrongactor.example", "pending", "gaining", "gaining")

		check, err := checkPendingTransfers(db, map[string]int64{})
		require.NoError(t, err)

		assert.False(t, check.Passed)
		assert.Equal(t, 5, check.AffectedCount)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer":                  5,
			"transfer_rows":                             6,
			"pending_transfer_rows":                     5,
			"pending_domains_without_transfer_row":      2,
			"pending_rows_without_domain_status":        2,
			"pending_rows_with_unmapped_registrar":      1,
			"pending_rows_acting_registrar_not_sponsor": 1,
			"transfers_imported":                        0,
		}, check.Detail)
		samples := check.SampledItems.([]map[string]string)
		require.Len(t, samples, 5)
		assert.Equal(t, map[string]string{"domain": "answered.example", "transferInDeposit": "none"}, samples[0], "domains with no pending block come first")
		assert.Equal(t, map[string]string{"domain": "norow.example", "transferInDeposit": "none"}, samples[1])
	})

	t.Run("a staging database with no transfers table", func(t *testing.T) {
		db := stagedForTransferChecks(t, true)
		addDomain(t, db, "moving.example", "losing", "pendingTransfer")
		summary := map[string]int64{}

		check, err := checkPendingTransfers(db, summary)
		require.NoError(t, err)

		assert.False(t, check.Passed)
		assert.Equal(t, 1, check.AffectedCount)
		assert.Contains(t, check.Message, "The staging database holds no transfer data")
		assert.Equal(t, int64(1), check.Detail.(map[string]int64)["pending_domains_without_transfer_row"])
		assert.Equal(t, map[string]int64{"domains_pending_transfer": 1, "transfers": 0, "transfers_pending": 0, "transfers_imported": 0}, summary)
		assert.Equal(t, []map[string]string{{"domain": "moving.example", "transferInDeposit": "none"}}, check.SampledItems)
	})

	t.Run("no pendingTransfer domain and no table passes", func(t *testing.T) {
		db := stagedForTransferChecks(t, true)
		addDomain(t, db, "quiet.example", "losing", "ok")
		check, err := checkPendingTransfers(db, map[string]int64{})
		require.NoError(t, err)
		assert.True(t, check.Passed, check.Message)
	})
}
