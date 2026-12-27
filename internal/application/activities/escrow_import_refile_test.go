package activities

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// refileDB is a base database with one unmapped registrar, "gone", that
// sponsors no domain, beside two that sponsor domains.
func refileDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "refile.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`
		CREATE TABLE domains (name TEXT PRIMARY KEY, registrant TEXT, clID TEXT);
		CREATE TABLE contacts (id TEXT PRIMARY KEY, clID TEXT);
		CREATE TABLE ` + services.StagedContactPostalInfoTable + ` (contact_id TEXT, name TEXT);
		CREATE TABLE ` + services.StagedContactStatusesTable + ` (contact_id TEXT, status TEXT);

		INSERT INTO contacts VALUES
			('one-sponsor', 'gone'), ('two-domains', 'gone'), ('unused', 'gone'), ('two-sponsors', 'gone'),
			('own', 'alpha'), ('other-unused', 'beta');
		INSERT INTO domains VALUES
			('a.example', 'one-sponsor', 'alpha'),
			('b.example', 'two-domains', 'beta'), ('c.example', 'two-domains', 'beta'),
			('d.example', 'two-sponsors', 'alpha'), ('e.example', 'two-sponsors', 'beta'),
			('f.example', 'own', 'alpha');
		INSERT INTO ` + services.StagedContactPostalInfoTable + ` VALUES ('unused', 'x'), ('one-sponsor', 'y');
		INSERT INTO ` + services.StagedContactStatusesTable + ` VALUES ('unused', 'ok'), ('own', 'ok');
	`)
	require.NoError(t, err)
	return db
}

func contactSponsors(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query(`SELECT id, clID FROM contacts`)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, clid string
		require.NoError(t, rows.Scan(&id, &clid))
		out[id] = clid
	}
	require.NoError(t, rows.Err())
	return out
}

func TestRefilesContacts(t *testing.T) {
	assert.True(t, refilesContacts(UnmappedRegistrar{ContactCount: 2}, false))
	assert.True(t, refilesContacts(UnmappedRegistrar{ContactCount: 2, HostCount: 3}, false), "its hosts are not staged")
	assert.False(t, refilesContacts(UnmappedRegistrar{ContactCount: 2, DomainCount: 1}, false), "a sponsor has to be mapped")
	assert.False(t, refilesContacts(UnmappedRegistrar{ContactCount: 2, PendingTransfers: 1}, false), "it is about to sponsor a domain")
	assert.False(t, refilesContacts(UnmappedRegistrar{HostCount: 3}, false))
	assert.False(t, refilesContacts(UnmappedRegistrar{ContactCount: 2}, true), "somebody said where it belongs")
	assert.False(t, refilesContacts(UnmappedRegistrar{ContactCount: 2, GurID: 9999}, false), "an operator account is mapped by hand")
	assert.False(t, refilesContacts(UnmappedRegistrar{ContactCount: 2, GurID: 9998}, false))
}

// A registrar whose override was refused keeps its contacts and stays
// unmapped: the override names it as the deposit does, spaces aside.
func TestContactsToRefile(t *testing.T) {
	unmapped := []UnmappedRegistrar{
		{EscrowID: "a", Name: "Gone Ltd", ContactCount: 2},
		{EscrowID: "b", Name: " Typo Target Ltd ", ContactCount: 1},
		{EscrowID: "c", Name: "Operator", GurID: 9999, ContactCount: 1},
		{EscrowID: "d", Name: "Sponsor", DomainCount: 4, ContactCount: 9},
	}
	got := contactsToRefile(unmapped, []RejectedOverride{{Key: "Typo Target Ltd", TargetID: "no-such-clid"}})
	require.Len(t, got, 1)
	assert.Equal(t, "a", got[0].EscrowID)
}

func TestRefileContactsOfUnmappedRegistrars(t *testing.T) {
	db := refileDB(t)
	ctx := context.Background()
	gone := UnmappedRegistrar{EscrowID: "gone", Name: "Gone Ltd", ContactCount: 4}

	refiled, err := refileContactsOfUnmappedRegistrars(ctx, db, []UnmappedRegistrar{gone})
	require.NoError(t, err)
	require.Equal(t, []RefiledRegistrar{{EscrowID: "gone", Name: "Gone Ltd", ContactsRefiled: 2, ContactsRemoved: 1, ContactsLeft: 1}}, refiled)

	assert.Equal(t, map[string]string{
		"one-sponsor":  "alpha",
		"two-domains":  "beta",
		"two-sponsors": "gone", // no single answer: left for somebody to decide
		"own":          "alpha",
		"other-unused": "beta", // another registrar's contact is not touched
	}, contactSponsors(t, db))

	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM `+stagedContactRefilingsTable+` WHERE action = ? AND to_escrow_id IN ('alpha', 'beta')`, contactRefiled).Scan(&n))
	assert.Equal(t, 2, n)
	require.NoError(t, db.QueryRow(`SELECT domains FROM `+stagedContactRefilingsTable+` WHERE contact_id = 'two-domains'`).Scan(&n))
	assert.Equal(t, 2, n)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM `+stagedContactRefilingsTable+` WHERE action = ?`, contactRemoved).Scan(&n))
	assert.Equal(t, 1, n)

	// The registrar still holds a contact, so it stays unmapped with that one.
	left := settleUnmappedRegistrars([]UnmappedRegistrar{gone, {EscrowID: "sponsor", DomainCount: 5}}, refiled)
	require.Len(t, left, 2)
	assert.Equal(t, 1, left[0].ContactCount)
	assert.Equal(t, "sponsor", left[1].EscrowID)

	// A second run, as after an override, finds nothing more to do and keeps
	// the record of the first.
	again, err := refileContactsOfUnmappedRegistrars(ctx, db, []UnmappedRegistrar{left[0]})
	require.NoError(t, err)
	assert.Equal(t, []RefiledRegistrar{{EscrowID: "gone", Name: "Gone Ltd", ContactsLeft: 1}}, again)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM `+stagedContactRefilingsTable).Scan(&n))
	assert.Equal(t, 3, n)
}

func TestSettleUnmappedRegistrars_DropsARegistrarWithNothingLeft(t *testing.T) {
	left := settleUnmappedRegistrars(
		[]UnmappedRegistrar{{EscrowID: "gone", ContactCount: 2, HostCount: 3}},
		[]RefiledRegistrar{{EscrowID: "gone", ContactsRefiled: 2}},
	)
	assert.Empty(t, left)
}

func TestCheckContactsRefiled(t *testing.T) {
	t.Run("a database staged before contacts were refiled", func(t *testing.T) {
		db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "old.db"))
		require.NoError(t, err)
		defer db.Close()
		check, removed, err := checkContactsRefiled(db)
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.Zero(t, removed)
	})

	t.Run("refiled contacts are to acknowledge, with the registrar they are staged under", func(t *testing.T) {
		db := refileDB(t)
		_, err := refileContactsOfUnmappedRegistrars(context.Background(), db, []UnmappedRegistrar{{EscrowID: "gone", Name: "Gone Ltd", ContactCount: 4}})
		require.NoError(t, err)
		// As the staged database has it: the sponsor's ID is its ClID by now.
		_, err = db.Exec(`UPDATE contacts SET clID = '1-alpha' WHERE clID = 'alpha'`)
		require.NoError(t, err)

		check, removed, err := checkContactsRefiled(db)
		require.NoError(t, err)
		assert.False(t, check.Passed)
		assert.Equal(t, "acknowledge", string(check.Severity))
		assert.Equal(t, 2, check.AffectedCount)
		assert.EqualValues(t, 1, removed)
		assert.Contains(t, check.Message, "2 contact(s) of 1 registrar(s)")
		assert.Contains(t, check.Message, "1 more of their contacts")
		assert.Equal(t, []map[string]any{
			{"registrarInDeposit": "gone", "registrarName": "Gone Ltd", "contact": "one-sponsor", "filedUnder": "1-alpha", "domains": 1},
			{"registrarInDeposit": "gone", "registrarName": "Gone Ltd", "contact": "two-domains", "filedUnder": "beta", "domains": 2},
		}, check.SampledItems)

		// The acknowledgement carries each contact: accepting is accepting each.
		report := &QAReport{}
		report.AddCheck(check)
		acks := acknowledgements(report)
		require.Len(t, acks, 1)
		assert.Len(t, acks[0].Items, 2)
	})

	t.Run("contacts that were only left out need no acceptance", func(t *testing.T) {
		db := refileDB(t)
		_, err := db.Exec(`DELETE FROM domains`)
		require.NoError(t, err)
		_, err = refileContactsOfUnmappedRegistrars(context.Background(), db, []UnmappedRegistrar{{EscrowID: "gone", ContactCount: 4}})
		require.NoError(t, err)
		check, removed, err := checkContactsRefiled(db)
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.EqualValues(t, 4, removed)
	})
}
