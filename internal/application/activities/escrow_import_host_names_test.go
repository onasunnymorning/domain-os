package activities

import (
	"database/sql"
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
