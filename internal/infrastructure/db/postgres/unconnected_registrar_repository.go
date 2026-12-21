package postgres

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// UnconnectedRegistrarRulesRecord is the one row of rules for registrars
// that are not connected (ADR 0028, decision 5; a typed table, ADR 0018).
// No row means the defaults.
type UnconnectedRegistrarRulesRecord struct {
	ID               int `gorm:"primaryKey;autoIncrement:false"`
	AutoRenewDays    int `gorm:"not null"`
	AutoRenewLimit   int `gorm:"not null"`
	PollQueueWarning int `gorm:"not null"`
	UpdatedAt        time.Time
}

// TableName implements gorm's Tabler.
func (UnconnectedRegistrarRulesRecord) TableName() string { return "unconnected_registrar_rules" }

// unconnectedRulesRowID is the ID of the one row.
const unconnectedRulesRowID = 1

// UnconnectedRegistrarStateRecord is what the rules keep about a registrar:
// how many auto-renewals it has had while not connected, and whether its
// expiry processing is held. A registrar has a row from its first such
// renewal or its hold on.
type UnconnectedRegistrarStateRecord struct {
	ClID         string `gorm:"primaryKey;size:16"`
	AutoRenewals int    `gorm:"not null;default:0"`
	HeldAt       *time.Time
	HeldReason   string
	UpdatedAt    time.Time
}

// TableName implements gorm's Tabler.
func (UnconnectedRegistrarStateRecord) TableName() string { return "unconnected_registrar_states" }

// heldFilter is true of a domain whose registrar's expiry processing is
// held (ADR 0028, decision 5): the expiry loop leaves such domains out of
// its listing, so they are neither renewed nor expired until the hold is
// released. A hold counts only while
// the registrar is not connected: connecting a registrar releases its hold
// (RegistrarService.SetConnection), and this condition covers a registrar
// whose state was changed some other way.
const heldFilter = `EXISTS (
	SELECT 1 FROM unconnected_registrar_states s
	JOIN registrars r ON r.cl_id = s.cl_id
	WHERE s.cl_id = domains.cl_id
	  AND s.held_at IS NOT NULL
	  AND COALESCE(r.connection, 'provisioned') <> 'connected'
)`

// heldScope applies a HeldFilter to a query on domains.
func heldScope(held entities.HeldFilter) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		switch held {
		case entities.HeldExclude:
			return db.Where("NOT " + heldFilter)
		case entities.HeldOnly:
			return db.Where(heldFilter)
		}
		return db
	}
}

// UnconnectedRegistrarRepository is the Postgres
// repositories.UnconnectedRegistrarRepository.
type UnconnectedRegistrarRepository struct{ db *gorm.DB }

// NewUnconnectedRegistrarRepository returns the repository on db.
func NewUnconnectedRegistrarRepository(db *gorm.DB) *UnconnectedRegistrarRepository {
	return &UnconnectedRegistrarRepository{db: db}
}

// GetRules implements repositories.UnconnectedRegistrarRepository.
func (r *UnconnectedRegistrarRepository) GetRules(ctx context.Context) (entities.UnconnectedRegistrarRules, error) {
	var row UnconnectedRegistrarRulesRecord
	err := dbFrom(ctx, r.db).First(&row, unconnectedRulesRowID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entities.DefaultUnconnectedRegistrarRules(), nil
	}
	if err != nil {
		return entities.UnconnectedRegistrarRules{}, err
	}
	return entities.UnconnectedRegistrarRules{
		AutoRenewDays: row.AutoRenewDays, AutoRenewLimit: row.AutoRenewLimit,
		PollQueueWarning: row.PollQueueWarning, UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

// SetRules implements repositories.UnconnectedRegistrarRepository. The
// rules and the release of the holds are one transaction.
func (r *UnconnectedRegistrarRepository) SetRules(ctx context.Context, rules entities.UnconnectedRegistrarRules) error {
	return dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		row := UnconnectedRegistrarRulesRecord{
			ID: unconnectedRulesRowID, AutoRenewDays: rules.AutoRenewDays, AutoRenewLimit: rules.AutoRenewLimit,
			PollQueueWarning: rules.PollQueueWarning, UpdatedAt: time.Now().UTC(),
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&row).Error; err != nil {
			return err
		}
		return tx.Model(&UnconnectedRegistrarStateRecord{}).Where("held_at IS NOT NULL").
			Updates(map[string]any{"held_at": nil, "held_reason": "", "updated_at": time.Now().UTC()}).Error
	})
}

func (r *UnconnectedRegistrarStateRecord) toEntity() entities.UnconnectedRegistrarState {
	return entities.UnconnectedRegistrarState{ClID: r.ClID, AutoRenewals: r.AutoRenewals, HeldAt: r.HeldAt, HeldReason: r.HeldReason}
}

// State implements repositories.UnconnectedRegistrarRepository.
func (r *UnconnectedRegistrarRepository) State(ctx context.Context, clid string) (entities.UnconnectedRegistrarState, error) {
	var row UnconnectedRegistrarStateRecord
	err := dbFrom(ctx, r.db).First(&row, "cl_id = ?", clid).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entities.UnconnectedRegistrarState{ClID: clid}, nil
	}
	if err != nil {
		return entities.UnconnectedRegistrarState{}, err
	}
	return row.toEntity(), nil
}

// RecordAutoRenewal implements repositories.UnconnectedRegistrarRepository.
// The count is added to in the database, so two workers renewing for one
// registrar both count.
func (r *UnconnectedRegistrarRepository) RecordAutoRenewal(ctx context.Context, clid string) error {
	return dbFrom(ctx, r.db).Exec(`
		INSERT INTO unconnected_registrar_states (cl_id, auto_renewals, held_reason, updated_at) VALUES (?, 1, '', NOW())
		ON CONFLICT (cl_id) DO UPDATE SET auto_renewals = unconnected_registrar_states.auto_renewals + 1, updated_at = NOW()`,
		clid).Error
}

// Hold implements repositories.UnconnectedRegistrarRepository. A registrar
// that is held already keeps its first hold and its reason.
func (r *UnconnectedRegistrarRepository) Hold(ctx context.Context, clid, reason string, at time.Time) (bool, error) {
	res := dbFrom(ctx, r.db).Exec(`
		INSERT INTO unconnected_registrar_states (cl_id, auto_renewals, held_at, held_reason, updated_at) VALUES (?, 0, ?, ?, NOW())
		ON CONFLICT (cl_id) DO UPDATE SET held_at = EXCLUDED.held_at, held_reason = EXCLUDED.held_reason, updated_at = NOW()
		WHERE unconnected_registrar_states.held_at IS NULL`,
		clid, at.UTC(), reason)
	return res.RowsAffected > 0, res.Error
}

// Release implements repositories.UnconnectedRegistrarRepository.
func (r *UnconnectedRegistrarRepository) Release(ctx context.Context, clid string) error {
	return dbFrom(ctx, r.db).Model(&UnconnectedRegistrarStateRecord{}).Where("cl_id = ? AND held_at IS NOT NULL", clid).
		Updates(map[string]any{"held_at": nil, "held_reason": "", "updated_at": time.Now().UTC()}).Error
}

// ListHeld implements repositories.UnconnectedRegistrarRepository.
func (r *UnconnectedRegistrarRepository) ListHeld(ctx context.Context) ([]entities.UnconnectedRegistrarState, error) {
	var rows []struct {
		UnconnectedRegistrarStateRecord
		ExpiredDomains int
	}
	err := dbFrom(ctx, r.db).Raw(`
		SELECT s.*, (
			SELECT COUNT(*) FROM domains d
			WHERE d.cl_id = s.cl_id AND d.expiry_date <= NOW()
			  AND COALESCE(d.pending_delete, false) = false
		) AS expired_domains
		FROM unconnected_registrar_states s
		JOIN registrars r ON r.cl_id = s.cl_id
		WHERE s.held_at IS NOT NULL AND COALESCE(r.connection, 'provisioned') <> 'connected'
		ORDER BY s.held_at, s.cl_id`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	held := make([]entities.UnconnectedRegistrarState, len(rows))
	for i := range rows {
		held[i] = rows[i].toEntity()
		held[i].ExpiredDomains = rows[i].ExpiredDomains
	}
	return held, nil
}

// PollQueueDepths implements repositories.UnconnectedRegistrarRepository.
func (r *UnconnectedRegistrarRepository) PollQueueDepths(ctx context.Context, atLeast int) ([]queries.RegistrarPollQueueDepth, error) {
	depths := []queries.RegistrarPollQueueDepth{}
	err := dbFrom(ctx, r.db).Raw(`
		SELECT r.cl_id AS cl_id, COALESCE(r.connection, 'provisioned') AS connection, COUNT(*) AS depth
		FROM poll_messages p
		JOIN registrars r ON r.cl_id = p.cl_id
		WHERE COALESCE(r.connection, 'provisioned') <> 'connected'
		GROUP BY r.cl_id, r.connection
		HAVING COUNT(*) >= ?
		ORDER BY depth DESC, r.cl_id`, atLeast).Scan(&depths).Error
	return depths, err
}
