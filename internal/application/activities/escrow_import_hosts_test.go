package activities

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/services"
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
		// External and used by three registrars: each has its own. The
		// deposit's, which no domain of its registrar uses, is not staged.
		"ns.shared.test": {"rar-one", "rar-three", "rar-two"},
		// Under a.example: a.example's registrar has its own, and so has
		// rar-two, which uses the name too.
		"ns1.a.example": {"rar-one", "rar-two"},
		// Already its only user's.
		"ns.own.test": {"rar-three"},
		// Under the TLD, under no domain of the deposit: its user gets its
		// own like any other.
		"ns.gone.example": {"rar-one"},
		// unused.other.test is used by nobody and is not staged, whatever
		// the deposit says of it.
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

	// A copy has the deposit host's dates and no ROID of its own yet.
	var roid sql.NullString
	var crdate string
	require.NoError(t, db.QueryRow(`SELECT roid, crdate FROM hosts WHERE name = 'ns.shared.test' AND clid = 'rar-two'`).Scan(&roid, &crdate))
	assert.False(t, roid.Valid)
	assert.Equal(t, "2020-01-01T00:00:00Z", crdate)

	// rar-two's host under rar-one's domain is imported without addresses;
	// rar-one's keeps them.
	rows, err := db.Query(`SELECT name, clid FROM ` + stagedHostsWithoutAddressesTable)
	require.NoError(t, err)
	defer rows.Close()
	var without []string
	for rows.Next() {
		var name, clid string
		require.NoError(t, rows.Scan(&name, &clid))
		without = append(without, name+"|"+clid)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"ns1.a.example|rar-two"}, without)
}

func TestConformStagedHosts_ChangesNothingTheSecondTime(t *testing.T) {
	db := stagedSharedHosts(t)
	before := stagedHostSponsors(t, db)

	res, err := conformStagedHosts(context.Background(), db, "example")
	require.NoError(t, err)
	assert.Equal(t, hostConformance{InDeposit: 7, WithoutAddresses: 1, After: 7}, res)
	assert.Equal(t, before, stagedHostSponsors(t, db))
}

func TestConformStagedHosts_NeedsTheTLD(t *testing.T) {
	db := stagedSharedHosts(t)
	_, err := conformStagedHosts(context.Background(), db, " ")
	require.Error(t, err)
}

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
	assert.Zero(t, res.Dropped)
	assert.Equal(t, res.InDeposit, res.After)
}

// A host-only registrar's hosts are handed to every registrar that uses them
// before staging (autoFixHostOnlyRegistrars). Each user keeps its own, and
// the superordinate domain's registrar, which does not use the name, gets
// none.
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
	assert.Equal(t, hostConformance{InDeposit: 2, WithoutAddresses: 2, After: 2}, res)
	assert.Equal(t, map[string][]string{"ns1.a.example": {"rar-three", "rar-two"}}, stagedHostSponsors(t, db))
}

func TestCheckStagedHosts(t *testing.T) {
	ctx := context.Background()

	t.Run("staged hosts that follow the model pass", func(t *testing.T) {
		db := stagedSharedHosts(t)
		summary := map[string]int64{}
		checks, err := checkStagedHosts(ctx, db, "example", summary)
		require.NoError(t, err)
		require.Len(t, checks, 7)

		perRegistrar := checkByRule(t, checks, qaRuleHostsPerRegistrar)
		assert.True(t, perRegistrar.Passed)
		assert.Equal(t, "error", perRegistrar.Severity)
		assert.Equal(t, "5 host(s) in the deposit, 7 staged: 6 created for registrars that use a name and had no host of it, 4 left out because no domain of their registrar uses them. No domain links to another registrar's host", perRegistrar.Message)

		unused := checkByRule(t, checks, qaRuleHostsUnused)
		assert.True(t, unused.Passed)
		assert.Equal(t, "error", unused.Severity)

		copyAddresses := checkByRule(t, checks, qaRuleHostsCopiesAddresses)
		assert.True(t, copyAddresses.Passed)
		assert.Equal(t, "error", copyAddresses.Severity)

		glueMissing := checkByRule(t, checks, qaRuleHostsGlueMissing)
		assert.True(t, glueMissing.Passed)
		assert.Equal(t, "warning", glueMissing.Severity)

		copies := checkByRule(t, checks, qaRuleHostsInternalCopies)
		assert.True(t, copies.Passed, "another registrar's copy of a host under a domain is expected")
		assert.Equal(t, "info", copies.Severity)
		assert.Equal(t, 1, copies.AffectedCount)
		assert.Equal(t, []map[string]string{{"host": "ns1.a.example", "clID": "rar-two", "superordinateDomain": "a.example", "superordinateDomainClID": "rar-one"}}, copies.SampledItems, "the hosts counted are listed, with the domain each is under and who sponsors it")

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
			"hosts_after_fanout":                    7,
			"hosts_created":                         6,
			"hosts_dropped_unused":                  4,
			"hosts_without_addresses":               1,
			"hosts_unused":                          0,
			"hosts_internal":                        1,
			"hosts_internal_copies":                 1,
			"hosts_copies_with_addresses":           0,
			"hosts_internal_no_superordinate":       1,
			"hosts_no_superordinate_with_addresses": 0,
			"hosts_glue_missing":                    0,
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

		// Nothing the catch-all registrar holds is used by a domain of its own.
		unused := checkByRule(t, checks, qaRuleHostsUnused)
		assert.False(t, unused.Passed)
		assert.Equal(t, 4, unused.AffectedCount)

		// The catch-all's ns1.a.example is under rar-one's domain and would
		// be imported with the address.
		copyAddresses := checkByRule(t, checks, qaRuleHostsCopiesAddresses)
		assert.False(t, copyAddresses.Passed)
		assert.Equal(t, []map[string]string{{"host": "ns1.a.example", "clID": "catchall", "superordinateDomain": "a.example"}}, copyAddresses.SampledItems)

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
		assert.True(t, checkByRule(t, checks, qaRuleHostsUnused).Passed)
	})

	t.Run("a host no domain of its registrar uses fails", func(t *testing.T) {
		db := stagedSharedHosts(t)
		_, err := db.Exec(`INSERT INTO hosts (name, clid) VALUES ('unused.other.test', 'catchall')`)
		require.NoError(t, err)

		checks, err := checkStagedHosts(ctx, db, "example", map[string]int64{})
		require.NoError(t, err)
		unused := checkByRule(t, checks, qaRuleHostsUnused)
		assert.False(t, unused.Passed)
		assert.Equal(t, []map[string]string{{"host": "unused.other.test", "clID": "catchall"}}, unused.SampledItems)
	})

	// a.example's own nameserver under it, with no addresses: no glue.
	t.Run("a nameserver under its domain without addresses is a warning", func(t *testing.T) {
		db := stagedSharedHosts(t)
		_, err := db.Exec(`DELETE FROM host_addresses`)
		require.NoError(t, err)

		checks, err := checkStagedHosts(ctx, db, "example", map[string]int64{})
		require.NoError(t, err)
		glueMissing := checkByRule(t, checks, qaRuleHostsGlueMissing)
		assert.False(t, glueMissing.Passed)
		assert.Equal(t, "warning", glueMissing.Severity)
		assert.Equal(t, []map[string]string{{"domain": "a.example", "host": "ns1.a.example"}}, glueMissing.SampledItems)
	})

	t.Run("without a TLD nothing is verified", func(t *testing.T) {
		db := stagedSharedHosts(t)
		checks, err := checkStagedHosts(ctx, db, "", map[string]int64{})
		require.NoError(t, err)
		for _, rule := range []string{qaRuleHostsPerRegistrar, qaRuleHostsUnused, qaRuleHostsCopiesAddresses, qaRuleHostsNoSuperordinateGlue} {
			c := checkByRule(t, checks, rule)
			assert.False(t, c.Passed, rule)
			assert.Equal(t, -1, c.AffectedCount, rule)
		}
	})
}

// The live count is compared only when it is one. The admin API stops
// counting at 100,000, and a TLD with more domains than that used to fail
// the check with the cap reported as its number of domains.
func TestDomainCountCheck(t *testing.T) {
	t.Run("an exact count that matches passes, however large", func(t *testing.T) {
		c := domainCountCheck(145373, liveDomainCount{Count: 145373})
		assert.True(t, c.Passed)
		assert.Equal(t, "error", c.Severity)
		assert.Equal(t, "Staged: 145373, Live: 145373", c.Message)
	})
	t.Run("an exact count that differs is a mismatch", func(t *testing.T) {
		c := domainCountCheck(145373, liveDomainCount{Count: 145370})
		assert.False(t, c.Passed)
		assert.Equal(t, "Count mismatch — Staged: 145373, Live: 145370, Delta: -3", c.Message)
		assert.EqualValues(t, 145370, c.Actual)
	})
	t.Run("a capped count below the staged one is not compared", func(t *testing.T) {
		c := domainCountCheck(145373, liveDomainCount{Count: 100000, Capped: true})
		assert.False(t, c.Passed)
		assert.Contains(t, c.Message, "Not compared")
		assert.Contains(t, c.Message, "counting stopped at 100000")
		assert.NotContains(t, c.Message, "mismatch")
		assert.Zero(t, c.Actual)
	})
	t.Run("a capped count at or above the staged one is a mismatch", func(t *testing.T) {
		for _, staged := range []int64{99999, 100000} {
			c := domainCountCheck(staged, liveDomainCount{Count: 100000, Capped: true})
			assert.False(t, c.Passed, staged)
			assert.Contains(t, c.Message, "Live: more than 100000", staged)
		}
	})
	t.Run("an estimate is not compared, even when it happens to match", func(t *testing.T) {
		c := domainCountCheck(145373, liveDomainCount{Count: 145373, Estimated: true})
		assert.False(t, c.Passed)
		assert.Contains(t, c.Message, "is an estimate")
	})
}

// What the admin API says about its count is read with the count.
func TestAPIDomainCount(t *testing.T) {
	t.Setenv("ADMIN_TOKEN", "made-up-for-this-test")
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RequestURI()
		_, _ = w.Write([]byte(`{"ObjectType":"Domain","Count":100000,"Capped":true}`))
	}))
	defer srv.Close()

	got, err := apiDomainCount(srv.Client(), srv.URL, "lat")
	require.NoError(t, err)
	assert.Equal(t, liveDomainCount{Count: 100000, Capped: true}, got)
	assert.Equal(t, "/domains/count?tld_equals=lat", asked)
}

func TestHostImportChecks(t *testing.T) {
	byRule := func(checks []VerificationCheck) map[string]VerificationCheck {
		out := map[string]VerificationCheck{}
		for _, c := range checks {
			out[c.Rule] = c
		}
		return out
	}

	t.Run("what is stored is what was staged", func(t *testing.T) {
		checks := hostImportChecks(services.HostImportVerification{
			StagedHosts: 7, LinkedHosts: 7, StagedLinks: 9, StoredLinks: 9, StagedAddresses: 1, StoredAddresses: 1,
		})
		require.Len(t, checks, 5)
		for _, c := range checks {
			assert.True(t, c.Passed, c.Rule)
		}
	})

	// The .blog trial: 853949 link rows staged, 853941 links stored, and
	// each report gave its own number without a word about the other.
	t.Run("repeated link rows are named, and do not fail", func(t *testing.T) {
		c := byRule(hostImportChecks(services.HostImportVerification{StagedLinks: 9, StoredLinks: 9, StagedLinkRepeats: 2}))["host_links"]
		assert.True(t, c.Passed)
		assert.Equal(t, "Staged: 9, Live: 9. 2 more staged row(s) repeat a link of the same domain to the same nameserver; a link is stored once, so they are not counted", c.Message)

		c = byRule(hostImportChecks(services.HostImportVerification{StagedLinks: 9, StoredLinks: 9}))["host_links"]
		assert.Equal(t, "Staged: 9, Live: 9", c.Message)
	})

	t.Run("every difference is reported", func(t *testing.T) {
		checks := byRule(hostImportChecks(services.HostImportVerification{
			StagedHosts: 7, LinkedHosts: 6, StagedLinks: 9, StoredLinks: 8, CrossSponsorLinks: 2,
			StagedAddresses: 3, StoredAddresses: 2, AddressesUnderAnothersDomain: 1,
			AddressDifferenceCount: 1,
			AddressDifferences:     []services.HostAddressDifference{{Host: "ns1.a.example", Address: "192.0.2.1", Staged: 1}},
		}))
		for _, rule := range []string{"host_links", "host_links_cross_sponsor", "hosts_linked", "host_addresses_under_anothers_domain"} {
			assert.False(t, checks[rule].Passed, rule)
			assert.Equal(t, "error", checks[rule].Severity, rule)
		}
		assert.False(t, checks["host_addresses"].Passed)
		assert.Equal(t, "warning", checks["host_addresses"].Severity)
		assert.Equal(t, "Link count mismatch — Staged: 9, Live: 8, Delta: -1", checks["host_links"].Message)
		assert.Equal(t, "2 link(s) join a domain to a host of another registrar", checks["host_links_cross_sponsor"].Message)
	})

	// The run that asked for this: 24 addresses staged, 25 stored, and the
	// report said only that. The extra one was another TLD's glue on a host
	// a domain of this TLD also uses.
	t.Run("an address that differs is named, with what it most likely is", func(t *testing.T) {
		c := byRule(hostImportChecks(services.HostImportVerification{
			StagedAddresses: 24, StoredAddresses: 25, AddressDifferenceCount: 1,
			AddressDifferences: []services.HostAddressDifference{{
				Host: "ns01.shared.example", Address: "192.0.2.113", Stored: 1,
				Registrars: []string{"rar-one"}, OtherTLDLinks: 39,
			}},
		}))["host_addresses"]
		assert.False(t, c.Passed)
		assert.Equal(t, "warning", c.Severity)
		assert.Equal(t, 1, c.AffectedCount)
		assert.Equal(t, "1 address(es) differ — Staged: 24, Live: 25, Delta: 1. 192.0.2.113 on ns01.shared.example is stored (rar-one) and was not staged: 39 link(s) from domains of other TLDs use the host, and an import removes no address", c.Message)
		assert.Equal(t, []map[string]string{{
			"host": "ns01.shared.example", "address": "192.0.2.113", "staged": "0", "live": "1", "registrars": "rar-one",
			"note": "is stored (rar-one) and was not staged: 39 link(s) from domains of other TLDs use the host, and an import removes no address",
		}}, c.SampledItems)
	})

	t.Run("each kind of difference says what it is", func(t *testing.T) {
		diffs := []services.HostAddressDifference{
			{Host: "ns1.a.example", Address: "v4", Staged: 1, NotAnAddress: true},
			{Host: "ns1.a.example", Address: "192.0.2.1", Staged: 1},
			{Host: "ns1.b.example", Address: "192.0.2.2", Stored: 1, Registrars: []string{"rar-one"}},
			{Host: "ns1.c.example", Address: "192.0.2.3", Staged: 2, Stored: 1, Registrars: []string{"rar-one"}},
		}
		c := byRule(hostImportChecks(services.HostImportVerification{
			StagedAddresses: 4, StoredAddresses: 2, AddressDifferenceCount: 60, AddressDifferences: diffs,
		}))["host_addresses"]
		assert.Equal(t, 60, c.AffectedCount)
		require.Len(t, c.SampledItems, 4)
		// The report page takes its columns from the first item, so every
		// item has every key, the registrars of an address nobody holds too.
		for _, item := range c.SampledItems {
			assert.Len(t, item, 6)
			assert.Contains(t, item, "registrars")
		}
		assert.Contains(t, c.SampledItems[0]["note"], "it is not an IP address")
		assert.Equal(t, "was staged and is not stored", c.SampledItems[1]["note"])
		assert.Contains(t, c.SampledItems[2]["note"], "no other TLD uses the host, so it was stored before this import")
		assert.Equal(t, "was staged for 2 host(s) of that name and is stored for 1 (rar-one)", c.SampledItems[3]["note"])
		assert.NotContains(t, c.Message, "ns1.c.example", "the message spells out the first few")
		assert.Contains(t, c.Message, "; and 57 more")
	})

	// The staged count has an address written two ways twice; the import
	// stores it once. Nothing differs, so nothing is warned of.
	t.Run("counts that differ with every address accounted for pass", func(t *testing.T) {
		c := byRule(hostImportChecks(services.HostImportVerification{StagedAddresses: 3, StoredAddresses: 2}))["host_addresses"]
		assert.True(t, c.Passed)
		assert.Contains(t, c.Message, "Staged: 3, Live: 2. Every staged address is stored and no other")
	})

	t.Run("counts that agree do not hide an address that differs", func(t *testing.T) {
		c := byRule(hostImportChecks(services.HostImportVerification{
			StagedAddresses: 1, StoredAddresses: 1, AddressDifferenceCount: 2,
			AddressDifferences: []services.HostAddressDifference{
				{Host: "ns1.a.example", Address: "192.0.2.1", Staged: 1},
				{Host: "ns1.a.example", Address: "192.0.2.2", Stored: 1, Registrars: []string{"rar-one"}},
			},
		}))["host_addresses"]
		assert.False(t, c.Passed)
	})

	// A comparison that did not finish leaves the hosts unverified, which
	// fails the verification, and does not read as a difference found.
	t.Run("a comparison that did not finish is not a mismatch", func(t *testing.T) {
		c := hostImportNotCompared(errors.New("read tcp 127.0.0.1:5432: i/o timeout"))
		assert.Equal(t, "host_import", c.Rule)
		assert.False(t, c.Passed)
		assert.Equal(t, "error", c.Severity)
		assert.True(t, strings.HasPrefix(c.Message, "Not compared:"), c.Message)
		assert.Contains(t, c.Message, "i/o timeout")
		assert.NotContains(t, c.Message, "mismatch")
	})
}
