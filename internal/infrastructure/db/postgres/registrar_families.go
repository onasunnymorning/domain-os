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
	EPPPolicy *string   `gorm:"column:epp_policy;size:32;index"`
	UpdatedAt time.Time `gorm:"not null;autoUpdateTime:false"`
	UpdatedBy string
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
	out := make([]*entities.RegistrarFamily, len(recs))
	for i, f := range recs {
		out[i] = &entities.RegistrarFamily{
			Name: f.Name, DisplayName: f.DisplayName, Description: f.Description, Members: byFamily[f.Name],
			UpdatedAt: f.UpdatedAt.UTC(), UpdatedBy: f.UpdatedBy,
		}
		if f.EPPPolicy != nil {
			out[i].EPPPolicy = *f.EPPPolicy
		}
		if out[i].Members == nil {
			out[i].Members = []entities.ClIDType{}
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

// SaveFamily implements repositories.RegistrarFamilyRepository. Its members
// are replaced; its EPP policy is the stored one.
func (r *EPPPolicyRepository) SaveFamily(ctx context.Context, f *entities.RegistrarFamily, events func(*entities.RegistrarFamily) ([]entities.DomainEvent, error)) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		before, err := familyIn(tx, f.Name)
		if err != nil {
			return err
		}
		rec := &RegistrarFamilyRecord{Name: f.Name, DisplayName: f.DisplayName, Description: f.Description, UpdatedAt: f.UpdatedAt, UpdatedBy: f.UpdatedBy}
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
func (r *EPPPolicyRepository) DeleteFamily(ctx context.Context, name string, events func(*entities.RegistrarFamily) []entities.DomainEvent) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		before, err := familyIn(tx, name)
		if err != nil {
			return err
		}
		if before == nil {
			return fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyNotFound, name)
		}
		if err := tx.Where("family = ?", name).Delete(&RegistrarFamilyMemberRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("name = ?", name).Delete(&RegistrarFamilyRecord{}).Error; err != nil {
			return err
		}
		return writeEvents(tx, events(before))
	})
}

// migrateRegistrarFamilyEPPPolicy brings the families stored before ADR
// 0025 into its model. Until then a family's policy was the policy column,
// NULL for "default", and every family was limited by a policy. A family's
// policy is now epp_policy, and NULL is no policy: the family only groups.
// So that no family loses the limits it has, each is given the policy it
// had, by name: "default" where the column was NULL.
//
// The old column is dropped once copied (with its index and foreign key),
// which is what makes a rerun read nothing.
func migrateRegistrarFamilyEPPPolicy(db *gorm.DB) error {
	const table = "registrar_families"
	if !db.Migrator().HasTable(table) || !db.Migrator().HasColumn(table, "policy") {
		return nil
	}
	if err := db.Exec("UPDATE registrar_families SET epp_policy = COALESCE(policy, ?)", entities.EPPPolicyDefault).Error; err != nil {
		return fmt.Errorf("registrar family policy migration: %w", err)
	}
	// Plain SQL: the migrator's DropColumn needs a model, and there is none
	// left with this column. The index goes first, for SQLite, which refuses
	// to drop a column an index is on.
	if err := db.Exec("DROP INDEX IF EXISTS idx_registrar_families_policy").Error; err != nil {
		return fmt.Errorf("registrar family policy migration: drop index: %w", err)
	}
	if err := db.Exec("ALTER TABLE registrar_families DROP COLUMN policy").Error; err != nil {
		return fmt.Errorf("registrar family policy migration: drop column: %w", err)
	}
	return nil
}
