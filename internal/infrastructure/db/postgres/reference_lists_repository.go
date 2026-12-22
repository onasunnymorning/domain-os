package postgres

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The directory of IANA registrars and the Specification 5 labels keep
// their own tables (iana_registrars, spec5_labels), which the registry
// reads. Each is replaced whole with its header in reference_sets, in one
// transaction under the source's lock, so a failed insert leaves the list
// and its freshness as they were: an empty spec5_labels would mean nothing
// is reserved. Whether the fetched list may replace the stored one is
// decided inside the transaction, on the count it replaces.

// ReplaceIANARegistrars implements repositories.ReferenceRepository.
func (r *ReferenceRepository) ReplaceIANARegistrars(ctx context.Context, set *entities.IANARegistrarSet, allowShrink bool) error {
	return r.store(ctx, referenceSetRecord(set.Status()), true, func(tx *gorm.DB) error {
		var stored int64
		if err := tx.Model(&IANARegistrar{}).Count(&stored).Error; err != nil {
			return err
		}
		if err := entities.CheckReferenceReplacement(int(stored), len(set.Registrars), allowShrink); err != nil {
			return fmt.Errorf("IANA registrars: %w", err)
		}
		if err := observeIANARegistrars(tx, set); err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM iana_registrars").Error; err != nil {
			return err
		}
		return tx.CreateInBatches(&set.Registrars, replaceBatchSize).Error
	})
}

// ReplaceSpec5Labels implements repositories.ReferenceRepository.
func (r *ReferenceRepository) ReplaceSpec5Labels(ctx context.Context, set *entities.Spec5LabelSet, allowShrink bool) error {
	labels := make([]*Spec5Label, len(set.Labels))
	for i, label := range set.Labels {
		labels[i] = ToDBSpec5Label(label)
	}
	return r.store(ctx, referenceSetRecord(set.Status()), true, func(tx *gorm.DB) error {
		var stored int64
		if err := tx.Model(&Spec5Label{}).Count(&stored).Error; err != nil {
			return err
		}
		if err := entities.CheckReferenceReplacement(int(stored), len(labels), allowShrink); err != nil {
			return fmt.Errorf("spec 5 labels: %w", err)
		}
		if err := tx.Exec("DELETE FROM spec5_labels").Error; err != nil {
			return err
		}
		return tx.CreateInBatches(&labels, replaceBatchSize).Error
	})
}
