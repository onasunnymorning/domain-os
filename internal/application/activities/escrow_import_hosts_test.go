package activities

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sharedHostsBase builds a base database (ryde.db) the way a deposit from a
// registry with one host object per name looks: every host once, almost all
// of them under one catch-all registrar. All of it is made up.
//
//	a.example (E1)  ns.shared.test, ns1.a.example
//	b.example (E2)  ns.shared.test, ns1.a.example
//	c.example (E3)  ns.shared.test, ns.own.test
//	d.example (E1)  ns.gone.example
//
// ns.shared.test is external and used by three registrars; ns1.a.example is
// under a.example and used by its sponsor and by another registrar;
// ns.own.test is already its user's; unused.other.test is used by nobody;
// ns.gone.example is under the TLD and under no domain of the deposit, and
// has no addresses.
func sharedHostsBase(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "ryde.db")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE contacts (id TEXT PRIMARY KEY, clid TEXT, crrr TEXT, uprr TEXT);
		CREATE TABLE domains (name TEXT PRIMARY KEY, roid TEXT, registrant TEXT, clid TEXT, crrr TEXT, uprr TEXT);
		CREATE TABLE hosts (name TEXT PRIMARY KEY, roid TEXT, clid TEXT, crrr TEXT, crdate TEXT, uprr TEXT, "update" TEXT);
		CREATE TABLE host_addresses (id INTEGER PRIMARY KEY AUTOINCREMENT, host_name TEXT NOT NULL, ip_address TEXT NOT NULL, ip_version TEXT);
		CREATE TABLE host_statuses (id INTEGER PRIMARY KEY AUTOINCREMENT, host_name TEXT NOT NULL, status TEXT NOT NULL);
		CREATE TABLE domain_nameservers (id INTEGER PRIMARY KEY AUTOINCREMENT, domain_name TEXT NOT NULL, nameserver TEXT NOT NULL);
		CREATE TABLE registrar_mapping (escrow_id TEXT PRIMARY KEY, registrar_clid TEXT);

		INSERT INTO registrar_mapping VALUES ('E1', 'rar-one'), ('E2', 'rar-two'), ('E3', 'rar-three'), ('E9', 'catchall');
		INSERT INTO domains (name, roid, clid, crrr) VALUES
			('a.example', 'D1', 'E1', 'E1'), ('b.example', 'D2', 'E2', 'E2'),
			('c.example', 'D3', 'E3', 'E3'), ('d.example', 'D4', 'E1', 'E1');
		INSERT INTO hosts (name, roid, clid, crrr, crdate) VALUES
			('ns.shared.test', 'H1', 'E9', 'E9', '2020-01-01T00:00:00Z'),
			('ns1.a.example', 'H2', 'E9', 'E9', '2020-01-01T00:00:00Z'),
			('unused.other.test', 'H3', 'E9', 'E9', '2020-01-01T00:00:00Z'),
			('ns.own.test', 'H4', 'E3', 'E3', '2020-01-01T00:00:00Z'),
			('ns.gone.example', 'H5', 'E9', 'E9', '2020-01-01T00:00:00Z');
		INSERT INTO host_addresses (host_name, ip_address, ip_version) VALUES ('ns1.a.example', '192.0.2.1', 'v4');
		INSERT INTO host_statuses (host_name, status) VALUES ('ns.shared.test', 'linked'), ('ns1.a.example', 'linked');
		INSERT INTO domain_nameservers (domain_name, nameserver) VALUES
			('a.example', 'ns.shared.test'), ('a.example', 'ns1.a.example'),
			('b.example', 'ns.shared.test'), ('b.example', 'ns1.a.example'),
			('c.example', 'ns.shared.test'), ('c.example', 'ns.own.test'),
			('d.example', 'ns.gone.example');`)
	require.NoError(t, err)
	return path
}

// stagedSharedHosts stages sharedHostsBase and opens the result.
func stagedSharedHosts(t *testing.T) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	stagedPath := filepath.Join(dir, "staged-ryde.db")
	require.NoError(t, buildStagedDatabase(context.Background(), sharedHostsBase(t, dir), stagedPath, "example", discardLogger{}))
	db, err := sql.Open("sqlite", stagedPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	// One connection, as buildStagedDatabase has: a host statement that asked
	// the pool for a second one would wait for ever.
	db.SetMaxOpenConns(1)
	return db
}

// stagedHostSponsors returns the sponsors of each host name, in order.
func stagedHostSponsors(t *testing.T, db *sql.DB) map[string][]string {
	t.Helper()
	rows, err := db.Query(`SELECT name, clid FROM hosts ORDER BY name, clid`)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var name, clid string
		require.NoError(t, rows.Scan(&name, &clid))
		out[name] = append(out[name], clid)
	}
	require.NoError(t, rows.Err())
	return out
}

func checkByRule(t *testing.T, checks []QACheck, rule string) QACheck {
	t.Helper()
	for _, c := range checks {
		if c.Rule == rule {
			return c
		}
	}
	t.Fatalf("no check %s", rule)
	return QACheck{}
}

func TestBuildStagedDatabase_HostsArePerRegistrar(t *testing.T) {
	db := stagedSharedHosts(t)

	assert.Equal(t, map[string][]string{
		// External and used by three registrars: each has its own, and the
		// deposit's stays with its sponsor.
		"ns.shared.test": {"catchall", "rar-one", "rar-three", "rar-two"},
		// Under a.example: the deposit's object is a.example's sponsor's,
		// whatever the deposit said, and rar-two, which uses the name too,
		// has its own copy.
		"ns1.a.example": {"rar-one", "rar-two"},
		// Used by nobody: as the deposit has it.
		"unused.other.test": {"catchall"},
		// Already its only user's.
		"ns.own.test": {"rar-three"},
		// Under the TLD, under no domain of the deposit: its user gets its
		// own like any other, and the deposit's stays.
		"ns.gone.example": {"catchall", "rar-one"},
	}, stagedHostSponsors(t, db))

	// A registrar has one host of a name.
	var duplicates int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM (SELECT 1 FROM hosts GROUP BY name, clid HAVING COUNT(*) > 1)`).Scan(&duplicates))
	assert.Zero(t, duplicates)

	// No link joins a domain to another registrar's host.
	var cross int
	require.NoError(t, db.QueryRow(`
		SELECT COUNT(*)
		FROM domain_nameservers dn JOIN domains d ON d.name = dn.domain_name
		WHERE NOT EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver AND h.clid = d.clid)`).Scan(&cross))
	assert.Zero(t, cross)

	// A copy has the deposit host's dates and no ROID of its own yet; the
	// object that was moved keeps the deposit's ROID.
	var roid sql.NullString
	var crdate string
	require.NoError(t, db.QueryRow(`SELECT roid, crdate FROM hosts WHERE name = 'ns.shared.test' AND clid = 'rar-two'`).Scan(&roid, &crdate))
	assert.False(t, roid.Valid)
	assert.Equal(t, "2020-01-01T00:00:00Z", crdate)
	require.NoError(t, db.QueryRow(`SELECT roid FROM hosts WHERE name = 'ns1.a.example' AND clid = 'rar-one'`).Scan(&roid))
	assert.Equal(t, "H2", roid.String)
}

func TestConformStagedHosts_ChangesNothingTheSecondTime(t *testing.T) {
	db := stagedSharedHosts(t)
	before := stagedHostSponsors(t, db)

	res, err := conformStagedHosts(context.Background(), db, "example")
	require.NoError(t, err)
	assert.Equal(t, hostConformance{InDeposit: 10, After: 10}, res)
	assert.Equal(t, before, stagedHostSponsors(t, db))
}

func TestConformStagedHosts_NeedsTheTLD(t *testing.T) {
	db := stagedSharedHosts(t)
	_, err := conformStagedHosts(context.Background(), db, " ")
	require.Error(t, err)
}

// A host-only registrar's hosts are handed to every registrar that uses them
// before staging (autoFixHostOnlyRegistrars). Each user keeps its own; the
// superordinate domain's sponsor, when it is not among them, is given one of
// the objects, and the registrar that lost it gets a copy back.
// Two registrars of the deposit can be mapped to one registrar here, each
// with its own host of a name. The importer keeps one host for a name and
// registrar, so staging must not refuse the deposit.
func TestConformStagedHosts_TwoObjectsOfOneNameAndRegistrar(t *testing.T) {
	db := stagedSharedHosts(t)
	_, err := db.Exec(`INSERT INTO hosts SELECT * FROM hosts WHERE name = 'ns.own.test' LIMIT 1`)
	require.NoError(t, err)

	res, err := conformStagedHosts(context.Background(), db, "example")
	require.NoError(t, err)
	assert.Zero(t, res.Created)
	assert.Zero(t, res.Responsored)
	assert.Equal(t, res.InDeposit, res.After)
}

func TestConformStagedHosts_InternalHostHeldByItsUsersOnly(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "staged.db"))
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE domains (name TEXT, clid TEXT);
		CREATE TABLE hosts (name TEXT, roid TEXT, clid TEXT, crrr TEXT, crdate TEXT, uprr TEXT, "update" TEXT);
		CREATE TABLE domain_nameservers (domain_name TEXT, nameserver TEXT);
		INSERT INTO domains VALUES ('a.example', 'rar-one'), ('b.example', 'rar-two'), ('c.example', 'rar-three');
		INSERT INTO hosts (name, clid) VALUES ('ns1.a.example', 'rar-two'), ('ns1.a.example', 'rar-three');
		INSERT INTO domain_nameservers VALUES ('b.example', 'ns1.a.example'), ('c.example', 'ns1.a.example');`)
	require.NoError(t, err)

	res, err := conformStagedHosts(context.Background(), db, "example")
	require.NoError(t, err)
	assert.Equal(t, hostConformance{InDeposit: 2, Responsored: 1, Created: 1, After: 3}, res)
	assert.Equal(t, map[string][]string{"ns1.a.example": {"rar-one", "rar-three", "rar-two"}}, stagedHostSponsors(t, db))
}

func TestCheckStagedHosts(t *testing.T) {
	ctx := context.Background()

	t.Run("staged hosts that follow the model pass", func(t *testing.T) {
		db := stagedSharedHosts(t)
		summary := map[string]int64{}
		checks, err := checkStagedHosts(ctx, db, "example", summary)
		require.NoError(t, err)
		require.Len(t, checks, 5)

		perRegistrar := checkByRule(t, checks, qaRuleHostsPerRegistrar)
		assert.True(t, perRegistrar.Passed)
		assert.Equal(t, "error", perRegistrar.Severity)
		assert.Equal(t, "5 host(s) in the deposit, 10 after each registrar was given its own (5 created, 1 moved to their superordinate domain's registrar). No domain links to another registrar's host", perRegistrar.Message)

		internal := checkByRule(t, checks, qaRuleHostsInternalSponsor)
		assert.True(t, internal.Passed)
		assert.Equal(t, "error", internal.Severity)

		copies := checkByRule(t, checks, qaRuleHostsInternalCopies)
		assert.True(t, copies.Passed, "another registrar's copy of a host under a domain is expected")
		assert.Equal(t, "info", copies.Severity)
		assert.Equal(t, 1, copies.AffectedCount)

		orphanGlue := checkByRule(t, checks, qaRuleHostsNoSuperordinateGlue)
		assert.True(t, orphanGlue.Passed)
		assert.Equal(t, "error", orphanGlue.Severity)

		orphans := checkByRule(t, checks, qaRuleHostsInternalNoSuperordinate)
		assert.False(t, orphans.Passed)
		assert.Equal(t, "warning", orphans.Severity, "not a reason to close the gate")
		assert.Equal(t, 1, orphans.AffectedCount)
		assert.Equal(t, []map[string]string{{"host": "ns.gone.example"}}, orphans.SampledItems)

		assert.Equal(t, map[string]int64{
			"hosts_in_deposit":                      5,
			"hosts_after_fanout":                    10,
			"hosts_created":                         5,
			"hosts_responsored":                     1,
			"hosts_internal":                        1,
			"hosts_internal_wrong_sponsor":          0,
			"hosts_internal_copies":                 1,
			"hosts_internal_no_superordinate":       1,
			"hosts_no_superordinate_with_addresses": 0,
			"host_links_cross_sponsor":              0,
		}, summary)
	})

	// A host under the TLD with addresses and no domain above it would put
	// address records in the zone for a name nothing delegates to.
	t.Run("a host with addresses and no superordinate domain closes the gate", func(t *testing.T) {
		db := stagedSharedHosts(t)
		_, err := db.Exec(`INSERT INTO host_addresses (host_name, ip_address, ip_version) VALUES ('ns.gone.example', '192.0.2.9', 'v4')`)
		require.NoError(t, err)

		checks, err := checkStagedHosts(ctx, db, "example", map[string]int64{})
		require.NoError(t, err)
		orphanGlue := checkByRule(t, checks, qaRuleHostsNoSuperordinateGlue)
		assert.False(t, orphanGlue.Passed)
		assert.Equal(t, "error", orphanGlue.Severity)
		assert.Equal(t, 1, orphanGlue.AffectedCount)
		assert.Equal(t, []map[string]string{{"host": "ns.gone.example"}}, orphanGlue.SampledItems)
		assert.True(t, checkByRule(t, checks, qaRuleHostsInternalNoSuperordinate).Passed, "counted once, where it blocks")
	})

	// A staged database already in storage is reused as it is, so one built
	// before hosts were made per registrar reaches the gate as the deposit
	// has it. The gate closes and says to build it again.
	t.Run("a staged database built before hosts were made per registrar fails", func(t *testing.T) {
		dir := t.TempDir()
		base := sharedHostsBase(t, dir)
		db, err := sql.Open("sqlite", base)
		require.NoError(t, err)
		defer db.Close()
		// What staging did before: the deposit's IDs replaced by ClIDs.
		_, err = db.Exec(`
			UPDATE hosts SET clid = (SELECT registrar_clid FROM registrar_mapping WHERE escrow_id = clid);
			UPDATE domains SET clid = (SELECT registrar_clid FROM registrar_mapping WHERE escrow_id = clid);`)
		require.NoError(t, err)

		summary := map[string]int64{}
		checks, err := checkStagedHosts(ctx, db, "example", summary)
		require.NoError(t, err)

		perRegistrar := checkByRule(t, checks, qaRuleHostsPerRegistrar)
		assert.False(t, perRegistrar.Passed)
		assert.Equal(t, 6, perRegistrar.AffectedCount)
		assert.Equal(t, "6 link(s) join a domain to a host of another registrar (5 host(s) staged). The staging database was built before hosts were made per registrar: delete it and build it again", perRegistrar.Message)
		assert.Len(t, perRegistrar.SampledItems, 6)

		internal := checkByRule(t, checks, qaRuleHostsInternalSponsor)
		assert.False(t, internal.Passed)
		assert.Equal(t, 1, internal.AffectedCount)
		assert.Equal(t, []map[string]string{{"host": "ns1.a.example", "superordinateDomain": "a.example", "domainClID": "rar-one"}}, internal.SampledItems)

		assert.Equal(t, int64(5), summary["hosts_in_deposit"])
		assert.Equal(t, int64(5), summary["hosts_after_fanout"])
	})

	t.Run("a domain linked to another registrar's host fails", func(t *testing.T) {
		db := stagedSharedHosts(t)
		_, err := db.Exec(`DELETE FROM hosts WHERE name = 'ns1.a.example' AND clid = 'rar-two'`)
		require.NoError(t, err)

		checks, err := checkStagedHosts(ctx, db, "example", map[string]int64{})
		require.NoError(t, err)
		perRegistrar := checkByRule(t, checks, qaRuleHostsPerRegistrar)
		assert.False(t, perRegistrar.Passed)
		assert.Equal(t, 1, perRegistrar.AffectedCount)
		assert.Equal(t, []map[string]string{{"domain": "b.example", "host": "ns1.a.example", "domainClID": "rar-two"}}, perRegistrar.SampledItems)
		assert.True(t, checkByRule(t, checks, qaRuleHostsInternalSponsor).Passed)
	})

	t.Run("without a TLD nothing is verified", func(t *testing.T) {
		db := stagedSharedHosts(t)
		checks, err := checkStagedHosts(ctx, db, "", map[string]int64{})
		require.NoError(t, err)
		for _, rule := range []string{qaRuleHostsPerRegistrar, qaRuleHostsInternalSponsor, qaRuleHostsNoSuperordinateGlue} {
			c := checkByRule(t, checks, rule)
			assert.False(t, c.Passed, rule)
			assert.Equal(t, -1, c.AffectedCount, rule)
		}
	})
}
