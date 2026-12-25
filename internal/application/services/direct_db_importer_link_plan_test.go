package services

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// The linker reads the staged links a batch at a time, in order, from a
// cursor. With the indexes it creates, a batch seeks to the cursor; without
// the one on (domain_name, nameserver) every batch scanned and sorted all
// the links, which made linking a large deposit take over an hour.
func TestStagedLinkBatchQuery_SeeksToTheCursor(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/staged.db")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`
		CREATE TABLE domain_nameservers (id INT, domain_name TEXT, nameserver TEXT);
		CREATE TABLE hosts (name TEXT, clid TEXT);
		CREATE TABLE domains (name TEXT, clid TEXT)`)
	require.NoError(t, err)

	plan := func() string {
		rows, err := db.Query(`EXPLAIN QUERY PLAN `+stagedLinkBatchQuery, "m.example", "ns1.example.net", 10)
		require.NoError(t, err)
		defer rows.Close()
		var lines []string
		for rows.Next() {
			var id, parent, notUsed int
			var detail string
			require.NoError(t, rows.Scan(&id, &parent, &notUsed, &detail))
			lines = append(lines, detail)
		}
		require.NoError(t, rows.Err())
		return strings.Join(lines, "\n")
	}

	before := plan()
	assert.Contains(t, before, "SCAN dn", "the test would prove nothing if the bare table were not scanned")

	require.NoError(t, indexStagedLinks(context.Background(), db))
	require.NoError(t, indexStagedLinks(context.Background(), db), "creating the indexes twice is harmless")

	after := plan()
	assert.Contains(t, after, "idx_staged_domain_nameservers_domain_ns")
	assert.Contains(t, after, "SEARCH dn", "a batch seeks to the cursor")
	assert.NotContains(t, after, "SCAN dn", "every batch would read the links from the start")
	assert.NotContains(t, after, "TEMP B-TREE", "every batch would sort all the links after the cursor")
}

// The cursor is a pair: a batch starts after (domain, nameserver), in order,
// and neither repeats nor skips a link, also within one domain.
func TestStagedLinkBatchQuery_ReadsEveryLinkOnceInOrder(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/staged.db")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`
		CREATE TABLE domain_nameservers (id INT, domain_name TEXT, nameserver TEXT);
		CREATE TABLE hosts (name TEXT, clid TEXT);
		CREATE TABLE domains (name TEXT, clid TEXT);
		INSERT INTO domain_nameservers (domain_name, nameserver) VALUES
			('b.example', 'ns2.net'), ('a.example', 'ns2.net'), ('a.example', 'ns1.net'),
			('b.example', 'ns1.net'), ('b.example', 'ns3.net'), ('c.example', 'ns1.net')`)
	require.NoError(t, err)
	require.NoError(t, indexStagedLinks(context.Background(), db))

	var got []string
	domain, ns := "", ""
	for {
		rows, err := db.Query(stagedLinkBatchQuery, domain, ns, 2)
		require.NoError(t, err)
		n := 0
		for rows.Next() {
			var clid string
			require.NoError(t, rows.Scan(&domain, &ns, &clid))
			got = append(got, domain+"|"+ns)
			n++
		}
		require.NoError(t, rows.Close())
		if n == 0 {
			break
		}
	}
	assert.Equal(t, []string{
		"a.example|ns1.net", "a.example|ns2.net", "b.example|ns1.net",
		"b.example|ns2.net", "b.example|ns3.net", "c.example|ns1.net",
	}, got)
}
