package activities

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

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

// qaRuleContactPostalInfoComplete is the gate's check that every staged
// postal info record has the fields RFC 5733 requires.
const qaRuleContactPostalInfoComplete = "contact_postal_info_complete"

// checkStagedContactPostalInfoComplete counts the staged postal info records
// that have no name, no city or no country code, and adds the counts to
// summary. It is called only when the staged database has the table.
//
// IngestContacts imports such a record with the field left blank: nothing is
// made up for it and the rest of the record is kept. The stored record is
// not valid postal info, so a read of the contact leaves that form out until
// the registrar sends a whole one. That is what the operator is told before
// confirming, with the size of it: the check warns and does not fail the
// gate, because the deposit cannot be made to say more. Up to 50 contact IDs
// are sampled, and never a name or an address; the importer report counts
// them all and lists the first services.MaxReportedBlankPostalInfo.
func checkStagedContactPostalInfoComplete(db *sql.DB, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleContactPostalInfoComplete,
		Description: "Every postal info record in the deposit has a name, a city and a country code",
		Severity:    dataqa.SeverityWarning,
	}
	blank := func(col string) string { return "TRIM(COALESCE(" + col + ", '')) = ''" }
	var incomplete, contacts, noName, noCity, noCountry int64
	// #nosec G202 -- the table is a compile-time constant and the columns are literals
	err := db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT contact_id),
		COALESCE(SUM(CASE WHEN `+blank("name")+` THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN `+blank("city")+` THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN `+blank("country_code")+` THEN 1 ELSE 0 END), 0)
		FROM `+services.StagedContactPostalInfoTable+`
		WHERE `+blank("name")+` OR `+blank("city")+` OR `+blank("country_code")).Scan(&incomplete, &contacts, &noName, &noCity, &noCountry)
	if err != nil {
		return check, fmt.Errorf("count staged contact postal info with blank fields: %w", err)
	}
	summary["contact_postal_info_incomplete"] = incomplete
	summary["contact_postal_info_without_name"] = noName
	summary["contact_postal_info_without_city"] = noCity
	summary["contact_postal_info_without_country"] = noCountry
	if incomplete == 0 {
		check.Passed = true
		check.Message = "Every postal info record has a name, a city and a country code"
		return check, nil
	}

	// One row per contact, with the fields its records lack: the report
	// viewer draws a sample as a table and needs named columns.
	anyBlank := func(col string) string { return "MAX(CASE WHEN " + blank(col) + " THEN 1 ELSE 0 END)" }
	// #nosec G202 -- as above
	rows, err := db.Query(`SELECT contact_id, `+anyBlank("name")+`, `+anyBlank("city")+`, `+anyBlank("country_code")+`
		FROM `+services.StagedContactPostalInfoTable+`
		WHERE `+blank("name")+` OR `+blank("city")+` OR `+blank("country_code")+`
		GROUP BY contact_id ORDER BY contact_id LIMIT ?`, dataqa.MaxSampledItems)
	if err != nil {
		return check, fmt.Errorf("sample staged contact postal info with blank fields: %w", err)
	}
	defer rows.Close()
	var sample []map[string]string
	for rows.Next() {
		var id string
		var name, city, country bool
		if err := rows.Scan(&id, &name, &city, &country); err != nil {
			return check, fmt.Errorf("sample staged contact postal info with blank fields: %w", err)
		}
		var missing []string
		if name {
			missing = append(missing, "name")
		}
		if city {
			missing = append(missing, "city")
		}
		if country {
			missing = append(missing, "country code")
		}
		sample = append(sample, map[string]string{"contact": id, "missing": strings.Join(missing, ", ")})
	}
	if err := rows.Err(); err != nil {
		return check, fmt.Errorf("sample staged contact postal info with blank fields: %w", err)
	}

	check.AffectedCount = int(contacts)
	check.SampledItems = sample
	check.Message = fmt.Sprintf("%d postal info record(s) of %d contact(s) lack a required field: %d have no name, %d no city, %d no country code. "+
		"They are imported with those fields blank, and nothing is made up for them. Such a record is not valid postal info: "+
		"the contact is shown without that form until its registrar sends a whole one. The importer report counts them all and lists the first %d",
		incomplete, contacts, noName, noCity, noCountry, services.MaxReportedBlankPostalInfo)
	return check, nil
}
