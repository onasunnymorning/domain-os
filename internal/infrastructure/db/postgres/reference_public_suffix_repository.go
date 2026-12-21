package postgres

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ReferencePublicSuffixRecord is one rule of the Public Suffix List's ICANN
// section (ADR 0027): reference_public_suffixes. The list is a community
// list, kept apart from the registry's own tlds like every reference source.
type ReferencePublicSuffixRecord struct {
	// Rule is the rule as listed, the name as an A-label: co.uk, *.ck,
	// !www.ck.
	Rule   string `gorm:"primaryKey;size:255"`
	Suffix string `gorm:"size:253;not null;index"`
	ULabel string `gorm:"size:255;column:u_label"`
	TLD    string `gorm:"size:63;not null;column:tld;index:idx_reference_public_suffixes_zone,priority:1"`
	// Labels is how many labels Suffix has, stored so the zones of a TLD are
	// an index read.
	Labels  int    `gorm:"not null;index:idx_reference_public_suffixes_zone,priority:2"`
	Kind    string `gorm:"size:16;not null"`
	Comment string `gorm:"type:text"`
}

func (ReferencePublicSuffixRecord) TableName() string { return "reference_public_suffixes" }

func toReferencePublicSuffixRecord(p entities.PublicSuffix) ReferencePublicSuffixRecord {
	return ReferencePublicSuffixRecord{Rule: p.Rule, Suffix: p.Suffix, ULabel: p.ULabel, TLD: p.TLD, Labels: p.Labels(), Kind: string(p.Kind), Comment: p.Comment}
}

func (r ReferencePublicSuffixRecord) toEntity() entities.PublicSuffix {
	return entities.PublicSuffix{Rule: r.Rule, Suffix: r.Suffix, ULabel: r.ULabel, TLD: r.TLD, Kind: entities.PublicSuffixKind(r.Kind), Comment: r.Comment}
}

// ReplacePublicSuffixes stores the list's ICANN section in place of the one
// stored: every rule goes and every fetched rule comes, in one transaction.
func (r *ReferenceRepository) ReplacePublicSuffixes(ctx context.Context, set *entities.PublicSuffixSet) error {
	records := make([]ReferencePublicSuffixRecord, 0, len(set.Suffixes))
	for _, p := range set.Suffixes {
		records = append(records, toReferencePublicSuffixRecord(p))
	}
	return r.replace(ctx, referenceSetRecord(set.Status()), func(tx *gorm.DB) error {
		if err := deleteAll(tx, &ReferencePublicSuffixRecord{}); err != nil {
			return fmt.Errorf("clear reference public suffixes: %w", err)
		}
		if len(records) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(&records, referenceBatch).Error; err != nil {
			return fmt.Errorf("write reference public suffixes: %w", err)
		}
		return nil
	})
}

// ListPublicSuffixRules returns the rules about any of the given names.
func (r *ReferenceRepository) ListPublicSuffixRules(ctx context.Context, names []string) ([]entities.PublicSuffix, error) {
	wanted := make([]string, 0, len(names))
	for _, n := range names {
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" {
			wanted = append(wanted, n)
		}
	}
	out := []entities.PublicSuffix{}
	if len(wanted) == 0 {
		return out, nil
	}
	var records []ReferencePublicSuffixRecord
	if err := dbFrom(ctx, r.db).Where("suffix IN ?", wanted).Order("suffix, rule").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read reference public suffix rules: %w", err)
	}
	for _, rec := range records {
		out = append(out, rec.toEntity())
	}
	return out, nil
}

// ListPublicSuffixZones returns the second-level zones listed under a TLD.
func (r *ReferenceRepository) ListPublicSuffixZones(ctx context.Context, tld string) ([]entities.PublicSuffix, error) {
	var records []ReferencePublicSuffixRecord
	err := dbFrom(ctx, r.db).
		Where("tld = ? AND labels = ? AND kind = ?", strings.ToLower(strings.TrimSpace(tld)), 2, string(entities.PublicSuffixNormal)).
		Order("suffix").Limit(entities.PublicSuffixZonesMax).Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list reference public suffix zones of %s: %w", tld, err)
	}
	out := make([]entities.PublicSuffix, 0, len(records))
	for _, rec := range records {
		out = append(out, rec.toEntity())
	}
	return out, nil
}
