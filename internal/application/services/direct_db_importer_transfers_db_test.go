package services

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// eppImporter is a direct importer on the database eppTestDB migrates.
func eppImporter(t *testing.T) *DirectDBImporter {
	t.Helper()
	host, port := os.Getenv("TEST_DB_HOST"), os.Getenv("TEST_DB_PORT")
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "5432"
	}
	pool, err := OpenImportPool(fmt.Sprintf("postgres://postgres:unittest@%s:%s/dos_epp_unittests?sslmode=require", host, port), DefaultImportConns)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	imp, err := NewDirectDBImporterWith("EPPTEST", pool)
	require.NoError(t, err)
	return imp
}

// stagedDeposit is a staged database, as ApplyRegistrarMappings leaves it,
// with the transfers table.
type stagedDeposit struct {
	t  *testing.T
	db *sql.DB
}

func newStagedDeposit(t *testing.T) stagedDeposit {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "staged.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE domains (name TEXT PRIMARY KEY, registrant TEXT, clid TEXT, crrr TEXT, crdate TEXT, exdate TEXT, uprr TEXT, uname TEXT, originalname TEXT);
		CREATE TABLE domain_statuses (domain_name TEXT, status TEXT);
		CREATE TABLE domain_transfers (id INTEGER PRIMARY KEY AUTOINCREMENT, domain_name TEXT NOT NULL, status TEXT,
			re_rr TEXT, re_date TEXT, ac_rr TEXT, ac_date TEXT, ex_date TEXT);`)
	require.NoError(t, err)
	return stagedDeposit{t: t, db: db}
}

// domain stages name, sponsored by clid and expiring at expiry, with statuses.
func (s stagedDeposit) domain(name, clid string, expiry time.Time, statuses ...string) {
	s.t.Helper()
	_, err := s.db.Exec(`INSERT INTO domains (name, registrant, clid, crdate, exdate, uname) VALUES (?, ?, ?, '2020-01-01T00:00:00Z', ?, ?)`,
		name, "c"+clid, clid, expiry.Format(time.RFC3339), name)
	require.NoError(s.t, err)
	for _, st := range statuses {
		_, err := s.db.Exec(`INSERT INTO domain_statuses (domain_name, status) VALUES (?, ?)`, name, st)
		require.NoError(s.t, err)
	}
}

// transfer stages a transfer block of name: requested by reRr at requested,
// to be acted on by acRr five days later.
func (s stagedDeposit) transfer(name, status, reRr, acRr string, requested, expiry time.Time) {
	s.t.Helper()
	_, err := s.db.Exec(`INSERT INTO domain_transfers (domain_name, status, re_rr, re_date, ac_rr, ac_date, ex_date) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		name, status, reRr, requested.Format("2006-01-02T15:04:05.0Z"), acRr, requested.AddDate(0, 0, 5).Format("2006-01-02T15:04:05.0Z"), expiry.Format(time.RFC3339))
	require.NoError(s.t, err)
}

func transferRows(t *testing.T, f *eppFixture, name string) []postgres.DomainTransferRecord {
	t.Helper()
	var recs []postgres.DomainTransferRecord
	require.NoError(t, f.db.Where("domain_name = ?", name).Order("id").Find(&recs).Error)
	return recs
}

// A deposit made while transfers were in progress: each pendingTransfer
// domain with a pending transfer block is imported with a pending transfer,
// which the registry then approves the way it approves its own. An old
// deposit's action dates are all in the past, and the import still approves
// nothing itself.
func TestDirectDBImporter_ImportDomains_ImportsPendingTransfers(t *testing.T) {
	f := newEPPFixture(t)
	ctx, tld, losing, gaining := context.Background(), f.tld, f.rar1, f.rar2
	transfers := postgres.NewDomainTransferRepository(f.db, "EPPTEST")
	f.registry.SetTransferRepo(transfers)
	require.NoError(t, NewAccreditationService(postgres.NewAccreditationRepository(f.db), postgres.NewGormRegistrarRepository(f.db), f.tldRepo, f.events).
		CreateAccreditation(ctx, tld, gaining))
	importer := eppImporter(t)

	expiry := time.Now().UTC().AddDate(1, 2, 0).Truncate(time.Second)
	requested := time.Now().UTC().AddDate(0, -2, 0).Truncate(time.Second) // the deposit is old: its action date has passed
	moving, noBlock, stranger, wrongActor, quiet, answered := "moving."+tld, "noblock."+tld, "stranger."+tld, "wrongactor."+tld, "quiet."+tld, "answered."+tld

	staged := newStagedDeposit(t)
	staged.domain(moving, losing, expiry, "pendingTransfer", "clientDeleteProhibited")
	staged.transfer(moving, "pending", gaining, losing, requested, expiry.AddDate(1, 0, 0))
	// pendingTransfer, and the deposit does not say to whom.
	staged.domain(noBlock, losing, expiry, "pendingTransfer")
	// The requesting registrar was never mapped: it still has the deposit's ID.
	staged.domain(stranger, losing, expiry, "pendingTransfer")
	staged.transfer(stranger, "pending", "DEPOSIT-ID-77", losing, requested, expiry.AddDate(1, 0, 0))
	// The registrar to act is not the sponsor.
	staged.domain(wrongActor, losing, expiry, "pendingTransfer")
	staged.transfer(wrongActor, "pending", gaining, gaining, requested, expiry.AddDate(1, 0, 0))
	// A pending block, and the domain is not pendingTransfer.
	staged.domain(quiet, losing, expiry, "ok")
	staged.transfer(quiet, "pending", gaining, losing, requested, expiry.AddDate(1, 0, 0))
	// History: a transfer already answered is not imported.
	staged.domain(answered, losing, expiry, "ok")
	staged.transfer(answered, "serverApproved", losing, gaining, requested.AddDate(-1, 0, 0), expiry)

	run := func() {
		t.Helper()
		_, _, _, err := importer.ImportDomains(ctx, staged.db, tld, nil, ImportCursor{}, func(ImportCursor) {})
		require.NoError(t, err)
	}
	get := func(name string) *entities.Domain {
		t.Helper()
		d, err := f.domainRepo.GetDomainByName(ctx, name, false)
		require.NoError(t, err)
		return d
	}
	run()

	t.Run("the pending transfer is imported, and nothing is approved", func(t *testing.T) {
		d := get(moving)
		assert.True(t, d.Status.PendingTransfer)
		assert.True(t, d.Status.ClientDeleteProhibited)
		assert.Equal(t, entities.ClIDType(losing), d.ClID, "the import approves nothing, though the action date has passed")

		tr, err := transfers.LatestTransfer(ctx, d.RoID)
		require.NoError(t, err)
		assert.Equal(t, entities.TransferStatusPending, tr.Status)
		assert.Equal(t, entities.ClIDType(gaining), tr.RequestingClID)
		assert.Equal(t, entities.ClIDType(losing), tr.LosingClID)
		assert.Equal(t, entities.ClIDType(losing), tr.ActingClID)
		assert.True(t, requested.Equal(tr.RequestedAt), "reDate: %s", tr.RequestedAt)
		assert.True(t, requested.AddDate(0, 0, 5).Equal(tr.ActionDate), "acDate: %s", tr.ActionDate)
		assert.Equal(t, 1, tr.Years)
		assert.True(t, expiry.AddDate(1, 0, 0).Equal(tr.ExpiryDate), "exDate: %s", tr.ExpiryDate)
		assert.Equal(t, int64(1), importer.Report.ImportedTransfers)
	})

	t.Run("a pendingTransfer status with no transfer behind it is not loaded", func(t *testing.T) {
		for _, name := range []string{noBlock, stranger, wrongActor} {
			d := get(name)
			assert.False(t, d.Status.PendingTransfer, name)
			assert.True(t, d.Status.OK, name)
			assert.Empty(t, transferRows(t, f, name), name)
		}
		assert.ElementsMatch(t, []SkippedItem{
			{Name: noBlock, Reason: "the deposit has no pending transfer for the domain"},
			{Name: stranger, Reason: `the requesting registrar "DEPOSIT-ID-77" is not a registrar here`},
			{Name: wrongActor, Reason: fmt.Sprintf("the acting registrar %q is not the domain's sponsor", gaining)},
		}, importer.Report.DroppedPendingTransfers)
	})

	t.Run("a block without the status, and history, are not imported", func(t *testing.T) {
		assert.Empty(t, transferRows(t, f, quiet))
		assert.Empty(t, transferRows(t, f, answered))
		assert.Equal(t, []SkippedItem{{Name: quiet, Reason: "the domain is not pendingTransfer"}}, importer.Report.SkippedTransfers)
	})

	t.Run("importing the deposit again adds no second transfer", func(t *testing.T) {
		before := transferRows(t, f, moving)
		require.Len(t, before, 1)
		run()
		after := transferRows(t, f, moving)
		require.Len(t, after, 1)
		assert.Equal(t, before[0].ID, after[0].ID)
		assert.Equal(t, string(entities.TransferStatusPending), after[0].Status)
		assert.True(t, get(moving).Status.PendingTransfer)
	})

	t.Run("the registry approves the imported transfer as it does its own", func(t *testing.T) {
		now := time.Now().UTC()
		due, err := f.registry.ListDueTransfers(ctx, now, time.Time{}, 0, 1000)
		require.NoError(t, err)
		require.Contains(t, dueNames(due), moving)

		res := f.registry.BatchApproveDueTransfers(ctx, []string{moving}, now)
		require.Empty(t, res.Failed)
		assert.Equal(t, []string{moving}, res.Succeeded)

		d := get(moving)
		assert.Equal(t, entities.ClIDType(gaining), d.ClID)
		assert.False(t, d.Status.PendingTransfer)
		assert.True(t, expiry.AddDate(1, 0, 0).Equal(d.ExpiryDate), "expiry: %s", d.ExpiryDate)
		tr, err := transfers.LatestTransfer(ctx, d.RoID)
		require.NoError(t, err)
		assert.Equal(t, entities.TransferStatusServerApproved, tr.Status)
		assert.Equal(t, entities.ClIDType(losing), tr.ActingClID)
	})

	// A later deposit of the same TLD, in which the transfer is no longer in
	// progress: the pending transfer imported before does not stay behind.
	t.Run("a transfer the deposit no longer has is cancelled", func(t *testing.T) {
		const label = "later"
		name := label + "." + tld
		first := newStagedDeposit(t)
		first.domain(name, losing, expiry, "pendingTransfer")
		first.transfer(name, "pending", gaining, losing, requested, expiry.AddDate(1, 0, 0))
		_, _, _, err := importer.ImportDomains(ctx, first.db, tld, nil, ImportCursor{}, func(ImportCursor) {})
		require.NoError(t, err)
		require.Len(t, transferRows(t, f, name), 1)
		cancelledBefore := importer.Report.CancelledTransfers

		second := newStagedDeposit(t)
		second.domain(name, losing, expiry, "ok")
		_, _, _, err = importer.ImportDomains(ctx, second.db, tld, nil, ImportCursor{}, func(ImportCursor) {})
		require.NoError(t, err)

		rows := transferRows(t, f, name)
		require.Len(t, rows, 1)
		assert.Equal(t, string(entities.TransferStatusServerCancelled), rows[0].Status)
		assert.Equal(t, losing, rows[0].ActingClID)
		assert.Nil(t, rows[0].ExpiryDate)
		assert.False(t, get(name).Status.PendingTransfer)
		assert.Equal(t, cancelledBefore+1, importer.Report.CancelledTransfers)
	})
}

// A staging database built before transfers were staged has no transfers
// table: nothing says where a pendingTransfer domain is going, so none keeps
// the status.
func TestDirectDBImporter_ImportDomains_NoTransfersStaged(t *testing.T) {
	f := newEPPFixture(t)
	ctx, tld := context.Background(), f.tld
	importer := eppImporter(t)

	staged := newStagedDeposit(t)
	_, err := staged.db.Exec(`DROP TABLE domain_transfers`)
	require.NoError(t, err)
	name := "moving." + tld
	staged.domain(name, f.rar1, time.Now().UTC().AddDate(1, 0, 0), "pendingTransfer", "clientHold")

	_, _, _, err = importer.ImportDomains(ctx, staged.db, tld, nil, ImportCursor{}, func(ImportCursor) {})
	require.NoError(t, err)

	d, err := f.domainRepo.GetDomainByName(ctx, name, false)
	require.NoError(t, err)
	assert.False(t, d.Status.PendingTransfer)
	assert.True(t, d.Status.ClientHold)
	assert.Equal(t, []SkippedItem{{Name: name, Reason: "the deposit has no pending transfer for the domain"}}, importer.Report.DroppedPendingTransfers)
	assert.Empty(t, transferRows(t, f, name))
}
