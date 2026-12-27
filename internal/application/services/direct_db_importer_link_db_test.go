package services_test

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// linkImportDB is domainsImportDB with the foreign keys on hosts dropped
// too, so hosts can be seeded without a registrar behind them.
func linkImportDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := domainsImportDB(t)
	var fks []string
	require.NoError(t, db.Raw(`SELECT conname FROM pg_constraint WHERE conrelid = 'hosts'::regclass AND contype = 'f'`).Scan(&fks).Error)
	for _, fk := range fks {
		require.NoError(t, db.Exec(fmt.Sprintf(`ALTER TABLE hosts DROP CONSTRAINT IF EXISTS %q`, fk)).Error)
	}
	return db
}

// stagedLinks is a staging database holding domain_nameservers rows and no
// hosts.
func stagedLinks(t *testing.T, links [][2]string) *sql.DB {
	t.Helper()
	return stagedLinksAndHosts(t, links, nil, nil)
}

// stagedLinksAndHosts is a staging database holding domain_nameservers rows,
// hosts and domains, each host and domain a (name, clid).
func stagedLinksAndHosts(t *testing.T, links, hosts, domains [][2]string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", t.TempDir()+"/staged.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE domain_nameservers (id INTEGER PRIMARY KEY AUTOINCREMENT, domain_name TEXT NOT NULL, nameserver TEXT NOT NULL);
		CREATE TABLE hosts (name TEXT, clid TEXT);
		CREATE TABLE domains (name TEXT, clid TEXT)`)
	require.NoError(t, err)
	for _, l := range links {
		_, err = db.Exec(`INSERT INTO domain_nameservers (domain_name, nameserver) VALUES (?, ?)`, l[0], l[1])
		require.NoError(t, err)
	}
	for _, h := range hosts {
		_, err = db.Exec(`INSERT INTO hosts (name, clid) VALUES (?, ?)`, h[0], h[1])
		require.NoError(t, err)
	}
	for _, d := range domains {
		_, err = db.Exec(`INSERT INTO domains (name, clid) VALUES (?, ?)`, d[0], d[1])
		require.NoError(t, err)
	}
	return db
}

// Hosts are per registrar (ADR 0006): a name can have several host objects,
// and a domain links to its own sponsor's, a host under another registrar's
// domain included. Hosts left by an import made before hosts were per
// registrar (here the catch-all's, with the lowest ROIDs) are not linked to
// by other registrars' domains again.
func TestLinkDomainHosts_LinksEachDomainToItsSponsorsHost(t *testing.T) {
	db := linkImportDB(t)
	ctx := context.Background()

	domains := [][2]string{{"a.paco", "rar-one"}, {"b.paco", "rar-two"}, {"c.paco", "rar-three"}, {"d.paco", "catchall"}}
	for i, d := range domains {
		require.NoError(t, db.Exec(`INSERT INTO domains (ro_id, name, tld_name, cl_id, auth_info, expiry_date, created_at, updated_at)
			VALUES (?, ?, 'paco', ?, 'x', now(), now(), now())`, 700000+i, d[0], d[1]).Error)
	}
	hosts := [][2]string{
		// Left by an earlier import: every name once, under the catch-all.
		{"ns.shared.test", "catchall"}, {"ns1.a.paco", "catchall"}, {"ns.single.test", "catchall"},
		// What this import staged.
		{"ns.shared.test", "rar-one"}, {"ns.shared.test", "rar-two"}, {"ns.shared.test", "rar-three"},
		{"ns1.a.paco", "rar-one"}, {"ns1.a.paco", "rar-two"},
	}
	for i, h := range hosts {
		require.NoError(t, db.Exec(`INSERT INTO hosts (ro_id, name, cl_id, created_at, updated_at) VALUES (?, ?, ?, now(), now())`, 710000+i, h[0], h[1]).Error)
	}
	staged := stagedLinksAndHosts(t,
		[][2]string{
			{"a.paco", "ns.shared.test"}, {"a.paco", "ns1.a.paco"},
			{"b.paco", "ns.shared.test"}, {"b.paco", "ns1.a.paco"},
			{"c.paco", "ns.shared.test"}, {"c.paco", "ns.nowhere.test"}, {"c.paco", "ns.single.test"},
			{"d.paco", "ns.shared.test"}, {"d.paco", "ns1.a.paco"},
		},
		// The staged hosts are the stored ones here.
		hosts, domains)

	imp, err := services.NewDirectDBImporterWith("TEST", testImportPool(t))
	require.NoError(t, err)
	imp.SetBatchSize(2)
	link := func() (int64, int64) {
		total, inserted, err := imp.LinkDomainHosts(ctx, staged, "", func(string) {})
		require.NoError(t, err)
		return total, inserted
	}
	total, inserted := link()
	require.Equal(t, int64(9), total)
	require.Equal(t, int64(8), inserted, "a nameserver with no host object is not linked")

	type linked struct{ Domain, Host, HostClID string }
	var got []linked
	require.NoError(t, db.Raw(`
		SELECT d.name AS domain, h.name AS host, h.cl_id AS host_cl_id
		FROM domain_hosts dh
		JOIN domains d ON d.ro_id = dh.domain_ro_id
		JOIN hosts h ON h.ro_id = dh.host_ro_id
		ORDER BY d.name COLLATE "C", h.name COLLATE "C"`).Scan(&got).Error)
	require.Equal(t, []linked{
		{"a.paco", "ns.shared.test", "rar-one"},
		{"a.paco", "ns1.a.paco", "rar-one"},
		{"b.paco", "ns.shared.test", "rar-two"},
		{"b.paco", "ns1.a.paco", "rar-two"}, // under another registrar's domain: still its own copy
		{"c.paco", "ns.shared.test", "rar-three"},
		// A name the staged database holds once, under another registrar:
		// linked to that one, which the escrow import's gate does not let
		// through and a source with one host a name relies on.
		{"c.paco", "ns.single.test", "catchall"},
		{"d.paco", "ns.shared.test", "catchall"},
		{"d.paco", "ns1.a.paco", "catchall"},
	}, got)

	// Linking again adds nothing.
	_, inserted = link()
	require.Zero(t, inserted)

	// The flags follow the links. Only a host with addresses that is a
	// nameserver of the domain directly above it is in-bailiwick, and so the
	// only one zone production takes glue from: rar-one's ns1.a.paco. Other
	// registrars' hosts of that name are not, and neither is one without
	// addresses.
	require.NoError(t, db.Exec(`INSERT INTO host_addresses (host_ro_id, address, version) VALUES (710006, '192.0.2.1', 4), (710007, '192.0.2.1', 4)`).Error)
	flagged, err := imp.ReconcileHostFlags(ctx, "paco")
	require.NoError(t, err)
	require.Equal(t, int64(8), flagged, "every host a domain of the TLD uses")
	require.Equal(t, []string{
		"ns.shared.test|catchall|linked",
		"ns.shared.test|rar-one|linked",
		"ns.shared.test|rar-three|linked",
		"ns.shared.test|rar-two|linked",
		"ns.single.test|catchall|linked",
		"ns1.a.paco|catchall|linked",
		"ns1.a.paco|rar-one|linked|in-bailiwick",
		"ns1.a.paco|rar-two|linked",
	}, storedKeys(t, db, `
		SELECT name || '|' || cl_id || CASE WHEN linked THEN '|linked' ELSE '' END || CASE WHEN in_bailiwick THEN '|in-bailiwick' ELSE '' END
		FROM hosts WHERE ro_id BETWEEN 710000 AND 710099`))
	flagged, err = imp.ReconcileHostFlags(ctx, "paco")
	require.NoError(t, err)
	require.Zero(t, flagged, "a second time changes nothing")

	// A registrar's host is not a TLD's. rar-one's ns1.a.paco is the glue of
	// a.paco and is used by a domain of another TLD too: setting that TLD's
	// flags leaves it in-bailiwick.
	require.NoError(t, db.Exec(`INSERT INTO domains (ro_id, name, tld_name, cl_id, auth_info, expiry_date, created_at, updated_at)
		VALUES (700050, 'a.otra', 'otra', 'rar-one', 'x', now(), now(), now())`).Error)
	require.NoError(t, db.Exec(`INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (700050, 710006)`).Error)
	flagged, err = imp.ReconcileHostFlags(ctx, "otra")
	require.NoError(t, err)
	require.Zero(t, flagged)
	require.Equal(t, []string{"true"}, storedKeys(t, db, `SELECT in_bailiwick::text FROM hosts WHERE ro_id = 710006`))

	// What was staged against what is stored, for the TLD. One staged link
	// names a nameserver no host has and is not counted; c.paco is linked
	// to the catch-all's host; rar-two's ns1.a.paco, under rar-one's
	// domain, was given an address above.
	// The verification refreshes the planner's statistics first: every
	// table the import wrote has been analysed after it.
	require.NoError(t, imp.RefreshStatistics(ctx))
	require.Equal(t, []string{"domain_hosts", "domains", "host_addresses", "hosts"}, storedKeys(t, db, `
		SELECT DISTINCT tablename::text FROM pg_stats
		WHERE schemaname = current_schema() AND tablename IN ('domains', 'hosts', 'domain_hosts', 'host_addresses')`))
	// The addresses are compared one by one. Staged here: one address for
	// every host named ns1.a.paco, the catch-all's included, and a value
	// that is no address. Stored: the two given above, and one more on
	// rar-one's host, which a domain of another TLD uses too.
	_, err = staged.Exec(`
		CREATE TABLE host_addresses (host_name TEXT, ip_address TEXT);
		INSERT INTO host_addresses VALUES ('ns1.a.paco', '192.0.2.1'), ('ns.single.test', 'v4')`)
	require.NoError(t, err)
	require.NoError(t, db.Exec(`INSERT INTO host_addresses (host_ro_id, address, version) VALUES (710006, '2001:db8::1', 6)`).Error)
	// The other TLD's domain uses rar-two's host of that name as well, which
	// does not hold the new address: that link says nothing about it.
	require.NoError(t, db.Exec(`INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (700050, 710007)`).Error)
	v, err := imp.VerifyHostImport(ctx, staged, "paco")
	require.NoError(t, err)
	// The TLD's domains are counted, and no other TLD's.
	stored, err := imp.CountDomains(ctx, "paco")
	require.NoError(t, err)
	require.EqualValues(t, 4, stored)
	require.Equal(t, services.HostImportVerification{
		StagedHosts: 8, LinkedHosts: 8,
		StagedLinks: 8, StoredLinks: 8,
		CrossSponsorLinks:            1,
		StagedAddresses:              4,
		StoredAddresses:              3,
		AddressesUnderAnothersDomain: 1,
		AddressDifferenceCount:       3,
		AddressDifferences: []services.HostAddressDifference{
			{Host: "ns.single.test", Address: "v4", Staged: 1, NotAnAddress: true},
			{Host: "ns1.a.paco", Address: "192.0.2.1", Staged: 3, Stored: 2, Registrars: []string{"rar-one", "rar-two"}},
			{Host: "ns1.a.paco", Address: "2001:db8::1", Stored: 1, Registrars: []string{"rar-one"}, OtherTLDLinks: 1},
		},
	}, v)
}

// A role that owns none of the tables is refused, and told why: Postgres
// would only warn it and analyse nothing, and the refresh would look done.
func TestRefreshStatistics_RefusesARoleThatMayNotAnalyse(t *testing.T) {
	db := linkImportDB(t)
	ctx := context.Background()

	// The owner analyses every table an import writes.
	require.NoError(t, newImporter(t).RefreshStatistics(ctx))

	const role, login = "import_stats_reader", "made-up-for-this-test"
	require.NoError(t, db.Exec(`DROP ROLE IF EXISTS `+role).Error)
	require.NoError(t, db.Exec(`CREATE ROLE `+role+` LOGIN PASSWORD '`+login+`'`).Error)
	t.Cleanup(func() { _ = db.Exec(`DROP ROLE IF EXISTS ` + role).Error })
	t.Setenv("DB_USER", role)
	t.Setenv("DB_PASS", login)

	err := newImporter(t).RefreshStatistics(ctx)
	require.ErrorContains(t, err, "the import role may not analyse domains")
}

// A table that maintenance holds is given up after the lock wait, and the
// error says so, instead of waiting for as long as the connection allows
// and again on every retry. Once the table is free it is analysed.
func TestRefreshStatistics_GivesUpATableThatIsHeld(t *testing.T) {
	db := linkImportDB(t)
	ctx := context.Background()
	t.Cleanup(services.SetAnalyzeLockWait("200ms"))
	imp := newImporter(t)

	// The lock a VACUUM or an index build takes: it lets rows be read and
	// written and keeps a second ANALYZE out.
	holder := db.Begin()
	require.NoError(t, holder.Error)
	held := true
	t.Cleanup(func() {
		if held {
			_ = holder.Rollback().Error
		}
	})
	require.NoError(t, holder.Exec(`LOCK TABLE domains IN SHARE UPDATE EXCLUSIVE MODE`).Error)

	started := time.Now()
	err := imp.RefreshStatistics(ctx)
	require.ErrorContains(t, err, "analyze domains")
	require.ErrorContains(t, err, "lock timeout")
	require.Less(t, time.Since(started), 5*time.Second, "one short wait, not the read timeout and its retries")

	require.NoError(t, holder.Rollback().Error)
	held = false
	require.NoError(t, imp.RefreshStatistics(ctx))
}

// Two linkers on one shared pool, and a linker whose batches outnumber the
// pool's connections, each run to the end: every batch of one linking runs
// on one held connection. LinkDomainHosts once kept a TEMP table on it; the
// table is gone and the held connection stays.
func TestLinkDomainHosts_SharesOnePoolAcrossConcurrentLinkers(t *testing.T) {
	db := linkImportDB(t)
	ctx := context.Background()

	// Two disjoint sets of domains, each linked to its own hosts; small
	// batches so each linking runs many batches on the pool.
	const perLinker, batch = 40, 7
	seed := func(set int) [][2]string {
		var links [][2]string
		for i := range perLinker {
			dom := fmt.Sprintf("link%d-%d.paco", set, i)
			host := fmt.Sprintf("ns%d-%d.link%d-%d.paco", set, i, set, i)
			roid := int64(900000 + set*1000 + i)
			require.NoError(t, db.Exec(`INSERT INTO domains (ro_id, name, tld_name, cl_id, auth_info, expiry_date, created_at, updated_at)
				VALUES (?, ?, 'paco', 'rar', 'x', now(), now(), now())`, roid, dom).Error)
			require.NoError(t, db.Exec(`INSERT INTO hosts (ro_id, name, cl_id, created_at, updated_at) VALUES (?, ?, 'rar', now(), now())`, roid, host).Error)
			links = append(links, [2]string{dom, host})
		}
		return links
	}
	linksA, linksB := seed(1), seed(2)

	for _, conns := range []int{1, 3} {
		t.Run(fmt.Sprintf("%d connections", conns), func(t *testing.T) {
			require.NoError(t, db.Exec(`DELETE FROM domain_hosts`).Error)
			pool, err := services.OpenImportPool(testImportDSN(), conns)
			require.NoError(t, err)
			defer pool.Close()

			// Everything that may fail the test is set up here, on the test
			// goroutine; the linkers only report errors back.
			type linker struct {
				imp    *services.DirectDBImporter
				staged *sql.DB
			}
			var linkers []linker
			for _, links := range [][][2]string{linksA, linksB} {
				imp, err := services.NewDirectDBImporterWith("TEST", pool)
				require.NoError(t, err)
				imp.SetBatchSize(batch)
				linkers = append(linkers, linker{imp: imp, staged: stagedLinks(t, links)})
			}
			var wg sync.WaitGroup
			results := make([][3]int64, 2)
			errs := make([]error, 2)
			for i, l := range linkers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					var batches int64
					total, inserted, err := l.imp.LinkDomainHosts(ctx, l.staged, "", func(string) { batches++ })
					results[i] = [3]int64{total, inserted, batches}
					errs[i] = err
				}()
			}
			wg.Wait()
			const wantBatches = (perLinker + batch - 1) / batch
			for i := range 2 {
				require.NoError(t, errs[i], "linker %d", i)
				require.Equal(t, int64(perLinker), results[i][0], "linker %d read every staged link", i)
				require.Equal(t, int64(perLinker), results[i][1], "linker %d inserted every link", i)
				require.Equal(t, int64(wantBatches), results[i][2], "linker %d ran one batch per %d links, each on the held connection", i, batch)
			}
			var n int64
			require.NoError(t, db.Raw(`SELECT count(*) FROM domain_hosts`).Scan(&n).Error)
			require.Equal(t, int64(2*perLinker), n)

			// The pool is usable afterwards: the held connections were
			// released, and no temp table is left behind.
			imp, err := services.NewDirectDBImporterWith("TEST", pool)
			require.NoError(t, err)
			_, err = imp.PG.Exec(`SELECT 1`)
			require.NoError(t, err)
			var leftover int64
			require.NoError(t, db.Raw(`SELECT count(*) FROM pg_tables WHERE tablename = '_host_dedup'`).Scan(&leftover).Error)
			require.Zero(t, leftover, "no linker's temp table outlives its session")
		})
	}
}

// Acquire admits as many importers as the pool has connections; the next
// waits, heartbeating, until one releases, and gives up when its context
// ends.
func TestImportPoolAcquire_AdmitsPoolSizeAndHeartbeatsWhileWaiting(t *testing.T) {
	pool, err := services.OpenImportPool(testImportDSN(), 1)
	require.NoError(t, err)
	defer pool.Close()

	release, err := pool.Acquire(context.Background(), nil)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err = pool.Acquire(ctx, func() { t.Fatal("no heartbeat is due within the wait") })
	require.ErrorIs(t, err, context.DeadlineExceeded, "the second importer waits until its context ends")

	release()
	release2, err := pool.Acquire(context.Background(), nil)
	require.NoError(t, err, "a released slot admits the next importer")
	release2()
}
