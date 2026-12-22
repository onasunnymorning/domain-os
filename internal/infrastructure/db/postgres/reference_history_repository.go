package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// History of the 2026 applications and of IANA's registrar list (ADR 0029).
// Both lists are replaced whole (ADR 0027 decision 5); what they said
// before is kept here as periods, written in the transaction that replaces
// the list and under the same source lock, so two uploads or two refreshes
// cannot interleave. What a replacement adds is decided in the domain
// (entities.PlanGTLDApplicationObservations, entities.PlanIANARegistrarNames);
// this file reads what that needs and writes what it answers. Rows are
// only ever added or have their end moved forward: nothing here deletes.
//
// The tables carry no CHECK constraint: some suites migrate on SQLite, and
// what a valid row is lives in the constructors (INV-08).

// ReferenceGTLDApplicationObservationRecord is one state an application was
// observed in: reference_gtld_application_observations.
type ReferenceGTLDApplicationObservationRecord struct {
	ApplicationID   string    `gorm:"primaryKey;size:32;column:application_id"`
	ObservedAt      time.Time `gorm:"primaryKey;column:observed_at"`
	LastObservedAt  time.Time `gorm:"not null;column:last_observed_at"`
	Name            string    `gorm:"size:63;not null;index"`
	ULabel          string    `gorm:"size:255;column:u_label"`
	Applicant       string    `gorm:"size:255;not null"`
	ApplicationType string    `gorm:"size:64"`
	Status          string    `gorm:"size:64;not null"`
	ProcessingStage string    `gorm:"size:64"`
}

func (ReferenceGTLDApplicationObservationRecord) TableName() string {
	return "reference_gtld_application_observations"
}

func toApplicationObservationRecords(observations []entities.GTLDApplicationObservation) []ReferenceGTLDApplicationObservationRecord {
	records := make([]ReferenceGTLDApplicationObservationRecord, 0, len(observations))
	for _, o := range observations {
		records = append(records, ReferenceGTLDApplicationObservationRecord{
			ApplicationID: o.ApplicationID, ObservedAt: o.ObservedAt.UTC(), LastObservedAt: o.LastObservedAt.UTC(),
			Name: o.Name, ULabel: o.ULabel, Applicant: o.Applicant, ApplicationType: o.Type, Status: o.Status, ProcessingStage: o.ProcessingStage,
		})
	}
	return records
}

func (r ReferenceGTLDApplicationObservationRecord) toEntity() entities.GTLDApplicationObservation {
	return entities.GTLDApplicationObservation{
		ApplicationID: r.ApplicationID,
		GTLDApplicationState: entities.GTLDApplicationState{
			Name: r.Name, ULabel: r.ULabel, Applicant: r.Applicant, Type: r.ApplicationType, Status: r.Status, ProcessingStage: r.ProcessingStage,
		},
		ObservedAt: r.ObservedAt.UTC(), LastObservedAt: r.LastObservedAt.UTC(),
	}
}

// IANARegistrarNameRecord is one name and status IANA's list had for an
// ID: iana_registrar_names.
type IANARegistrarNameRecord struct {
	GurID     int       `gorm:"primaryKey;autoIncrement:false;column:gur_id"`
	FirstSeen time.Time `gorm:"primaryKey;column:first_seen"`
	LastSeen  time.Time `gorm:"not null;column:last_seen"`
	Name      string
	Status    string
}

func (IANARegistrarNameRecord) TableName() string { return "iana_registrar_names" }

func toRegistrarNameRecords(names []entities.IANARegistrarName) []IANARegistrarNameRecord {
	records := make([]IANARegistrarNameRecord, 0, len(names))
	for _, n := range names {
		records = append(records, IANARegistrarNameRecord{GurID: n.GurID, FirstSeen: n.FirstSeen.UTC(), LastSeen: n.LastSeen.UTC(), Name: n.Name, Status: string(n.Status)})
	}
	return records
}

func (r IANARegistrarNameRecord) toEntity() entities.IANARegistrarName {
	return entities.IANARegistrarName{
		GurID:                  r.GurID,
		IANARegistrarNameState: entities.IANARegistrarNameState{Name: r.Name, Status: entities.IANARegistrarStatus(r.Status)},
		FirstSeen:              r.FirstSeen.UTC(), LastSeen: r.LastSeen.UTC(),
	}
}

// historyBatch is how many keys one statement of a history write names.
const historyBatch = 1000

// storedReferenceSet reads a source's header inside the replacing
// transaction; nil when the source was never stored.
func storedReferenceSet(tx *gorm.DB, source string) (*ReferenceSetRecord, error) {
	var header ReferenceSetRecord
	err := tx.Where("source = ?", source).First(&header).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reference source %s: %w", source, err)
	}
	return &header, nil
}

// samePeriod overwrites a period that starts at the same instant: a
// replacement at the instant of the one before corrects it.
func samePeriod(key, start string, columns ...string) clause.OnConflict {
	return clause.OnConflict{Columns: []clause.Column{{Name: key}, {Name: start}}, DoUpdates: clause.AssignmentColumns(columns)}
}

// observeGTLDApplications records what an upload observed, before the
// applications it replaces are deleted. tx holds the source's lock.
func observeGTLDApplications(tx *gorm.DB, set *entities.GTLDApplicationSet) error {
	header, err := storedReferenceSet(tx, entities.ReferenceSourceICANNGTLDApplications)
	if err != nil {
		return err
	}
	// Applications stored with no header cannot be dated, so they seed
	// nothing: they are observed from this upload on.
	var stored []entities.GTLDApplication
	var storedAt time.Time
	if header != nil {
		storedAt = header.GeneratedAt
		var records []ReferenceGTLDApplicationRecord
		if err := tx.Select("application_id", "name", "u_label", "applicant", "application_type", "status", "processing_stage").Find(&records).Error; err != nil {
			return fmt.Errorf("read reference gtld applications: %w", err)
		}
		stored = make([]entities.GTLDApplication, 0, len(records))
		for _, rec := range records {
			stored = append(stored, rec.toEntity())
		}
	}
	const last = `observed_at = (SELECT MAX(h.observed_at) FROM reference_gtld_application_observations h
		WHERE h.application_id = reference_gtld_application_observations.application_id)`
	var latest []ReferenceGTLDApplicationObservationRecord
	if err := tx.Where(last).Find(&latest).Error; err != nil {
		return fmt.Errorf("read gtld application observations: %w", err)
	}
	recorded := make([]entities.GTLDApplicationObservation, 0, len(latest))
	for _, rec := range latest {
		recorded = append(recorded, rec.toEntity())
	}
	plan, err := entities.PlanGTLDApplicationObservations(stored, storedAt, recorded, set)
	if err != nil {
		return err
	}

	overwrite := samePeriod("application_id", "observed_at", "last_observed_at", "name", "u_label", "applicant", "application_type", "status", "processing_stage")
	if seed := toApplicationObservationRecords(plan.Seed); len(seed) > 0 {
		if err := tx.Clauses(overwrite).CreateInBatches(&seed, referenceBatch).Error; err != nil {
			return fmt.Errorf("write gtld application observations of the stored set: %w", err)
		}
	}
	for start := 0; start < len(plan.Extend); start += historyBatch {
		ids := plan.Extend[start:min(start+historyBatch, len(plan.Extend))]
		err := tx.Model(&ReferenceGTLDApplicationObservationRecord{}).Where("application_id IN ?", ids).Where(last).
			Update("last_observed_at", plan.At).Error
		if err != nil {
			return fmt.Errorf("extend gtld application observations: %w", err)
		}
	}
	if open := toApplicationObservationRecords(plan.Open); len(open) > 0 {
		if err := tx.Clauses(overwrite).CreateInBatches(&open, referenceBatch).Error; err != nil {
			return fmt.Errorf("write gtld application observations: %w", err)
		}
	}
	return nil
}

// ListGTLDApplicationObservations returns every state one application was
// observed in, oldest first. Empty for an ID no upload ever listed.
func (r *ReferenceRepository) ListGTLDApplicationObservations(ctx context.Context, applicationID string) ([]entities.GTLDApplicationObservation, error) {
	var records []ReferenceGTLDApplicationObservationRecord
	err := dbFrom(ctx, r.db).Where("application_id = ?", strings.TrimSpace(applicationID)).Order("observed_at").Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("read gtld application observations of %s: %w", applicationID, err)
	}
	observations := make([]entities.GTLDApplicationObservation, 0, len(records))
	for _, rec := range records {
		observations = append(observations, rec.toEntity())
	}
	return observations, nil
}

// observeIANARegistrars records the names and statuses a fetched list has,
// before the directory it replaces is deleted. tx holds the source's lock.
func observeIANARegistrars(tx *gorm.DB, set *entities.IANARegistrarSet) error {
	header, err := storedReferenceSet(tx, entities.ReferenceSourceIANARegistrars)
	if err != nil {
		return err
	}
	// A directory stored with no header (one loaded before reference_sets
	// existed) cannot be dated, so it seeds nothing.
	var stored []*entities.IANARegistrar
	var storedAt time.Time
	if header != nil {
		// The fetch time, not the generation: a fetch that found the list
		// unchanged moved it, and the list was seen as stored until then.
		storedAt = header.FetchedAt
		var records []*IANARegistrar
		if err := tx.Find(&records).Error; err != nil {
			return fmt.Errorf("read IANA registrars: %w", err)
		}
		stored = make([]*entities.IANARegistrar, 0, len(records))
		for _, rec := range records {
			stored = append(stored, ToIanaRegistrar(rec))
		}
	}
	const last = `first_seen = (SELECT MAX(h.first_seen) FROM iana_registrar_names h WHERE h.gur_id = iana_registrar_names.gur_id)`
	var latest []IANARegistrarNameRecord
	if err := tx.Where(last).Find(&latest).Error; err != nil {
		return fmt.Errorf("read IANA registrar names: %w", err)
	}
	recorded := make([]entities.IANARegistrarName, 0, len(latest))
	for _, rec := range latest {
		recorded = append(recorded, rec.toEntity())
	}
	plan, err := entities.PlanIANARegistrarNames(stored, storedAt, recorded, set)
	if err != nil {
		return err
	}

	overwrite := samePeriod("gur_id", "first_seen", "last_seen", "name", "status")
	if seed := toRegistrarNameRecords(plan.Seed); len(seed) > 0 {
		if err := tx.Clauses(overwrite).CreateInBatches(&seed, referenceBatch).Error; err != nil {
			return fmt.Errorf("write IANA registrar names of the stored list: %w", err)
		}
	}
	if !plan.PreviousAt.IsZero() {
		// Every stored entry was still seen at the last fetch, whether that
		// fetch replaced the list or found it unchanged.
		err := tx.Model(&IANARegistrarNameRecord{}).
			Where("last_seen < ?", plan.PreviousAt).Where("gur_id IN (SELECT gur_id FROM iana_registrars)").Where(last).
			Update("last_seen", plan.PreviousAt).Error
		if err != nil {
			return fmt.Errorf("extend IANA registrar names to the last fetch: %w", err)
		}
	}
	for start := 0; start < len(plan.Extend); start += historyBatch {
		ids := plan.Extend[start:min(start+historyBatch, len(plan.Extend))]
		err := tx.Model(&IANARegistrarNameRecord{}).Where("gur_id IN ?", ids).Where(last).Update("last_seen", plan.At).Error
		if err != nil {
			return fmt.Errorf("extend IANA registrar names: %w", err)
		}
	}
	if open := toRegistrarNameRecords(plan.Open); len(open) > 0 {
		if err := tx.Clauses(overwrite).CreateInBatches(&open, referenceBatch).Error; err != nil {
			return fmt.Errorf("write IANA registrar names: %w", err)
		}
	}
	return nil
}

// ListNames returns every name and status IANA's list had for the given
// IDs, by ID and then oldest first. An ID the list never had has none.
func (r *IANARegistrarRepository) ListNames(ctx context.Context, gurIDs []int) ([]entities.IANARegistrarName, error) {
	names := []entities.IANARegistrarName{}
	for start := 0; start < len(gurIDs); start += historyBatch {
		var records []IANARegistrarNameRecord
		ids := gurIDs[start:min(start+historyBatch, len(gurIDs))]
		if err := r.db.WithContext(ctx).Where("gur_id IN ?", ids).Find(&records).Error; err != nil {
			return nil, fmt.Errorf("read IANA registrar names: %w", err)
		}
		for _, rec := range records {
			names = append(names, rec.toEntity())
		}
	}
	sortRegistrarNames(names)
	return names, nil
}

func sortRegistrarNames(names []entities.IANARegistrarName) {
	sort.Slice(names, func(i, j int) bool {
		if names[i].GurID != names[j].GurID {
			return names[i].GurID < names[j].GurID
		}
		return names[i].FirstSeen.Before(names[j].FirstSeen)
	})
}
