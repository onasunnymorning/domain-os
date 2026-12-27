package activities

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/domain/entities"
)

// stagedContactRefilingsTable records what ResolveRegistrars did with the
// contacts of a registrar it could not map: one row a contact, filed under
// another registrar of the deposit or left out. It is written to the base
// database and copied to the staged one, where QA reads it.
const stagedContactRefilingsTable = "staged_contact_refilings"

// qaRuleContactsRefiled is the gate's finding that contacts were filed under
// another registrar than the deposit gives them.
const qaRuleContactsRefiled = "contacts_refiled_to_sponsor"

const (
	contactRefiled = "refiled"
	contactRemoved = "removed"
)

// RefiledRegistrar is a registrar of the deposit that could not be mapped and
// sponsors no domain, with what became of its contacts.
type RefiledRegistrar struct {
	EscrowID string `json:"escrowId"`
	Name     string `json:"name"`
	// ContactsRefiled were filed under the sponsor of the domains they are
	// the registrant of.
	ContactsRefiled int `json:"contactsRefiled"`
	// ContactsRemoved are named by no domain and are not staged.
	ContactsRemoved int `json:"contactsRemoved"`
	// ContactsLeft are the registrant of domains of more than one registrar:
	// the deposit does not say where they belong, and the registrar stays
	// unmapped for somebody to decide.
	ContactsLeft int `json:"contactsLeft"`
}

// ensureContactRefilingsTable creates the table in a base database that has
// none.
func ensureContactRefilingsTable(ctx context.Context, db sqliteRunner) error {
	// #nosec G202 -- the table name is a compile-time constant
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+stagedContactRefilingsTable+` (
		contact_id TEXT PRIMARY KEY,
		from_escrow_id TEXT NOT NULL,
		from_name TEXT,
		to_escrow_id TEXT,
		domains INTEGER NOT NULL DEFAULT 0,
		action TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create %s: %w", stagedContactRefilingsTable, err)
	}
	return nil
}

// refilesContacts says whether an unmapped registrar is one whose contacts
// the import settles by itself: it sponsors no domain and is not about to
// (it requested no transfer that is still pending), so nothing of it is left
// once its contacts are placed. Its hosts need nothing: hosts are made per
// registrar when the staged database is built (conformStagedHosts), and
// those of a registrar with no domain are not staged.
//
// Two kinds are left for a person, and so for the override step:
//
//   - a registrar somebody gave an override for that was refused
//     (overrideRefused): they said where it belongs, and the import does not
//     put it elsewhere because the answer could not be used;
//   - an account of the registry operator acting as registrar
//     (entities.TLDScopedReservedGurIDs), which resolveOperatorAccount leaves
//     to be mapped by hand when the TLD has no such account.
func refilesContacts(u UnmappedRegistrar, overrideRefused bool) bool {
	if overrideRefused {
		return false
	}
	if _, operator := entities.TLDScopedReservedGurIDs[u.GurID]; operator {
		return false
	}
	return u.DomainCount == 0 && u.PendingTransfers == 0 && u.ContactCount > 0
}

// contactsToRefile picks, from the registrars left unmapped, those whose
// contacts the import places by itself. rejected are the overrides that were
// given and refused in this run, which name a registrar as the deposit does.
func contactsToRefile(unmapped []UnmappedRegistrar, rejected []RejectedOverride) []UnmappedRegistrar {
	refused := map[string]bool{}
	for _, r := range rejected {
		refused[strings.TrimSpace(r.Key)] = true
	}
	var out []UnmappedRegistrar
	for _, u := range unmapped {
		if refilesContacts(u, refused[strings.TrimSpace(u.Name)]) {
			out = append(out, u)
		}
	}
	return out
}

// refileContactsOfUnmappedRegistrars places the contacts of the registrars in
// candidates, in the base database:
//
//   - a contact that is the registrant of domains of one registrar is filed
//     under that registrar, which is where a registrar's own domains expect
//     to find it;
//   - a contact no domain names is deleted, as CleanOrphanedContacts does
//     for a registrar that holds nothing but contacts;
//   - a contact that is the registrant of domains of more than one registrar
//     is left as it is: the deposit has no single answer.
//
// Every contact filed or deleted is recorded in stagedContactRefilingsTable,
// and QA reports the filings as a finding to acknowledge
// (checkContactsRefiled). The caller deletes the rows of the deleted
// contacts (deleteRowsOfMissingContacts).
//
// It returns one entry a candidate that had contacts, in the order given.
func refileContactsOfUnmappedRegistrars(ctx context.Context, db *sql.DB, candidates []UnmappedRegistrar) ([]RefiledRegistrar, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	// The TEMP table belongs to one connection, which the transaction holds.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("refile contacts: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit

	if err := ensureContactRefilingsTable(ctx, tx); err != nil {
		return nil, err
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(candidates)), ",")
	ids := make([]any, len(candidates))
	for i, c := range candidates {
		ids[i] = c.EscrowID
	}

	// Who sponsors the domains each of these contacts is the registrant of,
	// in one pass over the domains.
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS temp._registrant_sponsors`,
		`CREATE TEMP TABLE _registrant_sponsors (contact_id TEXT PRIMARY KEY, sponsors INTEGER NOT NULL, sponsor TEXT NOT NULL, domains INTEGER NOT NULL)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("refile contacts: %w", err)
		}
	}
	// #nosec G202 -- the concatenated text is a run of "?" placeholders built in this function; every value is bound as a parameter
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO _registrant_sponsors (contact_id, sponsors, sponsor, domains)
		SELECT d.registrant, COUNT(DISTINCT TRIM(COALESCE(d.clID, ''))), MIN(TRIM(COALESCE(d.clID, ''))), COUNT(*)
		FROM domains d
		WHERE d.registrant IN (SELECT id FROM contacts WHERE clID IN (`+placeholders+`))
		GROUP BY d.registrant`, ids...); err != nil {
		return nil, fmt.Errorf("refile contacts: find the sponsors of their domains: %w", err)
	}

	// #nosec G202 -- the table name is a compile-time constant
	record := `INSERT OR REPLACE INTO ` + stagedContactRefilingsTable + ` (contact_id, from_escrow_id, from_name, to_escrow_id, domains, action) `
	const oneSponsor = `SELECT contact_id FROM _registrant_sponsors WHERE sponsors = 1 AND sponsor <> ''`
	const anyDomain = `SELECT contact_id FROM _registrant_sponsors`

	var out []RefiledRegistrar
	for _, c := range candidates {
		res := RefiledRegistrar{EscrowID: c.EscrowID, Name: c.Name}

		if _, err := tx.ExecContext(ctx, record+`
			SELECT c.id, ?, ?, s.sponsor, s.domains, ?
			FROM contacts c JOIN _registrant_sponsors s ON s.contact_id = c.id
			WHERE c.clID = ? AND s.sponsors = 1 AND s.sponsor <> ''`,
			c.EscrowID, c.Name, contactRefiled, c.EscrowID); err != nil {
			return nil, fmt.Errorf("refile contacts of %s: record: %w", c.EscrowID, err)
		}
		moved, err := tx.ExecContext(ctx, `
			UPDATE contacts SET clID = (SELECT s.sponsor FROM _registrant_sponsors s WHERE s.contact_id = contacts.id)
			WHERE clID = ? AND id IN (`+oneSponsor+`)`, c.EscrowID)
		if err != nil {
			return nil, fmt.Errorf("refile contacts of %s: %w", c.EscrowID, err)
		}
		n, _ := moved.RowsAffected() // SQLite always reports it
		res.ContactsRefiled = int(n)

		if _, err := tx.ExecContext(ctx, record+`
			SELECT c.id, ?, ?, NULL, 0, ?
			FROM contacts c
			WHERE c.clID = ? AND c.id NOT IN (`+anyDomain+`)`,
			c.EscrowID, c.Name, contactRemoved, c.EscrowID); err != nil {
			return nil, fmt.Errorf("remove unused contacts of %s: record: %w", c.EscrowID, err)
		}
		removed, err := tx.ExecContext(ctx, `DELETE FROM contacts WHERE clID = ? AND id NOT IN (`+anyDomain+`)`, c.EscrowID)
		if err != nil {
			return nil, fmt.Errorf("remove unused contacts of %s: %w", c.EscrowID, err)
		}
		n, _ = removed.RowsAffected()
		res.ContactsRemoved = int(n)

		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM contacts WHERE clID = ?`, c.EscrowID).Scan(&res.ContactsLeft); err != nil {
			return nil, fmt.Errorf("count the contacts left with %s: %w", c.EscrowID, err)
		}
		if res.ContactsRefiled > 0 || res.ContactsRemoved > 0 || res.ContactsLeft > 0 {
			out = append(out, res)
		}
	}

	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp._registrant_sponsors`); err != nil {
		return nil, fmt.Errorf("refile contacts: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("refile contacts: %w", err)
	}
	return out, nil
}

// settleUnmappedRegistrars takes out of unmapped the registrars whose
// contacts were all placed, and gives the others the number of contacts they
// still hold.
func settleUnmappedRegistrars(unmapped []UnmappedRegistrar, refiled []RefiledRegistrar) []UnmappedRegistrar {
	left := map[string]int{}
	for _, r := range refiled {
		left[r.EscrowID] = r.ContactsLeft
	}
	out := make([]UnmappedRegistrar, 0, len(unmapped))
	for _, u := range unmapped {
		n, placed := left[u.EscrowID]
		if !placed {
			out = append(out, u)
			continue
		}
		if n == 0 {
			continue
		}
		u.ContactCount = n
		out = append(out, u)
	}
	return out
}

// checkContactsRefiled reports the contacts the import filed under another
// registrar than the deposit gives them (refileContactsOfUnmappedRegistrars),
// each with the registrar it is filed under as the staged database has it.
// It also returns how many contacts were left out with them, which the
// header check counts as accounted for.
//
// Filing a contact under another registrar is a decision about somebody's
// data that the import made by itself, so the finding is one to acknowledge:
// it leaves the gate open and the import waits for somebody to accept it.
// Contacts that were only left out need no acceptance, as with those
// CleanOrphanedContacts deletes. A staged database built before the import
// refiled contacts has no table and none refiled.
func checkContactsRefiled(db *sql.DB) (check QACheck, removed int64, err error) {
	check = QACheck{
		Rule:        qaRuleContactsRefiled,
		Description: "Contacts of a registrar the import could not map are filed under the registrar that sponsors the domains they are the registrant of",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
		Message:     "No contact was filed under another registrar than the deposit gives it",
	}
	staged, err := stagedHasTable(db, stagedContactRefilingsTable)
	if err != nil {
		return check, 0, fmt.Errorf("look for refiled contacts: %w", err)
	}
	if !staged {
		return check, 0, nil
	}
	// #nosec G202 -- the table name is a compile-time constant
	rows, err := db.Query(`
		SELECT r.contact_id, r.from_escrow_id, COALESCE(r.from_name, ''), r.action, r.domains, COALESCE(c.clID, '')
		FROM ` + stagedContactRefilingsTable + ` r LEFT JOIN contacts c ON c.id = r.contact_id
		ORDER BY r.from_escrow_id, r.contact_id`)
	if err != nil {
		return check, 0, fmt.Errorf("read refiled contacts: %w", err)
	}
	defer rows.Close()

	var items []map[string]any
	registrars := map[string]bool{}
	var refiled int64
	for rows.Next() {
		var contact, from, fromName, action, filedUnder string
		var domains int
		if err := rows.Scan(&contact, &from, &fromName, &action, &domains, &filedUnder); err != nil {
			return check, 0, fmt.Errorf("read refiled contacts: %w", err)
		}
		if action != contactRefiled {
			removed++
			continue
		}
		refiled++
		registrars[from] = true
		items = append(items, map[string]any{
			"registrarInDeposit": from, "registrarName": fromName,
			"contact": contact, "filedUnder": filedUnder, "domains": domains,
		})
	}
	if err := rows.Err(); err != nil {
		return check, 0, fmt.Errorf("read refiled contacts: %w", err)
	}

	check.Detail = map[string]int64{
		"registrars":       int64(len(registrars)),
		"contacts_refiled": refiled,
		"contacts_removed": removed,
	}
	if refiled == 0 {
		if removed > 0 {
			check.Message += fmt.Sprintf(". %d contact(s) of registrars the import could not map, which no domain names, are left out", removed)
		}
		return check, removed, nil
	}
	check.Passed = false
	check.AffectedCount = int(refiled)
	msg := fmt.Sprintf("%d contact(s) of %d registrar(s) that the import could not map and that sponsor no domain are filed under the registrar that sponsors the domain(s) they are the registrant of", refiled, len(registrars))
	if removed > 0 {
		msg += fmt.Sprintf(". %d more of their contacts, which no domain names, are left out", removed)
	}
	msg += ". To file them under another registrar, decline, run the import again and map the deposit's registrar with registrarOverrides"
	check.Message = msg
	// Every contact is listed, however many: this list is what is being
	// accepted, not a sample of it.
	check.SampledItems = items
	return check, removed, nil
}
