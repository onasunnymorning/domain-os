package activities

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// notStaged are the tables of the base database that buildStagedDatabase
// leaves behind on purpose, each with the reason. Anything else the base
// database holds has to reach the staged one.
var notStaged = map[string]string{}

// baseDatabaseForStaging builds a base database (ryde.db) the way
// BuildStagingDatabase does, from made-up CSVs, and returns its path. The
// DNSSEC CSV is written unless withoutDNSSEC.
func baseDatabaseForStaging(t *testing.T, dir string, withoutDNSSEC bool) string {
	t.Helper()
	base := filepath.Join(dir, "escrow")
	write := func(suffix string, lines ...string) {
		t.Helper()
		require.NoError(t, os.WriteFile(base+suffix, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	}
	write("-contacts.csv", "id,roid,voice,fax,email,clid,crrr,crdate,uprr,update",
		"c1,C1-EX,,,c1@example.test,E1,E1,2020-01-01T00:00:00Z,,")
	write("-contactPostalInfo.csv", "contact_id,type,name,org,street1,street2,street3,city,sp,pc,cc",
		"c1,int,A Name,,1 Some Street,,,Somewhere,,1000,BE")
	write("-domains.csv", "name,roid,uname,idntableid,originalname,registrant,clid,crrr,crdate,exdate,uprr,update",
		"signed.example,D1-EX,signed.example,,,c1,E1,E1,2020-01-01T00:00:00Z,2030-01-01T00:00:00Z,,",
		"unsigned.example,D2-EX,unsigned.example,,,c1,E1,E1,2020-01-01T00:00:00Z,2030-01-01T00:00:00Z,,")
	if !withoutDNSSEC {
		write("-DomainDnssec.csv", "DomainName,KeyTag,Algorithm,DigestType,Digest",
			"signed.example,12345,13,2,49FD46E6C4B45C55D4AC49FD46E6C4B45C55D4AC49FD46E6C4B45C55D4AC49FD",
			"signed.example,54321,8,2,AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12")
	}
	write("-domainTransfers.csv", "name,status,reRr,reDate,acRr,acDate,exDate",
		"unsigned.example,pending,E2,2026-03-01T10:00:00Z,E1,2026-03-06T10:00:00Z,2031-01-01T00:00:00Z")

	path := filepath.Join(dir, "ryde.db")
	svc := services.NewCSVToSQLiteService(base)
	require.NoError(t, svc.ConvertToSQLite(path, nil))
	require.NoError(t, svc.Close())

	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`INSERT INTO registrar_mapping (escrow_id, registrar_clid) VALUES ('E1', 'sponsor'), ('E2', 'gaining')`)
	require.NoError(t, err)
	return path
}

// tableRowCounts returns the row count of every table in the database at path.
func tableRowCounts(t *testing.T, path string) map[string]int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	require.NoError(t, err)
	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	counts := map[string]int{}
	for _, name := range names {
		var n int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM "`+name+`"`).Scan(&n))
		counts[name] = n
	}
	return counts
}

// The ingest steps and the QA gate read the staged database only. The DS
// records were loaded into the base database and never copied, so every
// domain was imported without them and nothing said so.
func TestBuildStagedDatabase_StagesDSRecords(t *testing.T) {
	dir := t.TempDir()
	srcPath := baseDatabaseForStaging(t, dir, false)
	stagedPath := filepath.Join(dir, "staged-ryde.db")
	require.NoError(t, buildStagedDatabase(context.Background(), srcPath, stagedPath, "example", discardLogger{}))

	db, err := sql.Open("sqlite", stagedPath)
	require.NoError(t, err)
	defer db.Close()
	// The table is services.StagedDSRecordsTable, spelled out so that the test
	// SQL is constant.
	require.Equal(t, "domain_ds_records", services.StagedDSRecordsTable)
	rows, err := db.Query(`SELECT domain_name, key_tag, algorithm, digest_type, digest FROM domain_ds_records ORDER BY id`)
	require.NoError(t, err, "the staged database has the DS records table")
	defer rows.Close()
	var got [][5]string
	for rows.Next() {
		var r [5]string
		require.NoError(t, rows.Scan(&r[0], &r[1], &r[2], &r[3], &r[4]))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, [][5]string{
		{"signed.example", "12345", "13", "2", "49FD46E6C4B45C55D4AC49FD46E6C4B45C55D4AC49FD46E6C4B45C55D4AC49FD"},
		{"signed.example", "54321", "8", "2", "AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12"},
	}, got)

	// The importer reads them a batch of domains at a time, by name.
	var indexed int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i WHERE i.name = 'domain_name'`,
		services.StagedDSRecordsTable).Scan(&indexed))
	assert.Positive(t, indexed, "the staged DS records are indexed by domain name")
}

// IngestContacts reads a contact's postal info and statuses from the staged
// database. The postal info was loaded into the base database and never
// copied, so every contact was imported without a name or an address.
func TestBuildStagedDatabase_StagesContactPostalInfo(t *testing.T) {
	dir := t.TempDir()
	srcPath := baseDatabaseForStaging(t, dir, false)
	stagedPath := filepath.Join(dir, "staged-ryde.db")
	require.NoError(t, buildStagedDatabase(context.Background(), srcPath, stagedPath, "example", discardLogger{}))

	db, err := sql.Open("sqlite", stagedPath)
	require.NoError(t, err)
	defer db.Close()
	require.Equal(t, "contact_postal_info", services.StagedContactPostalInfoTable)
	var got [11]sql.NullString
	require.NoError(t, db.QueryRow(`SELECT contact_id, type, name, org, street1, street2, street3, city, state_province, postal_code, country_code FROM contact_postal_info`).
		Scan(&got[0], &got[1], &got[2], &got[3], &got[4], &got[5], &got[6], &got[7], &got[8], &got[9], &got[10]), "the staged database has the contact's postal info")
	var row [11]string
	for i, v := range got {
		row[i] = v.String
	}
	assert.Equal(t, [11]string{"c1", "int", "A Name", "", "1 Some Street", "", "", "Somewhere", "", "1000", "BE"}, row)

	// The importer reads both a batch of contacts at a time, by contact ID.
	for _, table := range []string{services.StagedContactPostalInfoTable, services.StagedContactStatusesTable} {
		var indexed int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i WHERE i.name = 'contact_id'`, table).Scan(&indexed))
		assert.Positive(t, indexed, "%s is indexed by contact ID", table)
	}
}

// A table the base database has and the staged one lacks is data that no
// ingest step will see. Each one is either staged or named in notStaged.
func TestBuildStagedDatabase_StagesEveryTable(t *testing.T) {
	dir := t.TempDir()
	srcPath := baseDatabaseForStaging(t, dir, false)
	stagedPath := filepath.Join(dir, "staged-ryde.db")
	require.NoError(t, buildStagedDatabase(context.Background(), srcPath, stagedPath, "example", discardLogger{}))

	base := tableRowCounts(t, srcPath)
	staged := tableRowCounts(t, stagedPath)
	// The tables that exist only when their CSV was staged are part of this.
	require.Contains(t, base, services.StagedDSRecordsTable)
	require.Contains(t, base, services.StagedDomainTransfersTable)
	for table, n := range base {
		if reason, ok := notStaged[table]; ok {
			assert.NotContains(t, staged, table, "%s is listed as not staged (%s) and is staged: remove it from notStaged", table, reason)
			continue
		}
		if assert.Contains(t, staged, table, "the base database has %s and the staged database does not", table) {
			assert.Equal(t, n, staged[table], "rows of %s", table)
		}
	}

	// Registrar IDs are still mapped on the way.
	db, err := sql.Open("sqlite", stagedPath)
	require.NoError(t, err)
	defer db.Close()
	var sponsor, gaining string
	require.NoError(t, db.QueryRow(`SELECT clid FROM domains WHERE name = 'signed.example'`).Scan(&sponsor))
	require.NoError(t, db.QueryRow(`SELECT re_rr FROM `+services.StagedDomainTransfersTable).Scan(&gaining))
	assert.Equal(t, "sponsor", sponsor)
	assert.Equal(t, "gaining", gaining)
}

// The DS records table is absent from the staged database when the base
// database has none: that is how the importer tells "no DNSSEC data was
// staged" (leave stored DS records alone) from "no domain is signed" (clear
// them).
func TestBuildStagedDatabase_NoDSRecordsTableWhenNotStaged(t *testing.T) {
	dir := t.TempDir()
	srcPath := baseDatabaseForStaging(t, dir, true)
	stagedPath := filepath.Join(dir, "staged-ryde.db")
	require.NoError(t, buildStagedDatabase(context.Background(), srcPath, stagedPath, "example", discardLogger{}))

	assert.NotContains(t, tableRowCounts(t, srcPath), services.StagedDSRecordsTable)
	assert.NotContains(t, tableRowCounts(t, stagedPath), services.StagedDSRecordsTable)
}

func TestCheckStagedDSRecords(t *testing.T) {
	t.Run("the staged database has the DS records", func(t *testing.T) {
		dir := t.TempDir()
		stagedPath := filepath.Join(dir, "staged-ryde.db")
		require.NoError(t, buildStagedDatabase(context.Background(), baseDatabaseForStaging(t, dir, false), stagedPath, "example", discardLogger{}))
		db, err := sql.Open("sqlite", stagedPath)
		require.NoError(t, err)
		defer db.Close()

		summary := map[string]int64{}
		check, err := checkStagedDSRecords(db, summary)
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.Equal(t, "The deposit holds 2 DS record(s) for 1 domain(s)", check.Message)
		assert.Equal(t, map[string]int64{"ds_records": 2, "domains_signed": 1}, summary)
	})

	t.Run("the staged database has no DS records table", func(t *testing.T) {
		dir := t.TempDir()
		stagedPath := filepath.Join(dir, "staged-ryde.db")
		require.NoError(t, buildStagedDatabase(context.Background(), baseDatabaseForStaging(t, dir, true), stagedPath, "example", discardLogger{}))
		db, err := sql.Open("sqlite", stagedPath)
		require.NoError(t, err)
		defer db.Close()

		summary := map[string]int64{}
		check, err := checkStagedDSRecords(db, summary)
		require.NoError(t, err)
		assert.False(t, check.Passed)
		assert.Equal(t, "warning", check.Severity, "it does not fail the gate: the staged database cannot say whether a domain is signed")
		assert.Contains(t, check.Message, "holds no DNSSEC data")
		assert.Empty(t, summary)
	})
}

func TestCheckStagedContactPostalInfo(t *testing.T) {
	staged := func(t *testing.T) *sql.DB {
		t.Helper()
		dir := t.TempDir()
		stagedPath := filepath.Join(dir, "staged-ryde.db")
		require.NoError(t, buildStagedDatabase(context.Background(), baseDatabaseForStaging(t, dir, false), stagedPath, "example", discardLogger{}))
		db, err := sql.Open("sqlite", stagedPath)
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}

	t.Run("the staged database has the postal info", func(t *testing.T) {
		db := staged(t)
		_, err := db.Exec(`INSERT INTO contacts (id, clid) VALUES ('c2', 'sponsor')`)
		require.NoError(t, err)

		summary := map[string]int64{}
		check, err := checkStagedContactPostalInfo(db, summary)
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.Equal(t, "The deposit holds 1 postal info record(s) for 1 contact(s); 1 contact(s) have none", check.Message)
		assert.Equal(t, map[string]int64{"contact_postal_info": 1, "contacts_without_postal_info": 1}, summary)
	})

	t.Run("every record is complete", func(t *testing.T) {
		summary := map[string]int64{}
		check, err := checkStagedContactPostalInfoComplete(staged(t), summary)
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.Equal(t, map[string]int64{"contact_postal_info_incomplete": 0, "contact_postal_info_without_name": 0,
			"contact_postal_info_without_city": 0, "contact_postal_info_without_country": 0}, summary)
	})

	// Blank fields are imported blank; the gate says how many before the
	// operator confirms, by contact ID and never by name or address.
	t.Run("records with a blank name, city or country code are counted", func(t *testing.T) {
		db := staged(t)
		for _, row := range [][]any{
			{"c-blank-1", "int", "A Registrant", "", nil},
			{"c-blank-1", "loc", "  ", "Exampleville", "US"},
			{"c-blank-2", "int", "A Registrant", "", "US"},
			{"c-whole", "int", "A Registrant", "Exampleville", "US"},
		} {
			_, err := db.Exec(`INSERT INTO contact_postal_info (contact_id, type, name, city, country_code) VALUES (?, ?, ?, ?, ?)`, row...)
			require.NoError(t, err)
		}

		summary := map[string]int64{}
		check, err := checkStagedContactPostalInfoComplete(db, summary)
		require.NoError(t, err)
		assert.False(t, check.Passed)
		assert.Equal(t, "warning", check.Severity, "it does not close the gate: the deposit cannot be made to say more")
		assert.Equal(t, 2, check.AffectedCount)
		assert.Equal(t, []map[string]string{
			{"contact": "c-blank-1", "missing": "name, city, country code"},
			{"contact": "c-blank-2", "missing": "city"},
		}, check.SampledItems, "a row per contact with named columns, which is what the report viewer draws")
		assert.Equal(t, map[string]int64{"contact_postal_info_incomplete": 3, "contact_postal_info_without_name": 1,
			"contact_postal_info_without_city": 2, "contact_postal_info_without_country": 1}, summary)
		assert.Contains(t, check.Message, "3 postal info record(s) of 2 contact(s) lack a required field: 1 have no name, 2 no city, 1 no country code")
	})

	// A staged database built before postal info was staged, and reused.
	t.Run("the staged database has no postal info table", func(t *testing.T) {
		db := staged(t)
		_, err := db.Exec(`DROP TABLE contact_postal_info`)
		require.NoError(t, err)

		summary := map[string]int64{}
		check, err := checkStagedContactPostalInfo(db, summary)
		require.NoError(t, err)
		assert.False(t, check.Passed)
		assert.Equal(t, "warning", check.Severity, "it does not fail the gate: nothing stored is lost by importing without it")
		assert.Contains(t, check.Message, "holds no contact postal info")
		assert.Empty(t, summary)
	})
}

// CleanOrphanedContacts deletes contacts from the base database. Their
// statuses and postal info have to go with them. The statuses were deleted by
// a column the table does not have, which failed with a warning every time,
// and the postal info was not deleted at all.
func TestDeleteRowsOfMissingContacts(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", baseDatabaseForStaging(t, dir, false))
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`
		INSERT INTO contacts (id, clid) VALUES ('gone', 'E1');
		INSERT INTO contact_statuses (contact_id, status) VALUES ('c1', 'ok'), ('gone', 'ok'), ('gone', 'linked');
		INSERT INTO contact_postal_info (contact_id, type, name, city, country_code) VALUES ('gone', 'int', 'A Name', 'Somewhere', 'BE');
		DELETE FROM contacts WHERE id = 'gone';`)
	require.NoError(t, err)

	deleted, err := deleteRowsOfMissingContacts(context.Background(), db)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"contact_statuses": 2, "contact_postal_info": 1}, deleted)

	counts := tableRowCounts(t, filepath.Join(dir, "ryde.db"))
	assert.Equal(t, 1, counts["contact_statuses"], "the contact that is still there keeps its status")
	assert.Equal(t, 1, counts["contact_postal_info"], "and its postal info")

	// A base database without one of the tables is not an error.
	_, err = db.Exec(`DROP TABLE contact_postal_info`)
	require.NoError(t, err)
	deleted, err = deleteRowsOfMissingContacts(context.Background(), db)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"contact_statuses": 0}, deleted)
}
