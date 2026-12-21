package postgres

import (
	"context"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// unusedRegistrars is the condition both prune statements share, on
// registrars r. The NOT EXISTS list is every table that makes a registrar
// one somebody uses; a registrar named in any of them is never pruned.
// Its one parameter, given twice, is the provisioned connection state.
const unusedRegistrars = `
	r.gur_id > 0 AND r.gur_id NOT BETWEEN 9995 AND 9999
	AND COALESCE(r.connection, ?) = ?
	AND NOT EXISTS (SELECT 1 FROM domains x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM contacts x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM hosts x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM epp_logins x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM epp_certificate_pins x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM epp_allowed_networks x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM epp_policy_assignments x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM accreditations x WHERE x.registrar_cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM registrar_family_members x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM poll_messages x WHERE x.cl_id = r.cl_id)
	AND NOT EXISTS (SELECT 1 FROM registrar_termination_cases x WHERE x.cl_id = r.cl_id)`

const (
	listUnusedRegistrars   = `SELECT r.cl_id FROM registrars r WHERE` + unusedRegistrars + ` ORDER BY r.cl_id`
	deleteUnusedRegistrars = `DELETE FROM registrars r WHERE` + unusedRegistrars + ` RETURNING r.cl_id`
)

// PruneUnusedRegistrars finds the registrars the old first sync created
// that nothing uses (ADR 0028, consequences), and deletes them when apply
// is set. It returns their ClIDs either way, so a run without apply is the
// dry run of the same condition.
//
// A registrar is unused when it came from the IANA list (it has an IANA
// ID), is not one of the reserved accounts, is still provisioned, and no
// domain, contact, host, EPP credential or policy, accreditation, family,
// poll message or termination case names it. A registrar made by hand, one
// that is onboarding or connected, and one that holds anything are kept.
// The delete is one statement: if anything this list does not know still
// refers to one of them, nothing is deleted.
func PruneUnusedRegistrars(ctx context.Context, db *gorm.DB, apply bool) ([]string, error) {
	provisioned := entities.RegistrarConnectionProvisioned.String()
	statement := listUnusedRegistrars
	if apply {
		statement = deleteUnusedRegistrars
	}
	clids := []string{}
	err := db.WithContext(ctx).Raw(statement, provisioned, provisioned).Scan(&clids).Error
	return clids, err
}
