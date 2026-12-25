package activities

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// qaRuleContactPostalInfoStaged is the gate's check that the staged database
// holds the deposit's contact postal info.
const qaRuleContactPostalInfoStaged = "contact_postal_info_staged"

// checkStagedContactPostalInfo reports whether the staged database holds the
// deposit's contact postal info and adds its counts to summary.
//
// IngestContacts imports a contact's postal info only when the staged
// database has its table (services.StagedContactPostalInfoTable); without it
// every contact is imported as the deposit's other data has it and the postal
// info already stored is left alone. A staged database lacks the table when
// it was built before postal info was staged, and one already in storage is
// reused as it is. Like the DS records check, this warns and does not fail
// the gate: nothing stored is lost by importing without the table, and
// building the staged database again and importing again adds what is
// missing.
func checkStagedContactPostalInfo(db *sql.DB, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleContactPostalInfoStaged,
		Description: "The staging database holds the deposit's contact postal info, so contacts are imported with their names and addresses",
		Severity:    dataqa.SeverityWarning,
	}
	staged, err := stagedHasTable(db, services.StagedContactPostalInfoTable)
	if err != nil {
		return check, fmt.Errorf("look for staged contact postal info: %w", err)
	}
	if !staged {
		check.Message = "The staging database holds no contact postal info: every contact would be imported without a name or an address, and postal info already stored would be left as it is. Build the staging database again to import it"
		return check, nil
	}
	var records, contacts, without int64
	if err := db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT contact_id) FROM `+services.StagedContactPostalInfoTable).Scan(&records, &contacts); err != nil {
		return check, fmt.Errorf("count staged contact postal info: %w", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM contacts c WHERE NOT EXISTS (SELECT 1 FROM ` + services.StagedContactPostalInfoTable + ` p WHERE p.contact_id = c.id)`).Scan(&without); err != nil {
		return check, fmt.Errorf("count staged contacts without postal info: %w", err)
	}
	summary["contact_postal_info"] = records
	summary["contacts_without_postal_info"] = without
	check.Passed = true
	check.Message = fmt.Sprintf("The deposit holds %d postal info record(s) for %d contact(s); %d contact(s) have none", records, contacts, without)
	return check, nil
}

// deleteRowsOfMissingContacts deletes, from the base database, the statuses
// and the postal info of contacts that are no longer in it, and returns how
// many rows went from each table. CleanOrphanedContacts runs it after it has
// deleted contacts. A table the database lacks is skipped. Every table is
// tried: a failure on one is returned with the counts of the others.
func deleteRowsOfMissingContacts(ctx context.Context, db *sql.DB) (map[string]int, error) {
	deleted := map[string]int{}
	var errs []error
	for _, table := range []string{services.StagedContactStatusesTable, services.StagedContactPostalInfoTable} {
		has, err := stagedHasTable(db, table)
		if err != nil {
			errs = append(errs, fmt.Errorf("look for %s: %w", table, err))
			continue
		}
		if !has {
			continue
		}
		// #nosec G202 -- table is one of two compile-time constants
		res, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE contact_id NOT IN (SELECT id FROM contacts)`)
		if err != nil {
			errs = append(errs, fmt.Errorf("delete from %s: %w", table, err))
			continue
		}
		n, _ := res.RowsAffected() // SQLite always reports it
		deleted[table] = int(n)
	}
	return deleted, errors.Join(errs...)
}
