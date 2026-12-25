package activities

import (
	"database/sql"
	"fmt"
	"sort"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

const qaRuleHostNamesRefused = "host_names_refused"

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
			for _, c := range removed {
				r.removed = append(r.removed, fmt.Sprintf("U+%04X", c))
			}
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
