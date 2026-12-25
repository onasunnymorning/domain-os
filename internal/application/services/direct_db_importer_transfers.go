package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-pg/pg/v10"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The deposit's transfers in progress (entities.DepositTransfer) are
// imported with their domains, in the transaction that writes the batch:
//
//   - a pendingTransfer domain with a pending transfer block gets a pending
//     row in domain_transfers, which the losing registrar answers or the
//     TransferApprovalLoop approves at its action date. Nothing is approved
//     here, even when the action date has passed;
//   - a pendingTransfer domain with no importable block is imported without
//     the status and reported (RunReport.DroppedPendingTransfers): the
//     gaining registrar cannot be known, and the status alone would never
//     end;
//   - a pending block for a domain that is not pendingTransfer is not
//     imported and reported (RunReport.SkippedTransfers).
//
// Only pending blocks are imported. A block that records a transfer already
// answered (clientApproved, serverApproved and so on) is left in the staging
// database: the deposit does not say what period it had or who sponsored
// the domain before it, which a DomainTransfer needs.

// stagedTransfer is a pending row of StagedDomainTransfersTable, its
// registrars already ClIDs.
type stagedTransfer struct {
	ReRr, ReDate, AcRr, AcDate, ExDate string
}

// readStagedPendingTransfers returns the pending transfer block of each
// domain named first to last that has one.
func readStagedPendingTransfers(sqliteDB *sql.DB, first, last string) (map[string]stagedTransfer, error) {
	rows, err := sqliteDB.Query(`SELECT domain_name, COALESCE(re_rr, ''), COALESCE(re_date, ''), COALESCE(ac_rr, ''), COALESCE(ac_date, ''), COALESCE(ex_date, '')
		FROM `+StagedDomainTransfersTable+`
		WHERE domain_name >= ? AND domain_name <= ? AND LOWER(TRIM(status)) = 'pending' ORDER BY id`, first, last)
	if err != nil {
		return nil, fmt.Errorf("IngestDomains: read staged transfers: %w", err)
	}
	defer rows.Close()
	out := map[string]stagedTransfer{}
	for rows.Next() {
		var name string
		var t stagedTransfer
		if err := rows.Scan(&name, &t.ReRr, &t.ReDate, &t.AcRr, &t.AcDate, &t.ExDate); err != nil {
			return nil, fmt.Errorf("IngestDomains: read staged transfers: %w", err)
		}
		if _, seen := out[name]; !seen { // a domain has one transfer block
			out[name] = t
		}
	}
	return out, rows.Err()
}

// depositTransfer is t as the domain layer reads it, its registrars mapped
// by mapClid. A date that cannot be read is left zero, which
// Domain.PendingTransferFromDeposit refuses where the date is required.
func (t stagedTransfer) depositTransfer(mapClid func(string) (string, bool)) (entities.DepositTransfer, error) {
	b := entities.DepositTransfer{Status: entities.TransferStatusPending}
	for _, r := range []struct {
		dst  *entities.ClIDType
		id   string
		role string
	}{{&b.RequestingClID, t.ReRr, "requesting"}, {&b.ActingClID, t.AcRr, "acting"}} {
		clid, ok := mapClid(r.id)
		if !ok {
			return b, fmt.Errorf("%w: the %s registrar %q is not mapped", entities.ErrDepositTransferNotImportable, r.role, strings.TrimSpace(r.id))
		}
		*r.dst = entities.ClIDType(clid)
	}
	b.RequestedAt, _ = parseDepositTime(strings.TrimSpace(t.ReDate))
	b.ActionDate, _ = parseDepositTime(strings.TrimSpace(t.AcDate))
	if ex := strings.TrimSpace(t.ExDate); ex != "" {
		var err error
		if b.ExpiryDate, err = parseDepositTime(ex); err != nil {
			return b, fmt.Errorf("%w: the expiry date %q cannot be read", entities.ErrDepositTransferNotImportable, ex)
		}
	}
	return b, nil
}

// transferReason is err as a report's reason: without the sentinel's own
// text, which the report's heading already says.
func transferReason(err error) string {
	return strings.TrimPrefix(err.Error(), entities.ErrDepositTransferNotImportable.Error()+": ")
}

// importedTransfer is a transfer to write with its domain.
type importedTransfer struct {
	domain   *entities.Domain
	transfer *entities.DomainTransfer
}

// planTransfer decides what the deposit's transfer data makes of d, as the
// file's comment lists, and records in report what it does not import. row
// is d's pending transfer block, if hasRow. It returns the transfer to
// write, or nil; d loses pendingTransfer when it has none.
func planTransfer(d *entities.Domain, row stagedTransfer, hasRow bool, mapClid func(string) (string, bool), report *RunReport) *entities.DomainTransfer {
	if !d.Status.PendingTransfer {
		if hasRow {
			report.SkippedTransfers = append(report.SkippedTransfers, SkippedItem{Name: d.Name.String(), Reason: "the domain is not pendingTransfer"})
		}
		return nil
	}
	err := fmt.Errorf("%w: the deposit has no pending transfer for the domain", entities.ErrDepositTransferNotImportable)
	if hasRow {
		var block entities.DepositTransfer
		if block, err = row.depositTransfer(mapClid); err == nil {
			var tr *entities.DomainTransfer
			if tr, err = d.PendingTransferFromDeposit(block); err == nil {
				return tr
			}
		}
	}
	dropPendingTransfer(d, transferReason(err), report)
	return nil
}

// dropPendingTransfer imports d without its pendingTransfer status, for
// reason.
func dropPendingTransfer(d *entities.Domain, reason string, report *RunReport) {
	d.EndTransfer()
	report.DroppedPendingTransfers = append(report.DroppedPendingTransfers, SkippedItem{Name: d.Name.String(), Reason: reason})
}

// requireRequestingRegistrars drops the transfers whose requesting registrar
// is not a registrar of this registry: domain_transfers has no foreign key
// to say so, and a transfer to nobody could not complete. known caches the
// answers across batches.
func (s *DirectDBImporter) requireRequestingRegistrars(ctx context.Context, planned []importedTransfer, known map[string]bool, report *RunReport) ([]importedTransfer, error) {
	var ask []string
	for _, p := range planned {
		clid := p.transfer.RequestingClID.String()
		if _, ok := known[clid]; !ok {
			known[clid] = false
			ask = append(ask, clid)
		}
	}
	if len(ask) > 0 {
		var found []string
		if _, err := s.PG.QueryContext(ctx, &found, `SELECT cl_id FROM registrars WHERE cl_id IN (?)`, pg.In(ask)); err != nil {
			return nil, fmt.Errorf("IngestDomains: look up requesting registrars: %w", err)
		}
		for _, clid := range found {
			known[clid] = true
		}
	}
	kept := planned[:0]
	for _, p := range planned {
		if known[p.transfer.RequestingClID.String()] {
			kept = append(kept, p)
			continue
		}
		dropPendingTransfer(p.domain, fmt.Sprintf("the requesting registrar %q is not a registrar here", p.transfer.RequestingClID), report)
	}
	return kept, nil
}

// writePendingTransfers makes domain_transfers agree with the batch just
// upserted: each planned transfer is the domain's pending transfer, and no
// other domain of the batch has one. It returns how many it wrote and how
// many it cancelled.
//
// It is safe to run again. A domain keeps the ROID it was first imported
// with, so the row is found by the stored domain; a pending row already
// there is brought to the deposit's values and a second one is never added.
// A pending row of a domain the deposit no longer has in transfer (a deposit
// imported again, or a later one) is ended as serverCancelled: the upsert
// has just cleared that domain's pendingTransfer, and the row alone would
// be listed as due for ever.
func writePendingTransfers(tx *pg.Tx, batch []*entities.Domain, planned []importedTransfer, now time.Time) (written, cancelled int64, err error) {
	names := make([]string, len(batch))
	for i, d := range batch {
		names[i] = d.Name.String()
	}
	const pending, serverCancelled = string(entities.TransferStatusPending), string(entities.TransferStatusServerCancelled)

	var inTransfer []string
	for _, p := range planned {
		t, name := p.transfer, p.domain.Name.String()
		inTransfer = append(inTransfer, name)
		var expiry *time.Time
		if !t.ExpiryDate.IsZero() {
			expiry = &t.ExpiryDate
		}
		res, err := tx.Exec(`UPDATE domain_transfers t
			SET domain_name = ?, requesting_cl_id = ?, requested_at = ?, losing_cl_id = ?, acting_cl_id = ?, action_date = ?, years = ?, expiry_date = ?
			FROM domains d WHERE d.name = ? AND t.domain_ro_id = d.ro_id AND t.status = ?`,
			name, t.RequestingClID.String(), t.RequestedAt, t.LosingClID.String(), t.ActingClID.String(), t.ActionDate, t.Years, expiry, name, pending)
		if err != nil {
			return written, cancelled, fmt.Errorf("update the pending transfer of %s: %w", name, err)
		}
		if res.RowsAffected() == 0 {
			res, err = tx.Exec(`INSERT INTO domain_transfers (domain_ro_id, domain_name, status, requesting_cl_id, requested_at, losing_cl_id, acting_cl_id, action_date, years, expiry_date)
				SELECT d.ro_id, d.name, ?, ?, ?, ?, ?, ?, ?, ? FROM domains d WHERE d.name = ?`,
				pending, t.RequestingClID.String(), t.RequestedAt, t.LosingClID.String(), t.ActingClID.String(), t.ActionDate, t.Years, expiry, name)
			if err != nil {
				return written, cancelled, fmt.Errorf("insert the pending transfer of %s: %w", name, err)
			}
			if res.RowsAffected() != 1 {
				return written, cancelled, fmt.Errorf("insert the pending transfer of %s: the domain was not written", name)
			}
		}
		written++
	}

	query := `UPDATE domain_transfers t SET status = ?, acting_cl_id = t.losing_cl_id, action_date = ?, expiry_date = NULL
		FROM domains d WHERE d.name IN (?) AND t.domain_ro_id = d.ro_id AND t.status = ?`
	args := []interface{}{serverCancelled, now, pg.In(names), pending}
	if len(inTransfer) > 0 {
		query += ` AND d.name NOT IN (?)`
		args = append(args, pg.In(inTransfer))
	}
	res, err := tx.Exec(query, args...)
	if err != nil {
		return written, cancelled, fmt.Errorf("cancel the transfers the deposit no longer has: %w", err)
	}
	return written, int64(res.RowsAffected()), nil
}
