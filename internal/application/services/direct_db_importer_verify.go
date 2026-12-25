package services

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/go-pg/pg/v10"
)

// HostImportVerification compares what an import staged for a TLD's hosts
// with what the database holds afterwards. Hosts are per registrar (ADR
// 0006), so an import stages more host objects than the deposit held and
// links each domain to its own registrar's; the gate checks the staged
// database, and this checks that the database came out the same.
type HostImportVerification struct {
	// StagedHosts is the number of staged host objects, one a (name, clid).
	// LinkedHosts is the number of stored hosts a domain of the TLD uses.
	// Every staged host is used by a domain, so the two are equal.
	StagedHosts, LinkedHosts int64
	// StagedLinks is the number of staged links whose domain and
	// nameserver are both staged; StoredLinks the links of the TLD's
	// domains.
	StagedLinks, StoredLinks int64
	// CrossSponsorLinks is the number of stored links of the TLD's domains
	// that end at a host of another registrar.
	CrossSponsorLinks int64
	// StagedAddresses is the number of addresses staged for hosts that are
	// imported with them; StoredAddresses the addresses of the hosts the
	// TLD's domains use.
	StagedAddresses, StoredAddresses int64
	// AddressesUnderAnothersDomain is the number of stored hosts the TLD's
	// domains use that have addresses and lie under a domain of the TLD
	// that another registrar sponsors.
	AddressesUnderAnothersDomain int64
}

// VerifyHostImport counts, for tld, the staged hosts, links and addresses
// and what the database holds of them. It reads and changes nothing.
func (s *DirectDBImporter) VerifyHostImport(ctx context.Context, sqliteDB *sql.DB, tld string) (HostImportVerification, error) {
	var v HostImportVerification

	staged := func(dest *int64, what, query string) error {
		if err := sqliteDB.QueryRowContext(ctx, query).Scan(dest); err != nil {
			return fmt.Errorf("VerifyHostImport: count staged %s: %w", what, err)
		}
		return nil
	}
	hasStaged := func(table string) (bool, error) {
		var n int64
		if err := sqliteDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
			return false, fmt.Errorf("VerifyHostImport: look for staged table %s: %w", table, err)
		}
		return n > 0, nil
	}
	if err := staged(&v.StagedHosts, "hosts", `SELECT COUNT(*) FROM (SELECT DISTINCT name, TRIM(clid) FROM hosts)`); err != nil {
		return v, err
	}
	if err := staged(&v.StagedLinks, "links", `
		SELECT COUNT(*) FROM (
			SELECT DISTINCT dn.domain_name, dn.nameserver
			FROM domain_nameservers dn
			JOIN domains d ON d.name = dn.domain_name
			WHERE EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver))`); err != nil {
		return v, err
	}
	addressed, err := hasStaged("host_addresses")
	if err != nil {
		return v, err
	}
	if addressed {
		without, err := hasStaged(StagedHostsWithoutAddressesTable)
		if err != nil {
			return v, err
		}
		kept := ``
		if without {
			kept = ` WHERE NOT EXISTS (SELECT 1 FROM ` + StagedHostsWithoutAddressesTable + ` x WHERE x.name = h.name AND TRIM(x.clid) = TRIM(h.clid))`
		}
		if err := staged(&v.StagedAddresses, "addresses", `
			SELECT COUNT(*) FROM (
				SELECT DISTINCT h.name, TRIM(h.clid), a.ip_address
				FROM host_addresses a JOIN hosts h ON h.name = a.host_name`+kept+`)`); err != nil {
			return v, err
		}
	}

	// The hosts a domain of the TLD uses.
	const linked = `SELECT dh.host_ro_id FROM domain_hosts dh JOIN domains d ON d.ro_id = dh.domain_ro_id WHERE d.tld_name = ?`
	stored := func(dest *int64, what, query string, params ...any) error {
		if _, err := s.PG.QueryOneContext(ctx, pg.Scan(dest), query, params...); err != nil {
			return fmt.Errorf("VerifyHostImport: count stored %s: %w", what, err)
		}
		return nil
	}
	if err := stored(&v.StoredLinks, "links", `SELECT COUNT(*) FROM (`+linked+`) l`, tld); err != nil {
		return v, err
	}
	if err := stored(&v.LinkedHosts, "hosts", `SELECT COUNT(DISTINCT l.host_ro_id) FROM (`+linked+`) l`, tld); err != nil {
		return v, err
	}
	if err := stored(&v.CrossSponsorLinks, "cross-sponsor links", `
		SELECT COUNT(*)
		FROM domain_hosts dh
		JOIN domains d ON d.ro_id = dh.domain_ro_id
		JOIN hosts h ON h.ro_id = dh.host_ro_id
		WHERE d.tld_name = ? AND h.cl_id <> d.cl_id`, tld); err != nil {
		return v, err
	}
	if err := stored(&v.StoredAddresses, "addresses", `
		SELECT COUNT(*) FROM host_addresses ha WHERE ha.host_ro_id IN (`+linked+`)`, tld); err != nil {
		return v, err
	}
	// The name registered in the TLD that a host is at or below is its last
	// label before the TLD, and the TLD.
	if err := stored(&v.AddressesUnderAnothersDomain, "hosts with addresses under another registrar's domain", `
		SELECT COUNT(*)
		FROM hosts h
		JOIN domains p ON p.tld_name = ?
			AND p.name = substring(left(h.name, length(h.name) - length(?) - 1) from '[^.]+$') || '.' || ?
		WHERE right(h.name, length(?) + 1) = '.' || ?
		  AND p.cl_id <> h.cl_id
		  AND EXISTS (SELECT 1 FROM host_addresses ha WHERE ha.host_ro_id = h.ro_id)
		  AND h.ro_id IN (`+linked+`)`, tld, tld, tld, tld, tld, tld); err != nil {
		return v, err
	}
	return v, nil
}
