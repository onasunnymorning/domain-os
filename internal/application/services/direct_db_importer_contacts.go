package services

import (
	"database/sql"
	"fmt"
	"log"
	"strings"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// StagedContactPostalInfoTable is the staging table that holds the deposit's
// contact postal info, one row per <postalInfo> element (a contact has an int
// form, a loc form or both). StagedContactStatusesTable holds the contacts'
// statuses, one row each. ImportContacts reads both a batch of contacts at a
// time.
const (
	StagedContactPostalInfoTable = "contact_postal_info"
	StagedContactStatusesTable   = "contact_statuses"
)

// contactPostalInfoColumns and contactStatusColumns are the columns of the
// contacts table that a re-import replaces with the deposit's postal info and
// statuses. They are replaced only when the staging database has the table
// they come from: see ImportContacts.
var (
	contactPostalInfoColumns = []string{
		"name_int", "org_int", "street1_int", "street2_int", "street3_int", "city_int", "sp_int", "pc_int", "cc_int",
		"name_loc", "org_loc", "street1_loc", "street2_loc", "street3_loc", "city_loc", "sp_loc", "pc_loc", "cc_loc",
	}
	contactStatusColumns = []string{
		"ok", "linked", "pending_create", "pending_update", "pending_transfer", "pending_delete",
		"client_delete_prohibited", "client_update_prohibited", "client_transfer_prohibited",
		"server_delete_prohibited", "server_update_prohibited", "server_transfer_prohibited",
	}
)

// contactUpsertSet is the SET clause of the contacts upsert: the columns an
// import always replaces, and the postal info and status columns when the
// staging database holds them.
func contactUpsertSet(postalStaged, statusesStaged bool) string {
	cols := []string{"voice", "fax", "email", "cl_id", "cr_rr", "up_rr", "updated_at"}
	if postalStaged {
		cols = append(cols, contactPostalInfoColumns...)
	}
	if statusesStaged {
		cols = append(cols, contactStatusColumns...)
	}
	set := make([]string, len(cols))
	for i, c := range cols {
		set[i] = c + " = EXCLUDED." + c
	}
	return strings.Join(set, ", ")
}

// readStagedContactPostalInfo returns the staged postal info of the contacts
// with IDs first to last: the int form at index 0 and the loc form at index 1,
// as entities.Contact holds them. A row becomes postal info the way it does on
// the other import path (entities.RDEContactPostalInfo.ToEntity), so both
// paths store a deposit the same. A row that does not make valid postal info,
// or is a second one of its type for its contact, is skipped and returned for
// the report rather than failing the batch; the contact is imported without
// it. The reason names the row's type and what is wrong with it, never the
// name or address, which the report has no need to hold.
func readStagedContactPostalInfo(sqliteDB *sql.DB, first, last string) (out map[string][2]*entities.ContactPostalInfo, skipped, blank []SkippedItem, err error) {
	rows, err := sqliteDB.Query(`SELECT contact_id, type, name, org, street1, street2, street3, city, state_province, postal_code, country_code FROM `+StagedContactPostalInfoTable+` WHERE contact_id >= ? AND contact_id <= ? ORDER BY contact_id, id`, first, last)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("IngestContacts: read staged postal info: %w", err)
	}
	defer rows.Close()

	out = make(map[string][2]*entities.ContactPostalInfo)
	skip := func(contactID, postalType string, err error) {
		msg := fmt.Sprintf("postal info of type %q: %v", postalType, err)
		log.Printf("SKIP CONTACT POSTAL INFO: %s - %s", contactID, msg)
		skipped = append(skipped, SkippedItem{Name: contactID, Reason: msg})
	}
	for rows.Next() {
		var id, typ, name, org, street1, street2, street3, city, sp, pc, cc sql.NullString
		if err := rows.Scan(&id, &typ, &name, &org, &street1, &street2, &street3, &city, &sp, &pc, &cc); err != nil {
			return nil, nil, nil, fmt.Errorf("IngestContacts: scan staged postal info: %w", err)
		}
		staged := entities.RDEContactPostalInfo{
			Type: typ.String,
			Name: name.String,
			Org:  org.String,
			Address: entities.RDEAddress{
				Street:        []string{street1.String, street2.String, street3.String},
				City:          city.String,
				StateProvince: sp.String,
				PostalCode:    pc.String,
				CountryCode:   cc.String,
			},
		}
		// A required field the deposit left blank stays blank: nothing is
		// made up for it, and the rest of the form is kept.
		pi, missing, err := staged.ToDepositEntity()
		if err != nil {
			skip(id.String, typ.String, err)
			continue
		}
		// An int form goes first and a loc form second, one of each at most,
		// as Contact.AddPostalInfo has it; that rule refuses a form with a
		// blank field, so the slot is chosen here. ToDepositEntity makes an
		// int form that is not ASCII a loc one, so the type that is taken can
		// differ from the row's.
		slot := 0
		if pi.Type == entities.PostalInfoEnumTypeLOC {
			slot = 1
		}
		forms := out[id.String]
		if forms[slot] != nil {
			skip(id.String, typ.String, fmt.Errorf("%w: the contact already has postal info of type %q", entities.ErrPostalInfoTypeExistsAlready, pi.Type))
			continue
		}
		forms[slot] = pi
		out[id.String] = forms
		if len(missing) > 0 {
			blank = append(blank, SkippedItem{Name: id.String, Reason: fmt.Sprintf("postal info of type %q has no %s in the deposit: imported with it blank", pi.Type, strings.Join(missing, ", "))})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("IngestContacts: read staged postal info: %w", err)
	}
	return out, skipped, blank, nil
}

// readStagedContactStatuses returns the staged statuses of the contacts with
// IDs first to last. A status that is not one of RFC 5733's is skipped and
// returned for the report; the contact keeps its others. A contact with no
// row is absent from the map.
func readStagedContactStatuses(sqliteDB *sql.DB, first, last string) (map[string]entities.ContactStatus, []SkippedItem, error) {
	rows, err := sqliteDB.Query(`SELECT contact_id, status FROM `+StagedContactStatusesTable+` WHERE contact_id >= ? AND contact_id <= ?`, first, last)
	if err != nil {
		return nil, nil, fmt.Errorf("IngestContacts: read staged contact statuses: %w", err)
	}
	defer rows.Close()

	named := make(map[string][]entities.RDEContactStatus)
	var skipped []SkippedItem
	for rows.Next() {
		var id, status sql.NullString
		if err := rows.Scan(&id, &status); err != nil {
			return nil, nil, fmt.Errorf("IngestContacts: scan staged contact status: %w", err)
		}
		one := []entities.RDEContactStatus{{S: strings.TrimSpace(status.String)}}
		if _, err := entities.GetContactStatusFromRDEContactStatus(one); err != nil {
			msg := fmt.Sprintf("status %q: %v", status.String, err)
			log.Printf("SKIP CONTACT STATUS: %s - %s", id.String, msg)
			skipped = append(skipped, SkippedItem{Name: id.String, Reason: msg})
			continue
		}
		named[id.String] = append(named[id.String], one[0])
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("IngestContacts: read staged contact statuses: %w", err)
	}

	out := make(map[string]entities.ContactStatus, len(named))
	for id, statuses := range named {
		cs, err := entities.GetContactStatusFromRDEContactStatus(statuses)
		if err != nil { // each was accepted alone
			return nil, nil, fmt.Errorf("IngestContacts: statuses of contact %s: %w", id, err)
		}
		out[id] = cs
	}
	return out, skipped, nil
}

// applyDepositContactStatus gives c the statuses the deposit holds for it,
// and reports what it leaves out.
//
// pendingTransfer is not imported. A transfer in progress is a request that
// somebody still has to answer, and this registry has no contact transfers:
// nothing here could approve, reject or cancel one, so the contact would stay
// pendingTransfer for good. It is imported without the status, as a domain is
// when the deposit has no importable transfer for it, and listed in
// report.DroppedContactPendingTransfers; the gaining registrar has to ask
// again once contacts can be transferred. The other pending statuses are
// imported as they are.
//
// A contact with no prohibition and nothing pending is ok (RFC 5733, section
// 2.2), whether or not the deposit says so; ok beside one of those is dropped
// and listed in report.SkippedContactStatuses.
func applyDepositContactStatus(c *entities.Contact, status entities.ContactStatus, report *RunReport) {
	if status.PendingTransfer {
		status.PendingTransfer = false
		report.DroppedContactPendingTransfers = append(report.DroppedContactPendingTransfers, SkippedItem{
			Name:   c.ID.String(),
			Reason: "the deposit has the contact in transfer, and this registry has no contact transfers: imported without pendingTransfer",
		})
	}
	c.Status = status
	c.SetOKStatusIfNeeded()
	if c.Status.IsValidContactStatus() {
		return
	}
	c.UnSetOKStatusIfNeeded()
	report.SkippedContactStatuses = append(report.SkippedContactStatuses, SkippedItem{
		Name:   c.ID.String(),
		Reason: fmt.Sprintf("status %q: %v: the deposit also gives a prohibition or a pending status", entities.ContactStatusOK, entities.ErrInvalidContactStatusCombination),
	})
}
