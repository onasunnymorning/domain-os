package activities

import (
	"database/sql"
	"fmt"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// qaRuleDSRecordsStaged is the gate's check that the staged database holds
// the deposit's DNSSEC data.
const qaRuleDSRecordsStaged = "ds_records_staged"

// checkStagedDSRecords reports whether the staged database holds the
// deposit's DS records and adds their counts to summary.
//
// IngestDomains imports DS records only when the staged database has their
// table (services.StagedDSRecordsTable); without it every domain is imported
// as the deposit's other data has it and the DS records already stored are
// left alone. A staged database lacks the table when it was built before DS
// records were staged, and one already in storage is reused as it is. The
// staged database cannot say whether the deposit has signed domains, so this
// warns and does not fail the gate, where the transfers check, which can
// count the pendingTransfer domains it would lose, fails it.
func checkStagedDSRecords(db *sql.DB, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleDSRecordsStaged,
		Description: "The staging database holds the deposit's DS records, so signed domains are imported with them",
		Severity:    dataqa.SeverityWarning,
	}
	staged, err := stagedHasTable(db, services.StagedDSRecordsTable)
	if err != nil {
		return check, fmt.Errorf("look for staged DS records: %w", err)
	}
	if !staged {
		check.Message = "The staging database holds no DNSSEC data: every domain would be imported without DS records, and DS records already stored would be left as they are. If the deposit has signed domains, build the staging database again"
		return check, nil
	}
	var records, domains int64
	if err := db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT domain_name) FROM `+services.StagedDSRecordsTable).Scan(&records, &domains); err != nil {
		return check, fmt.Errorf("count staged DS records: %w", err)
	}
	summary["ds_records"] = records
	summary["domains_signed"] = domains
	check.Passed = true
	check.Message = fmt.Sprintf("The deposit holds %d DS record(s) for %d domain(s)", records, domains)
	return check, nil
}
