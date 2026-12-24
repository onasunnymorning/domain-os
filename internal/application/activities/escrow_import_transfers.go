package activities

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// qaRulePendingTransfers is the gate's check on the deposit's pending
// transfers.
const qaRulePendingTransfers = "pending_transfers_imported"

// Fragments of the queries below. A domain is pendingTransfer by the status
// the importer reads (services.DirectDBImporter.ImportDomains folds case,
// "_" and "-"); a transfer row is pending by <rdeDomain:trStatus>.
const (
	sqlIsPendingTransferStatus = `LOWER(REPLACE(REPLACE(TRIM(s.status), '_', ''), '-', '')) = 'pendingtransfer'`
	sqlPendingTransferDomains  = `(SELECT DISTINCT s.domain_name AS name FROM domain_statuses s WHERE ` + sqlIsPendingTransferStatus + `)`
	sqlIsPendingTransferRow    = `LOWER(TRIM(t.status)) = 'pending'`
	sqlRegistrarIsMapped       = ` IN (SELECT TRIM(registrar_clid) FROM registrar_mapping WHERE registrar_clid IS NOT NULL AND registrar_clid != '')`
)

// pendingTransferCounts is what the staged database says about transfers in
// progress. The Summary and the check's Detail carry all of it.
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
	// DomainsWithoutRow: pendingTransfer domains with no pending transfer row.
	DomainsWithoutRow int64
	// RowsWithoutStatus: pending rows whose domain is not pendingTransfer, or
	// is not in the deposit.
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

	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, services.StagedDomainTransfersTable).Scan(&tables); err != nil {
		return c, fmt.Errorf("look for staged transfers: %w", err)
	}
	if c.Staged = tables > 0; !c.Staged {
		c.DomainsWithoutRow = c.Domains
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
		{&c.DomainsWithoutRow, `SELECT COUNT(*) FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains +
			` AND d.name NOT IN (SELECT t.domain_name` + pendingRows + `)`},
		{&c.RowsWithoutStatus, `SELECT COUNT(*)` + pendingRows +
			` AND t.domain_name NOT IN (SELECT d.name FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains + `)`},
		{&c.RowsUnmappedRegistrar, `SELECT COUNT(*)` + pendingRows +
			` AND NOT (TRIM(COALESCE(t.re_rr, ''))` + sqlRegistrarIsMapped + ` AND TRIM(COALESCE(t.ac_rr, ''))` + sqlRegistrarIsMapped + `)`},
		// A join, not a correlated subquery: the staged domains table has no
		// index on name, and a subquery would scan it once per pending row.
		{&c.RowsActingNotSponsor, `SELECT COUNT(*) FROM ` + table + ` t JOIN domains d ON d.name = t.domain_name WHERE ` + sqlIsPendingTransferRow +
			` AND TRIM(COALESCE(d.clid, '')) != TRIM(COALESCE(t.ac_rr, ''))`},
	} {
		if err := count(q.dst, q.query); err != nil {
			return c, err
		}
	}
	return c, nil
}

// detail is c as the check's Detail.
func (c pendingTransferCounts) detail() map[string]int64 {
	return map[string]int64{
		"domains_pending_transfer":                  c.Domains,
		"transfer_rows":                             c.Rows,
		"pending_transfer_rows":                     c.PendingRows,
		"pending_domains_without_transfer_row":      c.DomainsWithoutRow,
		"pending_rows_without_domain_status":        c.RowsWithoutStatus,
		"pending_rows_with_unmapped_registrar":      c.RowsUnmappedRegistrar,
		"pending_rows_acting_registrar_not_sponsor": c.RowsActingNotSponsor,
		"transfers_imported":                        0,
	}
}

// checkPendingTransfers reports the transfers in progress in the staged
// database and adds their counts to summary.
//
// A domain imported as pendingTransfer with no transfer record behind it
// never leaves that state: the TransferApprovalLoop approves records, the
// losing registrar has nothing to answer, and the status stops the domain's
// own end of life. The import loads the status and no transfer record, so
// every pendingTransfer domain in a deposit is such a domain and fails the
// gate, whatever the deposit says about its transfer. The counts say how
// much of it the deposit could account for once transfers are imported.
func checkPendingTransfers(db *sql.DB, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRulePendingTransfers,
		Description: "Every domain imported as pendingTransfer has a pending transfer record, so the transfer can be answered or approved after the import",
		Severity:    dataqa.SeverityError,
	}
	c, err := countPendingTransfers(db)
	if err != nil {
		return check, err
	}
	summary["domains_pending_transfer"] = c.Domains
	summary["transfers"] = c.Rows
	summary["transfers_pending"] = c.PendingRows
	summary["transfers_imported"] = 0
	for status, n := range c.RowsByStatus {
		if status == "" {
			status = "unknown"
		}
		summary["transfers_status_"+status] = n
	}

	check.Detail = c.detail()
	check.AffectedCount = int(c.Domains)
	if c.Domains == 0 {
		check.Passed = true
		check.Message = fmt.Sprintf("No domain is pendingTransfer (the deposit holds %d transfer block(s), %d pending)", c.Rows, c.PendingRows)
		return check, nil
	}

	staged := fmt.Sprintf("The deposit holds %d pending transfer block(s): %d pendingTransfer domain(s) have none, %d block(s) are for a domain that is not pendingTransfer, %d name a registrar that is not mapped, %d name an acting registrar that is not the domain's sponsor",
		c.PendingRows, c.DomainsWithoutRow, c.RowsWithoutStatus, c.RowsUnmappedRegistrar, c.RowsActingNotSponsor)
	if !c.Staged {
		staged = "The staging database holds no transfer data"
	}
	check.Message = fmt.Sprintf("%d domain(s) are pendingTransfer and the import loads no transfer records: 0 of them would have a pending transfer after the import, so nothing would ever end those transfers. %s",
		c.Domains, staged)

	samples, err := samplePendingTransferDomains(db, c.Staged)
	if err != nil {
		return check, err
	}
	check.SampledItems = samples
	return check, nil
}

// samplePendingTransferDomains lists up to dataqa.MaxSampledItems
// pendingTransfer domains with what the deposit says about each one's
// transfer, those with no pending transfer block first.
func samplePendingTransferDomains(db *sql.DB, staged bool) ([]map[string]string, error) {
	query := `SELECT d.name, '', '', '' FROM domains d WHERE d.name IN ` + sqlPendingTransferDomains + ` ORDER BY d.name LIMIT ?`
	if staged {
		query = `SELECT d.name, COALESCE(t.re_rr, ''), COALESCE(t.ac_rr, ''), COALESCE(t.ac_date, '')
			FROM domains d
			LEFT JOIN ` + services.StagedDomainTransfersTable + ` t ON t.domain_name = d.name AND ` + sqlIsPendingTransferRow + `
			WHERE d.name IN ` + sqlPendingTransferDomains + `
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
		if err := rows.Scan(&name, &reRr, &acRr, &acDate); err != nil {
			return nil, fmt.Errorf("sample pendingTransfer domains: %w", err)
		}
		item := map[string]string{"domain": name, "transferInDeposit": "none"}
		if reRr != "" || acRr != "" || acDate != "" {
			item = map[string]string{"domain": name, "transferInDeposit": "pending", "requestingRegistrar": reRr, "actingRegistrar": acRr, "actionDate": acDate}
		}
		samples = append(samples, item)
	}
	return samples, rows.Err()
}
