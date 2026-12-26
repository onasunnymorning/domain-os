package activities

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

const (
	qaRuleHostNamesRefused  = "host_names_refused"
	qaRuleHostNamesRepaired = "host_names_repaired"
)

// summaryHostsMergedByRepair is the summary key for the host objects of the
// deposit that are not staged because their name was repaired to that of a
// host the deposit also holds. checkDepositHeaderCounts adds them back: the
// deposit's header counts them.
const summaryHostsMergedByRepair = "host_names_repaired_hosts_merged"

// stagedHostNameRepairsTable records every host name repairStagedHostNames
// changed, one row a name as the deposit had it. A staged database without
// it was built before names were repaired.
const stagedHostNameRepairsTable = "staged_host_name_repairs"

// codePoints writes characters nobody can see as "U+200B", for a report.
func codePoints(rs []rune) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, fmt.Sprintf("U+%04X", r))
	}
	return out
}

// hostNameRepair is one host name that was changed at staging.
type hostNameRepair struct {
	// Old is the name in the deposit, New the name it is staged under.
	Old, New string
	// Removed are the characters taken out, as code points.
	Removed []string
	// Links is the number of links that ended at Old, Domains the number of
	// domains they belong to.
	Links, Domains int64
	// Merged says the deposit already held a host named New: the links were
	// moved to it and the host named Old was not kept.
	Merged bool
	// HostsDropped is the number of host objects named Old that were not
	// kept because of that. The deposit's header counts them.
	HostsDropped int64
}

// repairStagedHostNames renames every staged host whose name is not valid
// only because of characters nobody can see in it (a zero-width space, a
// word joiner or a byte-order mark pasted with the name), to the name
// without them (entities.NameWithoutInvisibleCharacters). Such a name
// resolves to nothing, and the importer would skip the host and every link
// that ends at it. A name that is not valid for any other reason is left
// alone, for the gate to list (host_names_refused).
//
// The name changes in the hosts, in the links, and in the addresses and
// statuses staged under it. Where the deposit already holds a host of the
// repaired name, the links move to that one and the broken host is not
// kept. That host keeps its own addresses and statuses, and gets the broken
// host's only where it has none; a link a domain then has twice is kept
// once.
//
// It runs before the hosts are made per registrar, in one transaction, and
// records what it did in stagedHostNameRepairsTable. The gate lists every
// repair as a finding to acknowledge (host_names_repaired): the rename is
// applied without asking, and nobody can confirm the import without having
// been shown it. Run again on its own result it changes nothing.
func repairStagedHostNames(ctx context.Context, db *sql.DB) ([]hostNameRepair, error) {
	fail := func(what string, err error) ([]hostNameRepair, error) {
		return nil, fmt.Errorf("repair staged host names: %s: %w", what, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fail("begin", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op once committed

	// The statements below find hosts and links by name.
	if err := indexStagedHosts(ctx, tx); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+stagedHostNameRepairsTable+` (
		old_name TEXT PRIMARY KEY, new_name TEXT NOT NULL, removed TEXT NOT NULL,
		links INTEGER NOT NULL, domains INTEGER NOT NULL, merged INTEGER NOT NULL,
		hosts_dropped INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return fail("create the record", err)
	}

	// Every name a host has or a link ends at.
	rows, err := tx.QueryContext(ctx, `
		SELECT name FROM hosts WHERE name IS NOT NULL AND name <> ''
		UNION
		SELECT nameserver FROM domain_nameservers WHERE nameserver IS NOT NULL AND nameserver <> ''
		ORDER BY 1`)
	if err != nil {
		return fail("read the names", err)
	}
	var repairs []hostNameRepair
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return fail("read the names", err)
		}
		if dn, err := entities.NewDomainName(name); err == nil && dn != nil {
			continue
		}
		clean, removed, ok := entities.NameWithoutInvisibleCharacters(name)
		if !ok || clean == name {
			continue
		}
		repairs = append(repairs, hostNameRepair{Old: name, New: clean, Removed: codePoints(removed)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fail("read the names", err)
	}
	rows.Close()

	exec := func(what, stmt string, args ...any) (int64, error) {
		r, err := tx.ExecContext(ctx, stmt, args...)
		if err != nil {
			return 0, fmt.Errorf("repair staged host names: %s: %w", what, err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("repair staged host names: %s: %w", what, err)
		}
		return n, nil
	}
	for i := range repairs {
		r := &repairs[i]
		var held int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosts WHERE name = ?`, r.New).Scan(&held); err != nil {
			return fail("look for a host of the repaired name", err)
		}
		r.Merged = held > 0
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT domain_name) FROM domain_nameservers WHERE nameserver = ?`, r.Old).Scan(&r.Domains); err != nil {
			return fail("count the domains of a name", err)
		}

		if r.Links, err = exec("rename in the links", `UPDATE domain_nameservers SET nameserver = ? WHERE nameserver = ?`, r.New, r.Old); err != nil {
			return nil, err
		}
		// A domain that listed both the broken name and the right one now
		// has the same nameserver twice.
		if _, err = exec("drop repeated links", `
			DELETE FROM domain_nameservers
			WHERE nameserver = ?1 AND rowid NOT IN (
				SELECT MIN(rowid) FROM domain_nameservers WHERE nameserver = ?1 GROUP BY domain_name)`, r.New); err != nil {
			return nil, err
		}

		if r.Merged {
			// The deposit has the host under its right name: that one stays,
			// with its own addresses and statuses. Where it has none of a
			// kind, the broken host's are kept under the right name, so that
			// glue the deposit holds only for the broken name is not lost.
			if r.HostsDropped, err = exec("drop the broken host", `DELETE FROM hosts WHERE name = ?`, r.Old); err != nil {
				return nil, err
			}
			for _, table := range []string{"host_addresses", "host_statuses"} {
				var own int64
				// #nosec G202 -- table is one of two compile-time constants
				if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE host_name = ?`, r.New).Scan(&own); err != nil {
					if strings.Contains(err.Error(), "no such table") {
						continue
					}
					return fail("read what is staged under the repaired name", err)
				}
				if own > 0 {
					// #nosec G202 -- table is one of two compile-time constants
					_, err = exec("drop what was staged under the broken name", `DELETE FROM `+table+` WHERE host_name = ?`, r.Old)
				} else {
					// #nosec G202 -- table is one of two compile-time constants
					_, err = exec("keep what was staged under the broken name", `UPDATE `+table+` SET host_name = ? WHERE host_name = ?`, r.New, r.Old)
				}
				if err != nil {
					return nil, err
				}
			}
		} else {
			for _, stmt := range []string{
				`UPDATE hosts SET name = ? WHERE name = ?`,
				`UPDATE host_addresses SET host_name = ? WHERE host_name = ?`,
				`UPDATE host_statuses SET host_name = ? WHERE host_name = ?`,
			} {
				if _, err = exec("rename the host", stmt, r.New, r.Old); err != nil && !strings.Contains(err.Error(), "no such table") {
					return nil, err
				}
			}
		}
		if _, err = exec("record the repair", `
			INSERT OR REPLACE INTO `+stagedHostNameRepairsTable+` (old_name, new_name, removed, links, domains, merged, hosts_dropped)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, r.Old, r.New, strings.Join(r.Removed, " "), r.Links, r.Domains, r.Merged, r.HostsDropped); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return fail("commit", err)
	}
	return repairs, nil
}

// checkHostNamesRepaired lists the host names repairStagedHostNames changed,
// each as the deposit had it beside the name it is staged under.
//
// The rename is already in the staged data. It is a finding to acknowledge
// so that whoever confirms the import has been shown every one: a name
// without its invisible character is almost always the name that was meant,
// and "almost always" is for a person to accept. Somebody who does not
// accept one stops the import. Every repair is listed, without the cap the
// other checks put on their samples.
func checkHostNamesRepaired(db *sql.DB, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleHostNamesRepaired,
		Description: "Host names staged under another name than the deposit gives them, because the deposit's had an invisible character in it",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
	}
	var has int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, stagedHostNameRepairsTable).Scan(&has); err != nil {
		return check, fmt.Errorf("look for the host name repairs: %w", err)
	}
	if has == 0 {
		check.Message = "No host name was changed: this staging database was built before host names were repaired"
		return check, nil
	}
	rows, err := db.Query(`SELECT old_name, new_name, removed, links, domains, merged, hosts_dropped FROM ` + stagedHostNameRepairsTable + ` ORDER BY domains DESC, old_name`)
	if err != nil {
		return check, fmt.Errorf("read the host name repairs: %w", err)
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	var n, links, merged, hostsDropped int64
	for rows.Next() {
		var r hostNameRepair
		var removed string
		if err := rows.Scan(&r.Old, &r.New, &removed, &r.Links, &r.Domains, &r.Merged, &r.HostsDropped); err != nil {
			return check, fmt.Errorf("read the host name repairs: %w", err)
		}
		n++
		links += r.Links
		if r.Merged {
			merged++
		}
		hostsDropped += r.HostsDropped
		// Every repair is listed, however many: this list is what is being
		// accepted, not a sample of it.
		items = append(items, map[string]any{
			"nameInDeposit": r.Old, "stagedAs": r.New, "invisibleCharacters": strings.Fields(removed),
			"links": r.Links, "domains": r.Domains, "mergedIntoExistingHost": r.Merged,
		})
	}
	if err := rows.Err(); err != nil {
		return check, fmt.Errorf("read the host name repairs: %w", err)
	}
	summary["host_names_repaired"] = n
	if n == 0 {
		check.Message = "No host name needed repair"
		return check, nil
	}
	summary["host_names_repaired_links"] = links
	summary[summaryHostsMergedByRepair] = hostsDropped
	check.Passed = false
	check.AffectedCount = int(n)
	check.Detail = map[string]int64{
		"names": n, "links": links, "merged_into_an_existing_host": merged,
	}
	check.Message = fmt.Sprintf("%d host name(s) in the deposit had an invisible character in them and are staged without it: %d link(s) now end at the repaired name. As the deposit has them these names are not valid and resolve to nothing, and the import would have left the hosts and their links out. Check that each repaired name is the nameserver that was meant; stop the import if one is not", n, links)
	if merged > 0 {
		check.Message += fmt.Sprintf(". For %d of them the deposit also holds a host under the repaired name: the links were moved to it", merged)
	}
	check.SampledItems = items
	return check, nil
}

// checkHostNamesRefused lists the staged host names the import will refuse.
//
// The importer builds every host name with entities.NewDomainName and skips
// the host when that fails, with every link that ends at it: the domain is
// imported with fewer nameservers than the deposit gives it. Before this
// check the first sign was the verification after the ingest, which only
// said how many hosts were short.
//
// A name that is refused only for an invisible character in it (a zero-width
// space pasted with the name, say) is listed with the name it would be
// without it. That is a proposal to a person, and nothing is renamed here.
//
// The finding is one to acknowledge: the import can go on, as a decision
// somebody makes knowing which domains lose a nameserver.
func checkHostNamesRefused(db *sql.DB, summary map[string]int64) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleHostNamesRefused,
		Description: "Every staged host has a name the import accepts",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
	}
	rows, err := db.Query(`SELECT name, COUNT(DISTINCT TRIM(clid)) FROM hosts WHERE name IS NOT NULL GROUP BY name ORDER BY name`)
	if err != nil {
		return check, fmt.Errorf("read staged host names: %w", err)
	}
	type refused struct {
		name      string
		reason    string
		hosts     int64
		domains   int64
		suggested string
		removed   []string
	}
	var found []refused
	var names int64
	for rows.Next() {
		var name string
		var hosts int64
		if err := rows.Scan(&name, &hosts); err != nil {
			rows.Close()
			return check, fmt.Errorf("read staged host names: %w", err)
		}
		names++
		dn, err := entities.NewDomainName(name)
		if err == nil && dn != nil {
			continue
		}
		r := refused{name: name, hosts: hosts, reason: "not a valid name"}
		if err != nil {
			r.reason = err.Error()
		}
		if clean, removed, ok := entities.NameWithoutInvisibleCharacters(name); ok {
			r.suggested = clean
			r.removed = codePoints(removed)
		}
		found = append(found, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return check, fmt.Errorf("read staged host names: %w", err)
	}
	rows.Close()

	summary["host_names_refused"] = int64(len(found))
	if len(found) == 0 {
		check.Message = fmt.Sprintf("All %d staged host name(s) are names the import accepts", names)
		return check, nil
	}

	var hosts, links, repairable int64
	domainsLosing := map[string]struct{}{}
	for i := range found {
		r := &found[i]
		hosts += r.hosts
		if r.suggested != "" {
			repairable++
		}
		dRows, err := db.Query(`SELECT DISTINCT domain_name FROM domain_nameservers WHERE nameserver = ?`, r.name)
		if err != nil {
			return check, fmt.Errorf("read the domains of host %q: %w", r.name, err)
		}
		for dRows.Next() {
			var d sql.NullString
			if err := dRows.Scan(&d); err != nil {
				dRows.Close()
				return check, fmt.Errorf("read the domains of host %q: %w", r.name, err)
			}
			r.domains++
			domainsLosing[d.String] = struct{}{}
		}
		if err := dRows.Err(); err != nil {
			dRows.Close()
			return check, fmt.Errorf("read the domains of host %q: %w", r.name, err)
		}
		dRows.Close()
		links += r.domains
	}
	// The names that cost the most domains a nameserver come first.
	sort.SliceStable(found, func(i, j int) bool { return found[i].domains > found[j].domains })

	summary["host_names_refused_hosts"] = hosts
	summary["host_names_refused_links"] = links
	check.Passed = false
	check.AffectedCount = len(found)
	check.Detail = map[string]int64{
		"names":                          int64(len(found)),
		"hosts":                          hosts,
		"links":                          links,
		"domains_losing_a_nameserver":    int64(len(domainsLosing)),
		"names_with_invisible_character": repairable,
	}
	msg := fmt.Sprintf("%d staged host name(s) are not valid names and will not be imported: %d host(s) and %d link(s), so %d domain(s) are imported with fewer nameservers than the deposit gives them", len(found), hosts, links, len(domainsLosing))
	switch {
	case repairable == int64(len(found)):
		msg += ". Each is refused for an invisible character in it and is listed with the name it would be without it. Nothing is renamed: these names resolve to nothing as they are, so the nameservers were not working at the registry the deposit comes from either"
	case repairable > 0:
		msg += fmt.Sprintf(". %d of them are refused for an invisible character in them and are listed with the name they would be without it. Nothing is renamed", repairable)
	}
	check.Message = msg
	items := make([]map[string]any, 0, len(found))
	for _, r := range found {
		if len(items) == dataqa.MaxSampledItems {
			break
		}
		item := map[string]any{"name": r.name, "reason": r.reason, "hosts": r.hosts, "domains": r.domains}
		if r.suggested != "" {
			item["withoutInvisibleCharacters"] = r.suggested
			item["invisibleCharacters"] = r.removed
		}
		items = append(items, item)
	}
	check.SampledItems = items
	return check, nil
}
