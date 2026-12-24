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

// checkTransfers runs the gate's two transfer checks: the registrars check,
// then the pending-transfers check.
func checkTransfers(t *testing.T, db *sql.DB, summary map[string]int64) (mapped, imported QACheck) {
	t.Helper()
	checks, err := checkPendingTransfers(db, summary)
	require.NoError(t, err)
	require.Len(t, checks, 2)
	require.Equal(t, qaRuleTransferRegistrars, checks[0].Rule)
	require.Equal(t, qaRulePendingTransfers, checks[1].Rule)
	return checks[0], checks[1]
}

func gatePasses(checks ...QACheck) bool {
	report := dataqa.NewQAReport("escrow-staging", "k", nil)
	for _, c := range checks {
		report.AddCheck(c)
	}
	return report.Passed
}

func TestCheckPendingTransfers(t *testing.T) {
	t.Run("no domain is pendingTransfer", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		addDomain(t, db, "a.example", "losing", "ok")
		addTransfer(t, db, "a.example", "serverApproved", "losing", "gaining")
		summary := map[string]int64{}

		mapped, imported := checkTransfers(t, db, summary)

		assert.Equal(t, dataqa.SeverityError, mapped.Severity)
		assert.Equal(t, dataqa.SeverityWarning, imported.Severity)
		assert.True(t, mapped.Passed, mapped.Message)
		assert.True(t, imported.Passed, imported.Message)
		assert.Zero(t, imported.AffectedCount)
		assert.Nil(t, imported.SampledItems)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer": 0, "transfers": 1, "transfers_pending": 0, "transfers_imported": 0,
			"transfers_status_serverApproved": 1,
		}, summary)
	})

	// The shape of the deposit these checks were written for: every
	// pendingTransfer domain has a pending transfer block, with both
	// registrars mapped. All of them are imported.
	t.Run("every pendingTransfer domain has an importable block", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		const n = 60
		for i := 0; i < n; i++ {
			name := fmt.Sprintf("moving%02d.example", i)
			addDomain(t, db, name, "losing", "pendingTransfer", "clientDeleteProhibited")
			addTransfer(t, db, name, "pending", "gaining", "losing")
		}
		addDomain(t, db, "quiet.example", "losing", "ok")
		summary := map[string]int64{}

		mapped, imported := checkTransfers(t, db, summary)

		assert.True(t, mapped.Passed, mapped.Message)
		assert.True(t, imported.Passed, imported.Message)
		assert.Zero(t, imported.AffectedCount)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer":                  n,
			"transfer_rows":                             n,
			"pending_transfer_rows":                     n,
			"pending_domains_without_transfer_row":      0,
			"pending_rows_without_domain_status":        0,
			"pending_rows_with_unmapped_registrar":      0,
			"pending_rows_acting_registrar_not_sponsor": 0,
			"transfers_imported":                        n,
			"pending_transfer_statuses_dropped":         0,
		}, imported.Detail)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer": n, "transfers": n, "transfers_pending": n, "transfers_imported": n,
			"transfers_status_pending": n,
		}, summary)
		assert.True(t, gatePasses(mapped, imported))
	})

	// The deposit cannot be made to say more than it does: these domains are
	// imported without the status, which is a warning with the domains listed.
	t.Run("a pendingTransfer domain with no importable transfer is a warning", func(t *testing.T) {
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
		// An acting registrar that is not the sponsor.
		addDomain(t, db, "wrongactor.example", "losing", "pendingTransfer")
		addTransfer(t, db, "wrongactor.example", "pending", "gaining", "gaining")

		mapped, imported := checkTransfers(t, db, map[string]int64{})

		assert.True(t, mapped.Passed, mapped.Message)
		assert.False(t, imported.Passed)
		assert.Equal(t, dataqa.SeverityWarning, imported.Severity)
		assert.Equal(t, 3, imported.AffectedCount)
		assert.Equal(t, map[string]int64{
			"domains_pending_transfer":                  4,
			"transfer_rows":                             5,
			"pending_transfer_rows":                     4,
			"pending_domains_without_transfer_row":      2,
			"pending_rows_without_domain_status":        2,
			"pending_rows_with_unmapped_registrar":      0,
			"pending_rows_acting_registrar_not_sponsor": 1,
			"transfers_imported":                        1,
			"pending_transfer_statuses_dropped":         3,
		}, imported.Detail)
		assert.Equal(t, []map[string]string{
			{"domain": "answered.example", "transferInDeposit": "none"},
			{"domain": "norow.example", "transferInDeposit": "none"},
			{"domain": "wrongactor.example", "transferInDeposit": "pending", "requestingRegistrar": "gaining", "actingRegistrar": "gaining", "actionDate": "2026-03-06T10:00:00Z"},
		}, imported.SampledItems, "domains with no pending block come first; the importable one is not listed")
		assert.True(t, gatePasses(mapped, imported), "a warning does not close the gate")
	})

	t.Run("a pending block for a domain without the status is a warning too", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		addDomain(t, db, "nostatus.example", "losing", "ok")
		addTransfer(t, db, "nostatus.example", "pending", "gaining", "losing")

		_, imported := checkTransfers(t, db, map[string]int64{})

		assert.False(t, imported.Passed)
		assert.Zero(t, imported.AffectedCount)
		assert.Contains(t, imported.Message, "1 pending block(s) are for a domain that is not pendingTransfer")
	})

	t.Run("a pending transfer naming an unmapped registrar closes the gate", func(t *testing.T) {
		db := stagedForTransferChecks(t, false)
		addDomain(t, db, "fine.example", "losing", "pendingTransfer")
		addTransfer(t, db, "fine.example", "pending", "gaining", "losing")
		addDomain(t, db, "unmapped.example", "losing", "pendingTransfer")
		addTransfer(t, db, "unmapped.example", "pending", "E9", "losing")

		mapped, imported := checkTransfers(t, db, map[string]int64{})

		assert.False(t, mapped.Passed)
		assert.Equal(t, 1, mapped.AffectedCount)
		assert.Equal(t, []map[string]string{{"domain": "unmapped.example", "requestingRegistrar": "E9", "actingRegistrar": "losing"}}, mapped.SampledItems)
		assert.Equal(t, 1, imported.AffectedCount, "and its domain would lose the status")
		assert.False(t, gatePasses(mapped, imported))
	})

	t.Run("a staging database with no transfers table closes the gate", func(t *testing.T) {
		db := stagedForTransferChecks(t, true)
		addDomain(t, db, "moving.example", "losing", "pendingTransfer")
		summary := map[string]int64{}

		mapped, imported := checkTransfers(t, db, summary)

		assert.True(t, mapped.Passed)
		assert.False(t, imported.Passed)
		assert.Equal(t, dataqa.SeverityError, imported.Severity)
		assert.Equal(t, 1, imported.AffectedCount)
		assert.Contains(t, imported.Message, "the staging database holds no transfer data")
		assert.Equal(t, map[string]int64{"domains_pending_transfer": 1, "transfers": 0, "transfers_pending": 0, "transfers_imported": 0}, summary)
		assert.Equal(t, []map[string]string{{"domain": "moving.example", "transferInDeposit": "none"}}, imported.SampledItems)
		assert.False(t, gatePasses(mapped, imported))
	})

	t.Run("no pendingTransfer domain and no table passes", func(t *testing.T) {
		db := stagedForTransferChecks(t, true)
		addDomain(t, db, "quiet.example", "losing", "ok")
		mapped, imported := checkTransfers(t, db, map[string]int64{})
		assert.True(t, gatePasses(mapped, imported))
		assert.True(t, imported.Passed, imported.Message)
	})
}

// A registrar that holds nothing in the deposit and has asked for a transfer
// still pending is resolved like one that sponsors a domain: the import is
// about to name it as the gaining registrar (ADR 0028).
func TestRegistrarObjectCountsQuery_CountsPendingTransferRequests(t *testing.T) {
	db, _ := setupResolveRegistrarsDB(t)
	defer db.Close()
	_, err := db.Exec(`ALTER TABLE registrars ADD COLUMN email TEXT; ALTER TABLE registrars ADD COLUMN voice TEXT; ALTER TABLE registrars ADD COLUMN url TEXT;
		INSERT INTO registrars (id, name, gurid) VALUES ('E1', 'Gaining Only', 9001), ('E2', 'Sponsor', 9002), ('E3', 'Idle', 9003);
		INSERT INTO domains (name, clID) VALUES ('moving.example', 'E2'), ('old.example', 'E2')`)
	require.NoError(t, err)

	counts := func(transfersStaged bool) map[string][2]int {
		t.Helper()
		rows, err := db.Query(registrarObjectCountsQuery(transfersStaged))
		require.NoError(t, err)
		defer rows.Close()
		out := map[string][2]int{}
		for rows.Next() {
			var id, name, email, voice, url string
			var gurid, domains, hosts, contacts, transfers int
			require.NoError(t, rows.Scan(&id, &name, &gurid, &domains, &hosts, &contacts, &transfers, &email, &voice, &url))
			out[id] = [2]int{domains, transfers}
		}
		return out
	}

	assert.Equal(t, map[string][2]int{"E1": {0, 0}, "E2": {2, 0}, "E3": {0, 0}}, counts(false), "a staging database with no transfers table")

	_, err = db.Exec(stagedTransfersDDL)
	require.NoError(t, err)
	addTransfer(t, db, "moving.example", "pending", "E1", "E2")
	addTransfer(t, db, "old.example", "clientApproved", "E3", "E2") // answered: E3 gains nothing more
	assert.Equal(t, map[string][2]int{"E1": {0, 1}, "E2": {2, 0}, "E3": {0, 0}}, counts(true))
}
