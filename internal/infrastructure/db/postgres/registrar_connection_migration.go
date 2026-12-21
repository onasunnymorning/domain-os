package postgres

import (
	"fmt"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// migrateRegistrarConnection gives the registrars that predate the
// connection state (ADR 0028) one. A registrar that holds an EPP login was
// transacting, or was set up to, and becomes connected; any other becomes
// provisioned, which is what the old first sync made of every registrar on
// the IANA list.
//
// A row is one to migrate while its state is unset: NULL, as AutoMigrate
// adds the column, or empty. Every write since carries a state, so a rerun
// reads nothing and never connects a registrar an operator left
// provisioned.
func migrateRegistrarConnection(db *gorm.DB) error {
	m := db.Migrator()
	if !m.HasTable("registrars") || !m.HasColumn(&Registrar{}, "connection") {
		return nil
	}
	unset := "(connection IS NULL OR connection = '')"
	if m.HasTable("epp_logins") {
		err := db.Exec(`UPDATE registrars SET connection = ?
			WHERE `+unset+` AND EXISTS (SELECT 1 FROM epp_logins WHERE epp_logins.cl_id = registrars.cl_id)`,
			entities.RegistrarConnectionConnected.String()).Error
		if err != nil {
			return fmt.Errorf("registrar connection migration: %w", err)
		}
	}
	err := db.Exec(`UPDATE registrars SET connection = ? WHERE `+unset, entities.RegistrarConnectionProvisioned.String()).Error
	if err != nil {
		return fmt.Errorf("registrar connection migration: %w", err)
	}
	return nil
}
