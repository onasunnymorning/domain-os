package activities

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// What the deposit says about itself, and the two QA checks that hold the
// staged data against it.
//
// The staged database is built from the deposit in several steps, and every
// other check reads only the staged database: a step that lost every contact
// would leave it as consistent as a deposit that never had one. The deposit's
// header declares how many objects of each kind it holds (RFC 9022, section
// 5.9) and its watermark says when it was made (RFC 8909); the analysis of
// the deposit keeps both, in the run folder. QA reads them from there.

const (
	qaRuleDepositHeaderCounts = "deposit_header_counts"
	qaRuleExpiryInPast        = "expiry_date_in_past"
)

// depositObjects are the kinds of object the header check compares, by the
// name of the staged table, in the order the report names them.
var depositObjects = []struct{ table, uri string }{
	{"domains", entities.DOMAIN_URI},
	{"contacts", entities.CONTACT_URI},
	{"hosts", entities.HOST_URI},
	{"nndns", entities.NNDN_URI},
}

// depositFacts is what the deposit says about itself.
type depositFacts struct {
	// Watermark is when the deposit was made; zero when the deposit names
	// none that can be read.
	Watermark time.Time
	// Declared is the header's count by staged table. A kind the header does
	// not count is absent, which is not the same as a count of 0.
	Declared map[string]int64
}

// parseDepositFacts reads the watermark and the header counts from the
// analysis of a deposit (services.XMLEscrowService, saved as
// <deposit>-analysis.json).
func parseDepositFacts(analysis []byte) (depositFacts, error) {
	var doc struct {
		Deposit entities.RDEDeposit `json:"deposit"`
		Header  entities.RDEHeader  `json:"header"`
	}
	if err := json.Unmarshal(analysis, &doc); err != nil {
		return depositFacts{}, fmt.Errorf("read the analysis of the deposit: %w", err)
	}
	facts := depositFacts{Declared: map[string]int64{}}
	for _, c := range doc.Header.Count {
		for _, o := range depositObjects {
			if c.Uri == o.uri {
				// A header can count a kind more than once, by rcdn or
				// by registrar (RFC 9022, section 5.9.1): the counts add up.
				facts.Declared[o.table] += int64(c.ID)
			}
		}
	}
	if w := strings.TrimSpace(doc.Deposit.Watermark); w != "" {
		if t, err := time.Parse(time.RFC3339Nano, w); err == nil {
			facts.Watermark = t.UTC()
		}
	}
	return facts, nil
}

// parseContactsCleaned reads how many contacts CleanOrphanedContacts deleted
// from its report (cleanup-report.json). Those contacts were in the deposit
// and are, on purpose, not staged.
func parseContactsCleaned(report []byte) (int64, error) {
	var doc CleanOrphanedContactsResult
	if err := json.Unmarshal(report, &doc); err != nil {
		return 0, fmt.Errorf("read the contact cleanup report: %w", err)
	}
	return int64(doc.DeletedContacts), nil
}

// checkDepositHeaderCounts compares what is staged with what the deposit's
// header declares, kind by kind, and adds the declared counts to summary.
//
//   - Domains and NNDNs are staged as the deposit has them: any difference
//     is reported.
//   - Contacts are too, less those CleanOrphanedContacts deleted
//     (contactsCleaned): contacts of a registrar that holds nothing else,
//     which no domain names.
//   - Hosts are compared as they were before they were made per registrar
//     (summary "hosts_in_deposit", which checkStagedHosts sets and which has
//     to run first). Only fewer fails the check: resolving a registrar that
//     holds nothing but hosts can add a copy of one. More passes, and the
//     message and the detail ("hosts_more_than_declared") say how many.
//
// A kind the header does not count is left out and named. With no header to
// read (facts is nil, why says why) the check does not pass: the counts were
// compared with nothing, and the report should not read as if they had been.
// It warns and does not fail the gate, as entity_count_consistency does: the
// operator sees the difference before confirming.
func checkDepositHeaderCounts(facts *depositFacts, why string, summary map[string]int64, contactsCleaned int64) QACheck {
	check := QACheck{
		Rule:        qaRuleDepositHeaderCounts,
		Description: "The staging database holds as many domains, contacts, hosts and NNDNs as the deposit's header declares",
		Severity:    dataqa.SeverityWarning,
	}
	if facts == nil {
		check.Message = "The deposit's header could not be read (" + why + "), so the staged counts were compared with nothing. A staging step that lost objects would not show in this report"
		return check
	}

	detail := map[string]int64{"contacts_removed_before_staging": contactsCleaned}
	var held, differing, notCounted []string
	var difference int64
	surplus := ""
	for _, o := range depositObjects {
		declared, counted := facts.Declared[o.table]
		if !counted {
			notCounted = append(notCounted, o.table)
			continue
		}
		summary["deposit_"+o.table] = declared
		detail["declared_"+o.table] = declared

		staged, known := summary[o.table], true
		note := ""
		switch o.table {
		case "contacts":
			if contactsCleaned > 0 {
				note = fmt.Sprintf(" and %d removed with registrars that hold nothing else", contactsCleaned)
			}
		case "hosts":
			staged, known = summary["hosts_in_deposit"]
			note = " before hosts were made per registrar"
		}
		if !known {
			notCounted = append(notCounted, o.table)
			continue
		}
		detail["staged_"+o.table] = staged

		accounted := staged
		switch o.table {
		case "contacts":
			accounted += contactsCleaned
		case "hosts":
			// A host whose broken name was repaired to the name of a host
			// the deposit also holds is one object fewer, and no host lost.
			if merged := summary[summaryHostsMergedByRepair]; merged > 0 {
				accounted += merged
				note += fmt.Sprintf(" and %d merged into the host of their repaired name", merged)
			}
		}
		missing := declared - accounted
		if o.table == "hosts" && missing < 0 {
			// No host is missing, so the check passes, and the report still
			// says how many more there are: a reader who holds the header's
			// count against the staged one finds the difference named.
			detail["hosts_more_than_declared"] = -missing
			surplus = fmt.Sprintf("%d host(s) were staged%s, %d more than the header declares. More is not a difference: no host is missing, and a host of a registrar that sponsors no domain is copied to every registrar whose domains use it", staged, note, -missing)
			held = append(held, fmt.Sprintf("%d %s", declared, o.table))
			continue
		}
		if missing == 0 {
			held = append(held, fmt.Sprintf("%d %s", declared, o.table))
			continue
		}
		if missing < 0 {
			difference -= missing
		} else {
			difference += missing
		}
		differing = append(differing, fmt.Sprintf("%s: %d declared, %d staged%s", o.table, declared, staged, note))
	}
	check.Detail = detail

	var msg []string
	switch {
	case len(differing) > 0:
		check.AffectedCount = int(difference)
		msg = append(msg, "The staging database does not hold what the deposit's header declares ("+strings.Join(differing, "; ")+")")
		if len(held) > 0 {
			msg = append(msg, "It does hold the declared "+strings.Join(held, ", "))
		}
	case len(held) == 0:
		msg = append(msg, "The deposit's header counts none of the objects that are staged, so the staged counts were compared with nothing")
	default:
		check.Passed = true
		msg = append(msg, "The staging database holds what the deposit's header declares: "+strings.Join(held, ", "))
		if declared, counted := facts.Declared["contacts"]; counted && declared == 0 {
			msg = append(msg, "The deposit declares no contacts: its domains have none to be imported with")
		}
	}
	if surplus != "" {
		msg = append(msg, surplus)
	}
	if len(notCounted) > 0 {
		msg = append(msg, "Not compared, because the header or the staging database has no count for them: "+strings.Join(notCounted, ", "))
	}
	check.Message = strings.Join(msg, ". ")
	return check
}

// stagedDateBound is t as the staged dates are compared with it. A deposit's
// dates are RFC 3339 in UTC ("2026-08-06T23:59:59.0Z"), which sort as text
// up to the second.
func stagedDateBound(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05")
}

// checkExpiryInPast counts the staged domains whose expiry date is before
// now, and says how many of those had already expired when the deposit was
// made (its watermark) and how many expired since.
//
// The two are different things. A domain that had expired at the watermark is
// in the deposit as its registry had it: in its grace or redemption period.
// One that expired since is an effect of the deposit's age: at its registry
// it has since been renewed or is on its way to deletion, and the deposit
// cannot say which.
// With no watermark the split is left out and the message says so.
//
// It informs and never fails: both are imported as the deposit has them. The
// 50 domains that expired first are sampled, and the detail counts all of
// them by month.
func checkExpiryInPast(db *sql.DB, now, watermark time.Time, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleExpiryInPast,
		Description: "Domains whose expiry date has already passed — expected for recently-expired domains pending deletion",
		Severity:    dataqa.SeverityInfo,
		Passed:      true, // past expiry dates are informational, not a failure
		Message:     "No domains have expiry dates in the past",
	}
	const hasExpiry = `exdate IS NOT NULL AND exdate != ''`
	nowBound := stagedDateBound(now)

	var total int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM domains WHERE `+hasExpiry+` AND exdate < ?`, nowBound).Scan(&total); err != nil {
		return check, fmt.Errorf("count expired domains: %w", err)
	}
	summary["domains_expired"] = total
	check.AffectedCount = int(total)
	if total == 0 {
		return check, nil
	}

	detail := map[string]any{}
	check.Message = fmt.Sprintf("%d domains have expiry dates in the past", total)
	if watermark.IsZero() || watermark.After(now) {
		check.Message += ". The deposit's watermark could not be read, so this cannot say how many had expired when the deposit was made and how many expired since"
	} else {
		var atDeposit int64
		if err := db.QueryRow(`SELECT COUNT(*) FROM domains WHERE `+hasExpiry+` AND exdate < ?`, stagedDateBound(watermark)).Scan(&atDeposit); err != nil {
			return check, fmt.Errorf("count domains expired at the watermark: %w", err)
		}
		since := total - atDeposit
		ageDays := int64(now.Sub(watermark).Hours() / 24)
		summary["domains_expired_at_deposit"] = atDeposit
		summary["domains_expired_since_deposit"] = since
		summary["deposit_age_days"] = ageDays
		detail["deposit_watermark"] = watermark.Format(time.RFC3339)
		detail["deposit_age_days"] = ageDays
		detail["expired_at_deposit"] = atDeposit
		detail["expired_since_deposit"] = since
		check.Message += fmt.Sprintf(": %d had expired when the deposit was made (%s) and %d expired in the %d day(s) since. At the registry the deposit comes from those have since been renewed or are on their way to deletion; a newer deposit would say which",
			atDeposit, watermark.Format("2006-01-02"), since, ageDays)
	}

	rows, err := db.Query(`SELECT substr(exdate, 1, 7), COUNT(*) FROM domains WHERE `+hasExpiry+` AND exdate < ? GROUP BY 1`, nowBound)
	if err != nil {
		return check, fmt.Errorf("count expired domains by month: %w", err)
	}
	byMonth := map[string]int64{}
	for rows.Next() {
		var month string
		var n int64
		if err := rows.Scan(&month, &n); err != nil {
			rows.Close()
			return check, fmt.Errorf("count expired domains by month: %w", err)
		}
		byMonth[month] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return check, fmt.Errorf("count expired domains by month: %w", err)
	}
	rows.Close()
	detail["expired_by_month"] = byMonth
	check.Detail = detail

	rows, err = db.Query(`SELECT name, exdate FROM domains WHERE `+hasExpiry+` AND exdate < ? ORDER BY exdate ASC, name LIMIT ?`, nowBound, dataqa.MaxSampledItems)
	if err != nil {
		return check, fmt.Errorf("sample expired domains: %w", err)
	}
	defer rows.Close()
	var samples []map[string]string
	for rows.Next() {
		var domain, exdate string
		if err := rows.Scan(&domain, &exdate); err != nil {
			return check, fmt.Errorf("sample expired domains: %w", err)
		}
		samples = append(samples, map[string]string{"domain": domain, "expiryDate": exdate})
	}
	if err := rows.Err(); err != nil {
		return check, fmt.Errorf("sample expired domains: %w", err)
	}
	check.SampledItems = samples
	return check, nil
}

// objectReader is the part of the object store the two readers below use.
type objectReader interface {
	Exists(ctx context.Context, key string) (bool, error)
	DownloadToFile(ctx context.Context, key string) (string, error)
}

// readObject reads a small object whole.
func readObject(ctx context.Context, store objectReader, key string) ([]byte, error) {
	path, err := store.DownloadToFile(ctx, key)
	if err != nil {
		return nil, err
	}
	defer os.Remove(path)
	return os.ReadFile(path) // #nosec G304 -- the path is the temporary file the download just wrote
}

// readDepositFacts reads the deposit's facts from the analysis at key. It
// returns nil and why when there is nothing to read: no key, no object, or
// one that is not an analysis.
func readDepositFacts(ctx context.Context, store objectReader, key string) (facts *depositFacts, why string) {
	if strings.TrimSpace(key) == "" {
		return nil, "the import did not say where the analysis of the deposit is"
	}
	data, err := readObject(ctx, store, key)
	if err != nil {
		return nil, "the analysis of the deposit could not be read: " + err.Error()
	}
	parsed, err := parseDepositFacts(data)
	if err != nil {
		return nil, err.Error()
	}
	return &parsed, ""
}

// readContactsCleaned reads how many contacts CleanOrphanedContacts deleted
// in this run. It writes its report only when it deleted or moved something,
// so no report is none deleted; a report that cannot be read counts as none
// too, and the header check then shows the contacts as missing.
func readContactsCleaned(ctx context.Context, store objectReader, runPrefix string) int64 {
	if strings.TrimSpace(runPrefix) == "" {
		return 0
	}
	key := runPrefix + "/cleanup-report.json"
	if exists, err := store.Exists(ctx, key); err != nil || !exists {
		return 0
	}
	data, err := readObject(ctx, store, key)
	if err != nil {
		return 0
	}
	n, err := parseContactsCleaned(data)
	if err != nil {
		return 0
	}
	return n
}
