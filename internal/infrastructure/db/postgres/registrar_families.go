package postgres

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarFamilyRecord is the GORM model for registrar_families.
type RegistrarFamilyRecord struct {
	Name        string `gorm:"primaryKey;size:32"`
	DisplayName string `gorm:"size:64"`
	Description string
	// EPPPolicy is NULL for a family that only groups; a policy assigned
	// cannot be deleted.
	EPPPolicy *string `gorm:"column:epp_policy;size:32;index"`
	// EPPPolicyMigrated is true for every family this release wrote. False
	// marks one a release before ADR 0025 wrote, whose policy is still in
	// the legacy policy column (migrateRegistrarFamilyEPPPolicy).
	EPPPolicyMigrated bool      `gorm:"column:epp_policy_migrated;not null;default:false"`
	UpdatedAt         time.Time `gorm:"not null;autoUpdateTime:false"`
	UpdatedBy         string
}

// TableName pins the table name.
func (RegistrarFamilyRecord) TableName() string { return "registrar_families" }

// RegistrarFamilyMemberRecord makes a registrar a member of a family. The
// registrar is the key, so it is in at most one. Deleting the registrar or
// the family deletes it.
type RegistrarFamilyMemberRecord struct {
	ClID   string `gorm:"primaryKey"`
	Family string `gorm:"not null;size:32;index"`
}

// TableName pins the table name.
func (RegistrarFamilyMemberRecord) TableName() string { return "registrar_family_members" }

// ListFamilies implements repositories.RegistrarFamilyRepository.
func (r *EPPPolicyRepository) ListFamilies(ctx context.Context) ([]*entities.RegistrarFamily, error) {
	return listFamilies(r.db.WithContext(ctx), "")
}

func listFamilies(db *gorm.DB, name string) ([]*entities.RegistrarFamily, error) {
	q := db.Order("name")
	if name != "" {
		q = q.Where("name = ?", name)
	}
	var recs []RegistrarFamilyRecord
	if err := q.Find(&recs).Error; err != nil {
		return nil, err
	}
	mq := db.Order("cl_id")
	if name != "" {
		mq = mq.Where("family = ?", name)
	}
	var members []RegistrarFamilyMemberRecord
	if err := mq.Find(&members).Error; err != nil {
		return nil, err
	}
	byFamily := map[string][]entities.ClIDType{}
	for _, m := range members {
		byFamily[m.Family] = append(byFamily[m.Family], entities.ClIDType(m.ClID))
	}
	legacy, err := legacyFamilyPolicies(db, recs)
	if err != nil {
		return nil, err
	}
	out := make([]*entities.RegistrarFamily, len(recs))
	for i, f := range recs {
		out[i] = &entities.RegistrarFamily{
			Name: f.Name, DisplayName: f.DisplayName, Description: f.Description, Members: byFamily[f.Name],
			UpdatedAt: f.UpdatedAt.UTC(), UpdatedBy: f.UpdatedBy,
		}
		if f.EPPPolicy != nil {
			out[i].EPPPolicy = *f.EPPPolicy
		}
		if policy, unmigrated := legacy[f.Name]; unmigrated {
			out[i].EPPPolicy = policy
		}
		if out[i].Members == nil {
			out[i].Members = []entities.ClIDType{}
		}
	}
	return out, nil
}

// hasLegacyFamilyPolicyColumn reports whether registrar_families still has
// the policy column of the releases before ADR 0025: true on a database one
// of them made, until the column is dropped.
func hasLegacyFamilyPolicyColumn(db *gorm.DB) bool {
	return db.Migrator().HasColumn("registrar_families", "policy")
}

// legacyFamilyPolicies returns the EPP policy of each family in recs that a
// release before ADR 0025 wrote and migrateRegistrarFamilyEPPPolicy has not
// seen yet (epp_policy_migrated is false): one made during a rolling
// deploy, after the migration ran. Its policy is still what that release
// meant by its policy column, "default" for NULL, and it is read as such, so
// the family is limited, and guarded, as the release that made it intended,
// until the next start migrates it or a write of this release replaces it.
// With no such family, which is always once the old release is gone, it
// reads nothing.
func legacyFamilyPolicies(db *gorm.DB, recs []RegistrarFamilyRecord) (map[string]string, error) {
	var names []string
	for _, f := range recs {
		if !f.EPPPolicyMigrated {
			names = append(names, f.Name)
		}
	}
	if len(names) == 0 || !hasLegacyFamilyPolicyColumn(db) {
		return nil, nil
	}
	var rows []struct {
		Name   string
		Policy *string
	}
	if err := db.Raw("SELECT name, policy FROM registrar_families WHERE name IN ? AND epp_policy_migrated = false", names).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Name] = entities.EPPPolicyDefault
		if row.Policy != nil {
			out[row.Name] = *row.Policy
		}
	}
	return out, nil
}

// familyIn reads a family in tx, or nil if there is none.
func familyIn(tx *gorm.DB, name string) (*entities.RegistrarFamily, error) {
	fs, err := listFamilies(tx, name)
	if err != nil || len(fs) == 0 {
		return nil, err
	}
	return fs[0], nil
}

// GetFamily implements repositories.RegistrarFamilyRepository.
func (r *EPPPolicyRepository) GetFamily(ctx context.Context, name string) (*entities.RegistrarFamily, error) {
	f, err := familyIn(r.db.WithContext(ctx), name)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyNotFound, name)
	}
	return f, nil
}

// GetFamilyOf implements repositories.RegistrarFamilyRepository.
func (r *EPPPolicyRepository) GetFamilyOf(ctx context.Context, clid entities.ClIDType) (*entities.RegistrarFamily, error) {
	var names []string
	if err := r.db.WithContext(ctx).Model(&RegistrarFamilyMemberRecord{}).Where("cl_id = ?", clid.String()).Pluck("family", &names).Error; err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, nil
	}
	// Nil if the family was deleted between the two reads.
	return familyIn(r.db.WithContext(ctx), names[0])
}

// SaveFamily implements repositories.RegistrarFamilyRepository. Its members
// are replaced; its EPP policy is the stored one.
func (r *EPPPolicyRepository) SaveFamily(ctx context.Context, f *entities.RegistrarFamily, events func(*entities.RegistrarFamily) ([]entities.DomainEvent, error)) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		before, err := familyIn(tx, f.Name)
		if err != nil {
			return err
		}
		rec := &RegistrarFamilyRecord{Name: f.Name, DisplayName: f.DisplayName, Description: f.Description, EPPPolicyMigrated: true, UpdatedAt: f.UpdatedAt, UpdatedBy: f.UpdatedBy}
		f.EPPPolicy = ""
		if before != nil && before.EPPPolicy != "" {
			f.EPPPolicy = before.EPPPolicy
			rec.EPPPolicy = &before.EPPPolicy
		}
		evs, err := events(before)
		if err != nil {
			return err
		}
		members := make([]string, len(f.Members))
		for i, m := range f.Members {
			members[i] = m.String()
		}
		if len(members) > 0 {
			var taken []RegistrarFamilyMemberRecord
			if err := tx.Where("cl_id IN ? AND family <> ?", members, f.Name).Order("cl_id").Find(&taken).Error; err != nil {
				return err
			}
			if len(taken) > 0 {
				return fmt.Errorf("%w: %s is in %s", entities.ErrRegistrarInFamily, taken[0].ClID, taken[0].Family)
			}
		}
		if err := tx.Save(rec).Error; err != nil {
			return err
		}
		if err := tx.Where("family = ?", f.Name).Delete(&RegistrarFamilyMemberRecord{}).Error; err != nil {
			return err
		}
		for _, m := range members {
			err := tx.Create(&RegistrarFamilyMemberRecord{ClID: m, Family: f.Name}).Error
			if isForeignKeyViolation(err) {
				return fmt.Errorf("family member %s: %w", m, entities.ErrRegistrarNotFound)
			}
			if err != nil {
				return err
			}
		}
		return writeEvents(tx, evs)
	})
}

// DeleteFamily implements repositories.RegistrarFamilyRepository.
func (r *EPPPolicyRepository) DeleteFamily(ctx context.Context, name string, events func(*entities.RegistrarFamily) ([]entities.DomainEvent, error)) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		before, err := familyIn(tx, name)
		if err != nil {
			return err
		}
		if before == nil {
			return fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyNotFound, name)
		}
		evs, err := events(before)
		if err != nil {
			return err
		}
		if err := tx.Where("family = ?", name).Delete(&RegistrarFamilyMemberRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("name = ?", name).Delete(&RegistrarFamilyRecord{}).Error; err != nil {
			return err
		}
		return writeEvents(tx, evs)
	})
}

// migrateRegistrarFamilyEPPPolicy brings the families stored before ADR
// 0025 into its model. Until then a family's policy was the policy column,
// NULL for "default", and every family was limited by a policy. A family's
// policy is now epp_policy, and NULL is no policy: the family only groups.
// So that no family loses the limits it has, each is given the policy it
// had, by name: "default" where the column was NULL.
//
// It is additive (ADR 0010): the legacy column stays, for a release before
// this one to run against, and is dropped in a later release. A family is
// migrated once, marked by epp_policy_migrated, which every write of this
// release sets. So a rerun changes nothing, and after a rollback and a
// second deploy only the families the old release made are migrated: one
// whose policy was assigned or removed by this release keeps it.
//
// A family the old release writes after this has run (a rolling deploy) is
// not migrated until the next start. Until then it is read with the policy
// that release gave it (legacyFamilyPolicies), and a write of this release
// to it marks it migrated, so the next run does not undo that write.
//
// The legacy column's foreign key goes, though: its values are no longer
// kept up, and it would refuse the deletion of a policy that only they
// name. So that the old release can put the key back after a rollback, the
// deletion of a policy clears the legacy values that name it (DeletePolicy).
func migrateRegistrarFamilyEPPPolicy(db *gorm.DB) error {
	const table = "registrar_families"
	if !db.Migrator().HasTable(table) || !db.Migrator().HasColumn(table, "policy") {
		return nil // made by this release: every family is written migrated
	}
	err := db.Exec("UPDATE registrar_families SET epp_policy = COALESCE(policy, ?), epp_policy_migrated = true WHERE epp_policy_migrated = false",
		entities.EPPPolicyDefault).Error
	if err != nil {
		return fmt.Errorf("registrar family policy migration: %w", err)
	}
	if db.Dialector.Name() == "postgres" {
		if err := db.Exec("ALTER TABLE registrar_families DROP CONSTRAINT IF EXISTS fk_registrar_families_policy").Error; err != nil {
			return fmt.Errorf("registrar family policy migration: drop the legacy foreign key: %w", err)
		}
	}
	return nil
}
