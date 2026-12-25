package activities

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stagedForHostNames(t *testing.T, inserts string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "staged.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`
		CREATE TABLE domains (name TEXT, clid TEXT);
		CREATE TABLE hosts (name TEXT, clid TEXT);
		CREATE TABLE domain_nameservers (domain_name TEXT, nameserver TEXT);` + inserts)
	require.NoError(t, err)
	return db
}

func TestCheckHostNamesRefused_AllAccepted(t *testing.T) {
	db := stagedForHostNames(t, `
		INSERT INTO hosts VALUES ('ns1.example.net', 'rar-one'), ('ns1.example.net', 'rar-two'), ('xn--mnchen-3ya.example', 'rar-one');`)
	summary := map[string]int64{}
	check, err := checkHostNamesRefused(db, summary)
	require.NoError(t, err)
	assert.True(t, check.Passed)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.Equal(t, "All 2 staged host name(s) are names the import accepts", check.Message)
	assert.Equal(t, int64(0), summary["host_names_refused"])
}

func TestCheckHostNamesRefused_ListsTheNamesAndWhatTheyCost(t *testing.T) {
	// xn--ns2-uw0a is "ns2" behind a word joiner; xn--ns3-4m0a is "ns3"
	// behind a zero-width space. -bad.example.net is refused for a reason
	// that taking a character out does not mend.
	db := stagedForHostNames(t, `
		INSERT INTO domains VALUES ('a.example', 'rar-one'), ('b.example', 'rar-two'), ('c.example', 'rar-one');
		INSERT INTO hosts VALUES
			('ns1.example.net', 'rar-one'), ('ns1.example.net', 'rar-two'),
			('xn--ns2-uw0a.example.net', 'rar-one'), ('xn--ns2-uw0a.example.net', 'rar-two'),
			('xn--ns3-4m0a.example.net', 'rar-one'),
			('-bad.example.net', 'rar-one');
		INSERT INTO domain_nameservers VALUES
			('a.example', 'ns1.example.net'), ('a.example', 'xn--ns2-uw0a.example.net'), ('a.example', 'xn--ns3-4m0a.example.net'),
			('b.example', 'ns1.example.net'), ('b.example', 'xn--ns2-uw0a.example.net'),
			('c.example', '-bad.example.net');`)
	summary := map[string]int64{}
	check, err := checkHostNamesRefused(db, summary)
	require.NoError(t, err)
	assert.False(t, check.Passed)
	assert.Equal(t, 3, check.AffectedCount)
	assert.Equal(t, map[string]int64{
		"names": 3, "hosts": 4, "links": 4, "domains_losing_a_nameserver": 3, "names_with_invisible_character": 2,
	}, check.Detail)
	assert.Contains(t, check.Message, "3 staged host name(s) are not valid names and will not be imported: 4 host(s) and 4 link(s), so 3 domain(s)")
	assert.Contains(t, check.Message, "2 of them are refused for an invisible character")
	assert.Equal(t, int64(3), summary["host_names_refused"])
	assert.Equal(t, int64(4), summary["host_names_refused_hosts"])
	assert.Equal(t, int64(4), summary["host_names_refused_links"])

	items, ok := check.SampledItems.([]map[string]any)
	require.True(t, ok)
	require.Len(t, items, 3)
	// The name two domains use comes first.
	assert.Equal(t, "xn--ns2-uw0a.example.net", items[0]["name"])
	assert.Equal(t, int64(2), items[0]["hosts"])
	assert.Equal(t, int64(2), items[0]["domains"])
	assert.Equal(t, "ns2.example.net", items[0]["withoutInvisibleCharacters"])
	assert.Equal(t, []string{"U+2060"}, items[0]["invisibleCharacters"])
	assert.NotEmpty(t, items[0]["reason"])
	for _, it := range items[1:] {
		if it["name"] == "-bad.example.net" {
			assert.NotContains(t, it, "withoutInvisibleCharacters", "no name is proposed for it")
		} else {
			assert.Equal(t, "ns3.example.net", it["withoutInvisibleCharacters"])
			assert.Equal(t, []string{"U+200B"}, it["invisibleCharacters"])
		}
	}

	// It is a finding to accept before the import is confirmed, and the
	// gate stays open.
	report := &QAReport{Passed: true}
	report.AddCheck(check)
	assert.True(t, report.Passed)
	assert.Len(t, acknowledgements(report), 1)
}

func TestCheckHostNamesRefused_AllForAnInvisibleCharacter(t *testing.T) {
	db := stagedForHostNames(t, `
		INSERT INTO hosts VALUES ('xn--ns3-4m0a.example.net', 'rar-one');
		INSERT INTO domain_nameservers VALUES ('a.example', 'xn--ns3-4m0a.example.net');`)
	check, err := checkHostNamesRefused(db, map[string]int64{})
	require.NoError(t, err)
	assert.Contains(t, check.Message, "Each is refused for an invisible character in it")
	assert.Contains(t, check.Message, "Nothing is renamed")
}

func stagedForHostRepairs(t *testing.T, inserts string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "staged.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1) // as the staging step has it
	_, err = db.Exec(`
		CREATE TABLE domains (name TEXT, clid TEXT);
		CREATE TABLE hosts (name TEXT, roid TEXT, clid TEXT, crrr TEXT, crdate TEXT, uprr TEXT, "update" TEXT);
		CREATE TABLE domain_nameservers (id INT, domain_name TEXT, nameserver TEXT);
		CREATE TABLE host_addresses (id INT, host_name TEXT, ip_address TEXT, ip_version TEXT);
		CREATE TABLE host_statuses (id INT, host_name TEXT, status TEXT);` + inserts)
	require.NoError(t, err)
	return db
}

func column(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestRepairStagedHostNames(t *testing.T) {
	ctx := context.Background()
	// xn--ns2-uw0a is "ns2" behind a word joiner: the deposit has no host
	// ns2.example.net, so the host is renamed. xn--ns3-4m0a is "ns3" behind a
	// zero-width space, and the deposit also has ns3.example.net: the links
	// move there. b.example lists both forms of ns3. -bad.example.net is
	// not valid for another reason and is left alone.
	db := stagedForHostRepairs(t, `
		INSERT INTO domains VALUES ('a.example', 'rar-one'), ('b.example', 'rar-two');
		INSERT INTO hosts (name, roid, clid) VALUES
			('ns1.example.net', 'H1', 'rar-one'),
			('xn--ns2-uw0a.example.net', 'H2', 'rar-one'),
			('xn--ns3-4m0a.example.net', 'H3', 'rar-one'),
			('ns3.example.net', 'H4', 'rar-two'),
			('-bad.example.net', 'H5', 'rar-one');
		INSERT INTO domain_nameservers (domain_name, nameserver) VALUES
			('a.example', 'ns1.example.net'), ('a.example', 'xn--ns2-uw0a.example.net'), ('a.example', 'xn--ns3-4m0a.example.net'),
			('b.example', 'xn--ns2-uw0a.example.net'), ('b.example', 'xn--ns3-4m0a.example.net'), ('b.example', 'ns3.example.net'),
			('b.example', '-bad.example.net');
		INSERT INTO host_addresses (host_name, ip_address) VALUES
			('xn--ns2-uw0a.example.net', '192.0.2.2'), ('xn--ns3-4m0a.example.net', '192.0.2.3'), ('ns3.example.net', '192.0.2.33');
		INSERT INTO host_statuses (host_name, status) VALUES
			('xn--ns2-uw0a.example.net', 'ok'), ('xn--ns3-4m0a.example.net', 'ok'), ('ns3.example.net', 'linked');`)

	repairs, err := repairStagedHostNames(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, []hostNameRepair{
		{Old: "xn--ns2-uw0a.example.net", New: "ns2.example.net", Removed: []string{"U+2060"}, Links: 2, Domains: 2, Merged: false},
		{Old: "xn--ns3-4m0a.example.net", New: "ns3.example.net", Removed: []string{"U+200B"}, Links: 2, Domains: 2, Merged: true, HostsDropped: 1},
	}, repairs)

	assert.Equal(t, []string{"-bad.example.net|H5", "ns1.example.net|H1", "ns2.example.net|H2", "ns3.example.net|H4"},
		column(t, db, `SELECT name || '|' || roid FROM hosts ORDER BY 1`))
	assert.Equal(t, []string{
		"a.example|ns1.example.net", "a.example|ns2.example.net", "a.example|ns3.example.net",
		"b.example|-bad.example.net", "b.example|ns2.example.net", "b.example|ns3.example.net",
	}, column(t, db, `SELECT domain_name || '|' || nameserver FROM domain_nameservers ORDER BY 1`), "b.example has ns3 once")
	assert.Equal(t, []string{"ns2.example.net|192.0.2.2", "ns3.example.net|192.0.2.33"},
		column(t, db, `SELECT host_name || '|' || ip_address FROM host_addresses ORDER BY 1`), "the host that stays keeps its own addresses")
	assert.Equal(t, []string{"ns2.example.net|ok", "ns3.example.net|linked"},
		column(t, db, `SELECT host_name || '|' || status FROM host_statuses ORDER BY 1`))

	// A second run finds nothing to do and keeps the record.
	again, err := repairStagedHostNames(ctx, db)
	require.NoError(t, err)
	assert.Empty(t, again)

	// The gate lists both repairs, and still lists the name nothing mends.
	summary := map[string]int64{}
	check, err := checkHostNamesRepaired(db, summary)
	require.NoError(t, err)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.False(t, check.Passed)
	assert.Equal(t, 2, check.AffectedCount)
	assert.Equal(t, map[string]int64{"names": 2, "links": 4, "merged_into_an_existing_host": 1}, check.Detail)
	assert.Contains(t, check.Message, "2 host name(s) in the deposit had an invisible character")
	assert.Contains(t, check.Message, "For 1 of them the deposit also holds a host under the repaired name")
	assert.Equal(t, int64(2), summary["host_names_repaired"])
	items, ok := check.SampledItems.([]map[string]any)
	require.True(t, ok)
	require.Len(t, items, 2)
	assert.Equal(t, map[string]any{
		"nameInDeposit": "xn--ns2-uw0a.example.net", "stagedAs": "ns2.example.net", "invisibleCharacters": []string{"U+2060"},
		"links": int64(2), "domains": int64(2), "mergedIntoExistingHost": false,
	}, items[0])

	refused, err := checkHostNamesRefused(db, map[string]int64{})
	require.NoError(t, err)
	assert.Equal(t, 1, refused.AffectedCount)
	assert.NotContains(t, refused.Message, "invisible character")

	report := &QAReport{Passed: true}
	report.AddCheck(check)
	assert.True(t, report.Passed, "the gate stays open")
	acks := acknowledgements(report)
	require.Len(t, acks, 1)
	assert.Equal(t, items, acks[0].Items, "the renames travel with the finding to where it is accepted")
	assert.Zero(t, acks[0].ItemsNotShown)

	// The deposit's header counts the host that was merged away.
	assert.Equal(t, int64(1), summary[summaryHostsMergedByRepair])
	summary["hosts_in_deposit"] = 4
	header := checkDepositHeaderCounts(&depositFacts{Declared: map[string]int64{"hosts": 5}}, "", summary, 0)
	assert.NotContains(t, header.Message, "fewer", header.Message)
	assert.Contains(t, header.Message, "5 hosts")
}

// Every repair is listed in the report, and the finding that travels to the
// acknowledgement step says how many it could not carry.
func TestCheckHostNamesRepaired_ListsEveryRepair(t *testing.T) {
	db := stagedForHostRepairs(t, ``)
	_, err := repairStagedHostNames(context.Background(), db)
	require.NoError(t, err)
	n := maxAcknowledgementItems + 5
	for i := 0; i < n; i++ {
		_, err := db.Exec(`INSERT INTO `+stagedHostNameRepairsTable+` (old_name, new_name, removed, links, domains, merged) VALUES (?, ?, 'U+200B', 1, 1, 0)`,
			fmt.Sprintf("xn--old%d.example.net", i), fmt.Sprintf("new%d.example.net", i))
		require.NoError(t, err)
	}
	check, err := checkHostNamesRepaired(db, map[string]int64{})
	require.NoError(t, err)
	items, ok := check.SampledItems.([]map[string]any)
	require.True(t, ok)
	assert.Len(t, items, n, "more than the cap other checks put on their samples")

	report := &QAReport{Passed: true}
	report.AddCheck(check)
	acks := acknowledgements(report)
	require.Len(t, acks, 1)
	assert.Len(t, acks[0].Items, maxAcknowledgementItems)
	assert.Equal(t, 5, acks[0].ItemsNotShown)
}

func TestRepairStagedHostNames_ALinkWithoutAHost(t *testing.T) {
	// The link names a broken host the deposit holds no object for; the
	// deposit has the right one.
	db := stagedForHostRepairs(t, `
		INSERT INTO hosts (name, clid) VALUES ('ns3.example.net', 'rar-one');
		INSERT INTO domain_nameservers (domain_name, nameserver) VALUES ('a.example', 'xn--ns3-4m0a.example.net');`)
	repairs, err := repairStagedHostNames(context.Background(), db)
	require.NoError(t, err)
	require.Len(t, repairs, 1)
	assert.True(t, repairs[0].Merged)
	assert.Equal(t, []string{"a.example|ns3.example.net"}, column(t, db, `SELECT domain_name || '|' || nameserver FROM domain_nameservers`))
}

func TestRepairStagedHostNames_KeepsGlueTheRightNameLacks(t *testing.T) {
	// The deposit has the host under both names, and addresses only under
	// the broken one.
	db := stagedForHostRepairs(t, `
		INSERT INTO hosts (name, clid) VALUES ('ns3.example.net', 'rar-one'), ('xn--ns3-4m0a.example.net', 'rar-one');
		INSERT INTO domain_nameservers (domain_name, nameserver) VALUES ('a.example', 'xn--ns3-4m0a.example.net');
		INSERT INTO host_addresses (host_name, ip_address) VALUES ('xn--ns3-4m0a.example.net', '192.0.2.3');
		INSERT INTO host_statuses (host_name, status) VALUES ('ns3.example.net', 'ok'), ('xn--ns3-4m0a.example.net', 'linked');`)
	repairs, err := repairStagedHostNames(context.Background(), db)
	require.NoError(t, err)
	require.Len(t, repairs, 1)
	assert.True(t, repairs[0].Merged)
	assert.Equal(t, []string{"ns3.example.net"}, column(t, db, `SELECT name FROM hosts`))
	assert.Equal(t, []string{"ns3.example.net|192.0.2.3"}, column(t, db, `SELECT host_name || '|' || ip_address FROM host_addresses`))
	assert.Equal(t, []string{"ns3.example.net|ok"}, column(t, db, `SELECT host_name || '|' || status FROM host_statuses`), "it had statuses of its own")
}

func TestCheckHostNamesRepaired_NothingToSay(t *testing.T) {
	// A staging database from before names were repaired has no record.
	db := stagedForHostNames(t, ``)
	check, err := checkHostNamesRepaired(db, map[string]int64{})
	require.NoError(t, err)
	assert.True(t, check.Passed)
	assert.Contains(t, check.Message, "built before host names were repaired")

	// One that was looked at and needed nothing.
	db = stagedForHostRepairs(t, `INSERT INTO hosts (name, clid) VALUES ('ns1.example.net', 'rar-one');`)
	_, err = repairStagedHostNames(context.Background(), db)
	require.NoError(t, err)
	summary := map[string]int64{}
	check, err = checkHostNamesRepaired(db, summary)
	require.NoError(t, err)
	assert.True(t, check.Passed)
	assert.Equal(t, "No host name needed repair", check.Message)
	assert.Equal(t, int64(0), summary["host_names_repaired"])
}
