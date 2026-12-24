package activities

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The gate's two checks on the deposit's transfers in progress.
const (
	// qaRulePendingTransfers: pendingTransfer domains the import loads
	// without the status, because the deposit has no importable transfer for
	// them.
	qaRulePendingTransfers = "pending_transfers_imported"
	// qaRuleTransferRegistrars: pending transfers that name a registrar the
	// import has not mapped.
	qaRuleTransferRegistrars = "pending_transfer_registrars_mapped"
)

// Fragments of the queries below. A domain is pendingTransfer by the status
// the importer reads (services.DirectDBImporter.ImportDomains folds case,
// "_" and "-"); a transfer row is pending by <rdeDomain:trStatus>.
const (
	sqlIsPendingTransferStatus = `LOWER(REPLACE(REPLACE(TRIM(s.status), '_', ''), '-', '')) = 'pendingtransfer'`
	sqlPendingTransferDomains  = `(SELECT DISTINCT s.domain_name AS name FROM domain_statuses s WHERE ` + sqlIsPendingTransferStatus + `)`
	sqlIsPendingTransferRow    = `LOWER(TRIM(t.status)) = 'pending'`
	sqlRegistrarIsMapped       = ` IN (SELECT TRIM(registrar_clid) FROM registrar_mapping WHERE registrar_clid IS NOT NULL AND registrar_clid != '')`
	// A pending row both of whose registrars are mapped. The import makes a
	// transfer of it (entities.Domain.PendingTransferFromDeposit, short of
	// reading its dates) when the acting registrar is also the domain's
	// sponsor, the requesting one is not, and both dates are there.
	sqlRowRegistrarsMapped = `(TRIM(COALESCE(t.re_rr, ''))` + sqlRegistrarIsMapped + ` AND TRIM(COALESCE(t.ac_rr, ''))` + sqlRegistrarIsMapped + `)`
	// sqlImportableDomains names the domains with a pending row the import
	// makes a transfer of. A join on the domain, not a correlated subquery:
	// the staged domains table has no index on name.
	sqlImportableDomains = `(SELECT t.domain_name FROM ` + services.StagedDomainTransfersTable + ` t JOIN domains sd ON sd.name = t.domain_name
		WHERE ` + sqlIsPendingTransferRow + ` AND ` + sqlRowRegistrarsMapped + `
		AND TRIM(COALESCE(t.re_rr, '')) != TRIM(COALESCE(t.ac_rr, ''))
		AND TRIM(COALESCE(t.re_date, '')) != '' AND TRIM(COALESCE(t.ac_date, '')) != ''
		AND TRIM(COALESCE(sd.clid, '')) = TRIM(COALESCE(t.ac_rr, '')))`
)

// stagedHasTable reports whether a staging database has the named table.
func stagedHasTable(db *sql.DB, table string) (bool, error) {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// registrarObjectCountsQuery reads the deposit's registrars with what each
// holds, counted from the data tables, and, when the transfers were staged,
// how many pending transfers each has requested: ResolveRegistrars resolves
// the gaining registrar of a pending transfer even when it holds nothing
// else, since the import is about to name it in domain_transfers.
func registrarObjectCountsQuery(transfersStaged bool) string {
	transferCount, transferJoin := "0", ""
	if transfersStaged {
		transferCount = "COALESCE(tc.cnt, 0)"
		transferJoin = `
		LEFT JOIN (SELECT TRIM(t.re_rr) AS clID, COUNT(*) AS cnt FROM ` + services.StagedDomainTransfersTable + ` t WHERE ` + sqlIsPendingTransferRow + ` GROUP BY 1) tc ON tc.clID = r.ID`
	}
	return `
		SELECT r.ID, r.name, r.gurID,
			COALESCE(dc.cnt, 0) AS domain_count,
			COALESCE(hc.cnt, 0) AS host_count,
			COALESCE(cc.cnt, 0) AS contact_count,
			` + transferCount + ` AS transfer_count,
			COALESCE(r.email, '') AS email,
			COALESCE(r.voice, '') AS voice,
			COALESCE(r.url, '')   AS url
		FROM registrars r
		LEFT JOIN (SELECT clID, COUNT(*) AS cnt FROM domains GROUP BY clID) dc ON dc.clID = r.ID
		LEFT JOIN (SELECT clID, COUNT(*) AS cnt FROM hosts GROUP BY clID) hc ON hc.clID = r.ID
		LEFT JOIN (SELECT clID, COUNT(*) AS cnt FROM contacts GROUP BY clID) cc ON cc.clID = r.ID` + transferJoin
}

// pendingTransferCounts is what the staged database says about transfers in
// progress. The Summary and the checks' Detail carry all of it.
type pendingTransferCounts struct {
	// Staged: the transfers table exists (services.StagedDomainTransfersTable).
	Staged bool
	// Domains is the number of domains with the pendingTransfer status.
	Domains int64
	// Rows is the number of transfer blocks staged, and RowsByStatus the same
	// by <rdeDomain:trStatus>; PendingRows are the pending ones.
	Rows         int64
	RowsByStatus map[string]int64
	PendingRows  int64
	// Importable: pendingTransfer domains with a pending block the import
	// makes a transfer of. The others lose the status on import:
	// NotImportable, of which DomainsWithoutRow have no pending block at all.
	Importable        int64
	NotImportable     int64
	DomainsWithoutRow int64
	// RowsWithoutStatus: pending rows whose domain is not pendingTransfer, or
	// is not in the deposit. They are not imported.
	RowsWithoutStatus int64
	// RowsUnmappedRegistrar: pending rows whose requesting or acting registrar
	// is not in registrar_mapping.
	RowsUnmappedRegistrar int64
	// RowsActingNotSponsor: pending rows whose acting registrar is not the
	// domain's sponsor, as RFC 5731 §3.2.4 has it while a transfer is pending.
	RowsActingNotSponsor int64
}

// countPendingTransfers reads pendingTransferCounts from a staged database.
func countPendingTransfers(db *sql.DB) (pendingTransferCounts, error) {
	c := pendingTransferCounts{RowsByStatus: map[string]int64{}}
	count := func(dst *int64, query string) error {
		if err := db.QueryRow(query).Scan(dst); err != nil {
			return fmt.Errorf("count pending transfers: %w", err)
		}
		return nil
	}
	if err := count(&c.Domains, `SELECT COUNT(*) FROM domains d WHERE d.name IN `+sqlPendingTransferDomains); err != nil {
		return c, err
	}

	var err error
	if c.Staged, err = stagedHasTable(db, services.StagedDomainTransfersTable); err != nil {
		return c, fmt.Errorf("look for staged transfers: %w", err)
	}
	if !c.Staged {
		c.DomainsWithoutRow, c.NotImportable = c.Domains, c.Domains
		return c, nil
	}

	const table = services.StagedDomainTransfersTable
	rows, err := db.Query(`SELECT COALESCE(TRIM(status), ''), COUNT(*) FROM ` + table + ` GROUP BY 1`)
	if err != nil {
		return c, fmt.Errorf("count staged transfers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			return c, fmt.Errorf("count staged transfers: %w", err)
		}
		c.RowsByStatus[status] += n
		c.Rows += n
		if strings.EqualFold(status, string(entities.TransferStatusPending)) {
			c.PendingRows += n
		}
	}
	if err := rows.Err(); err != nil {
		return c, fmt.Errorf("count staged transfers: %w", err)
	}

	pendingRows := ` FROM ` + table + ` t WHERE ` + sqlIsPendingTransferRow
	for _, q := range []struct {
		dst   *int64
		query string
	}{
		{&c.Importable, `SELECT COUNT(*) FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains +
			` AND d.name IN ` + sqlImportableDomains},
		{&c.DomainsWithoutRow, `SELECT COUNT(*) FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains +
			` AND d.name NOT IN (SELECT t.domain_name` + pendingRows + `)`},
		{&c.RowsWithoutStatus, `SELECT COUNT(*)` + pendingRows +
			` AND t.domain_name NOT IN (SELECT d.name FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains + `)`},
		{&c.RowsUnmappedRegistrar, `SELECT COUNT(*)` + pendingRows + ` AND NOT ` + sqlRowRegistrarsMapped},
		// A join, not a correlated subquery: the staged domains table has no
		// index on name, and a subquery would scan it once per pending row.
		{&c.RowsActingNotSponsor, `SELECT COUNT(*) FROM ` + table + ` t JOIN domains d ON d.name = t.domain_name WHERE ` + sqlIsPendingTransferRow +
			` AND TRIM(COALESCE(d.clid, '')) != TRIM(COALESCE(t.ac_rr, ''))`},
	} {
		if err := count(q.dst, q.query); err != nil {
			return c, err
		}
	}
	c.NotImportable = c.Domains - c.Importable
	return c, nil
}

// detail is c as a check's Detail.
func (c pendingTransferCounts) detail() map[string]int64 {
	return map[string]int64{
		"domains_pending_transfer":                  c.Domains,
		"transfer_rows":                             c.Rows,
		"pending_transfer_rows":                     c.PendingRows,
		"pending_domains_without_transfer_row":      c.DomainsWithoutRow,
		"pending_rows_without_domain_status":        c.RowsWithoutStatus,
		"pending_rows_with_unmapped_registrar":      c.RowsUnmappedRegistrar,
		"pending_rows_acting_registrar_not_sponsor": c.RowsActingNotSponsor,
		"transfers_imported":                        c.Importable,
		"pending_transfer_statuses_dropped":         c.NotImportable,
	}
}

// checkPendingTransfers reports the transfers in progress in the staged
// database, as two checks, and adds their counts to summary.
//
// The import gives a pendingTransfer domain a pending transfer when the
// deposit's block is one (entities.Domain.PendingTransferFromDeposit), and
// otherwise loads the domain without the status: the status alone never
// ends, because the TransferApprovalLoop approves records and the losing
// registrar has nothing to answer. So:
//
//   - a pending block naming a registrar that is not mapped fails the gate.
//     It is the same defect as an unmapped sponsor, and has the same remedy:
//     map the registrar and run the import again;
//   - a pendingTransfer domain whose status will not be loaded for any other
//     reason (no pending block, an acting registrar that is not its sponsor,
//     a missing date) is a warning, with the domains sampled. The deposit
//     cannot be made to say more, and the import leaves the domain with its
//     sponsor. The importer report lists every one;
//   - except when the staging database has no transfers table at all: then
//     it was built before transfers were staged, every status would be
//     dropped, and the gate fails until it is built again.
func checkPendingTransfers(db *sql.DB, summary map[string]int64) ([]QACheck, error) {
	imported := QACheck{
		Rule:        qaRulePendingTransfers,
		Description: "Every domain the deposit has as pendingTransfer is imported with its pending transfer, so the transfer can be answered or approved after the import",
		Severity:    dataqa.SeverityWarning,
	}
	mapped := QACheck{
		Rule:        qaRuleTransferRegistrars,
		Description: "The requesting and acting registrars of every pending transfer resolve to a registrar_mapping entry",
		Severity:    dataqa.SeverityError,
	}
	c, err := countPendingTransfers(db)
	if err != nil {
		return nil, err
	}
	summary["domains_pending_transfer"] = c.Domains
	summary["transfers"] = c.Rows
	summary["transfers_pending"] = c.PendingRows
	summary["transfers_imported"] = c.Importable
	for status, n := range c.RowsByStatus {
		if status == "" {
			status = "unknown"
		}
		summary["transfers_status_"+status] = n
	}

	imported.Detail = c.detail()
	imported.AffectedCount = int(c.NotImportable)
	switch {
	case c.NotImportable == 0 && c.RowsWithoutStatus == 0:
		imported.Passed = true
		imported.Message = fmt.Sprintf("All %d pendingTransfer domain(s) are imported with their pending transfer (the deposit holds %d transfer block(s), %d pending)", c.Domains, c.Rows, c.PendingRows)
	case !c.Staged:
		imported.Severity = dataqa.SeverityError
		imported.Message = fmt.Sprintf("%d domain(s) are pendingTransfer and the staging database holds no transfer data: it was built before transfers were staged. Every one would be imported without the status. Build the staging database again", c.Domains)
	default:
		imported.Message = fmt.Sprintf("%d of %d pendingTransfer domain(s) will be imported without the status, because the deposit has no importable pending transfer for them (%d have no pending transfer block; %d block(s) name an acting registrar that is not the domain's sponsor; %d name a registrar that is not mapped). %d pending block(s) are for a domain that is not pendingTransfer and are not imported. %d transfer(s) will be imported",
			c.NotImportable, c.Domains, c.DomainsWithoutRow, c.RowsActingNotSponsor, c.RowsUnmappedRegistrar, c.RowsWithoutStatus, c.Importable)
	}
	if !imported.Passed {
		if imported.SampledItems, err = sampleDroppedPendingTransfers(db, c.Staged); err != nil {
			return nil, err
		}
	}

	mapped.AffectedCount = int(c.RowsUnmappedRegistrar)
	mapped.Passed = c.RowsUnmappedRegistrar == 0
	mapped.Message = fmt.Sprintf("Both registrars of all %d pending transfer(s) are mapped", c.PendingRows)
	if !mapped.Passed {
		mapped.Message = fmt.Sprintf("%d of %d pending transfer(s) name a registrar that is not mapped. Map the registrar (it is the gaining or the losing registrar of the transfer) and run the import again", c.RowsUnmappedRegistrar, c.PendingRows)
		if mapped.SampledItems, err = sampleUnmappedTransferRegistrars(db); err != nil {
			return nil, err
		}
	}
	return []QACheck{mapped, imported}, nil
}

// sampleDroppedPendingTransfers lists up to dataqa.MaxSampledItems
// pendingTransfer domains the import loads without the status, with what
// the deposit says about each one's transfer, those with no pending block
// first.
func sampleDroppedPendingTransfers(db *sql.DB, staged bool) ([]map[string]string, error) {
	query := `SELECT d.name, 0, '', '', '' FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains + ` ORDER BY d.name LIMIT ?`
	if staged {
		query = `SELECT d.name, t.id IS NOT NULL, COALESCE(t.re_rr, ''), COALESCE(t.ac_rr, ''), COALESCE(t.ac_date, '')
			FROM domains d
			LEFT JOIN ` + services.StagedDomainTransfersTable + ` t ON t.domain_name = d.name AND ` + sqlIsPendingTransferRow + `
			WHERE d.name IN ` + sqlPendingTransferDomains + `
				AND d.name NOT IN ` + sqlImportableDomains + `
			ORDER BY t.id IS NOT NULL, d.name LIMIT ?`
	}
	rows, err := db.Query(query, dataqa.MaxSampledItems)
	if err != nil {
		return nil, fmt.Errorf("sample pendingTransfer domains: %w", err)
	}
	defer rows.Close()
	var samples []map[string]string
	for rows.Next() {
		var name, reRr, acRr, acDate string
		var hasRow bool
		if err := rows.Scan(&name, &hasRow, &reRr, &acRr, &acDate); err != nil {
			return nil, fmt.Errorf("sample pendingTransfer domains: %w", err)
		}
		item := map[string]string{"domain": name, "transferInDeposit": "none"}
		if hasRow {
			item = map[string]string{"domain": name, "transferInDeposit": "pending", "requestingRegistrar": reRr, "actingRegistrar": acRr, "actionDate": acDate}
		}
		samples = append(samples, item)
	}
	return samples, rows.Err()
}

// sampleUnmappedTransferRegistrars lists up to dataqa.MaxSampledItems
// pending transfers that name a registrar not in registrar_mapping. The
// registrar still has the deposit's ID.
func sampleUnmappedTransferRegistrars(db *sql.DB) ([]map[string]string, error) {
	const query = `SELECT t.domain_name, COALESCE(t.re_rr, ''), COALESCE(t.ac_rr, '')
		FROM ` + services.StagedDomainTransfersTable + ` t WHERE ` + sqlIsPendingTransferRow + ` AND NOT ` + sqlRowRegistrarsMapped + `
		ORDER BY t.domain_name LIMIT ?`
	rows, err := db.Query(query, dataqa.MaxSampledItems)
	if err != nil {
		return nil, fmt.Errorf("sample unmapped transfer registrars: %w", err)
	}
	defer rows.Close()
	var samples []map[string]string
	for rows.Next() {
		var name, reRr, acRr string
		if err := rows.Scan(&name, &reRr, &acRr); err != nil {
			return nil, fmt.Errorf("sample unmapped transfer registrars: %w", err)
		}
		samples = append(samples, map[string]string{"domain": name, "requestingRegistrar": reRr, "actingRegistrar": acRr})
	}
	return samples, rows.Err()
}
