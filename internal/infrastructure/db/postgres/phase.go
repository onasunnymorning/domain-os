package postgres

import (
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Phase GORM entity. ID is the primary key and we add a composite unique index ond tldname+name to facilitate human friendly queries
type Phase struct {
	ID              int64  `gorm:"primaryKey"`
	Name            string `gorm:"uniqueIndex:idx_unq_name_tld,not null"`
	Type            string `gorm:"index"`
	Starts          time.Time
	Ends            *time.Time
	Prices          []Price `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	Fees            []Fee   `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	PremiumListName *string
	PremiumList     *PremiumList
	CreatedAt       time.Time
	UpdatedAt       time.Time
	TLDName         string `gorm:"uniqueIndex:idx_unq_name_tld,not null"`
	// TLD                  TLD    // This creates the foreign key relationship
	entities.PhasePolicy `gorm:"embedded"`
	// LifecyclePolicyName names the phase's lifecycle policy (ADR 0023). The
	// foreign key keeps a named policy from being deleted. LifecyclePolicy
	// is that policy when preloaded; never written through the phase.
	LifecyclePolicyName string                 `gorm:"size:32;not null;default:'gtld-standard';index"`
	LifecyclePolicy     *LifecyclePolicyRecord `gorm:"foreignKey:LifecyclePolicyName;references:Name"`
	// The launch settings (ADR 0024): what kind of launch phase this is
	// and how it registers. Empty and false on a GA phase. Typed columns,
	// not JSON (ADR 0018); migrateLaunchSettings fills launch phases from
	// before these columns existed with the defaults.
	LaunchMode              string `gorm:"size:16;not null;default:''"`
	LaunchModel             string `gorm:"size:16;not null;default:''"`
	LaunchAcceptSignedMarks bool   `gorm:"not null;default:false"`
	LaunchAcceptCodeMarks   bool   `gorm:"not null;default:false"`
	LaunchRetainMarks       bool   `gorm:"not null;default:false"`
	// The renewal pricing (ADR 0030): whether a registration in the phase
	// locks its renewal price, and what ends the lock. Typed columns (ADR
	// 0018); a phase from before them reads as current.
	RenewalPricingMode string `gorm:"size:16;not null;default:'current'"`
	RenewalLockEnds    string `gorm:"size:16;not null;default:''"`
	RenewalLockYears   int    `gorm:"not null;default:0"`
}

// TableName returns the table name for the Phase model
func (Phase) TableName() string {
	return "phases"
}

// ToEntity converts a Phase to a domain model *entities.Phase
func (p *Phase) ToEntity() *entities.Phase {
	phase := &entities.Phase{
		ID:        p.ID,
		Name:      entities.ClIDType(p.Name),
		Type:      entities.PhaseType(p.Type),
		Starts:    p.Starts,
		Ends:      p.Ends,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
		TLDName:   entities.DomainName(p.TLDName),
		Policy:    p.PhasePolicy,

		LifecyclePolicyName: p.LifecyclePolicyName,
		Launch: entities.LaunchSettings{
			Mode:              entities.LaunchMode(p.LaunchMode),
			Model:             entities.RegistrationModel(p.LaunchModel),
			AcceptSignedMarks: p.LaunchAcceptSignedMarks,
			AcceptCodeMarks:   p.LaunchAcceptCodeMarks,
			RetainMarks:       p.LaunchRetainMarks,
		},
		RenewalPricing: entities.RenewalPricing{
			Mode:      entities.RenewalPricingMode(p.RenewalPricingMode),
			LockEnds:  p.RenewalLockEnds,
			LockYears: p.RenewalLockYears,
		},
	}
	if phase.RenewalPricing.Mode == "" {
		phase.RenewalPricing.Mode = entities.RenewalPricingCurrent
	}
	if p.LifecyclePolicy != nil {
		phase.LifecyclePolicy = p.LifecyclePolicy.toEntity()
	}
	if p.PremiumListName != nil {
		phase.PremiumListName = p.PremiumListName
	}
	for _, fee := range p.Fees {
		phase.Fees = append(phase.Fees, *fee.ToEntity())
	}
	for _, price := range p.Prices {
		phase.Prices = append(phase.Prices, *price.ToEntity())
	}
	return phase
}

// FromEntity converts a domain model *entities.Phase to a Phase
func (p *Phase) FromEntity(phase *entities.Phase) {
	fees := make([]Fee, len(phase.Fees))
	for i, fee := range phase.Fees {
		f := &Fee{}
		f.FromEntity(&fee)
		fees[i] = *f
	}

	prices := make([]Price, len(phase.Prices))
	for i, price := range phase.Prices {
		p := &Price{}
		p.FromEntity(&price)
		prices[i] = *p
	}

	p.ID = phase.ID
	p.Name = string(phase.Name)
	p.Type = string(phase.Type)
	p.Starts = phase.Starts
	p.Ends = phase.Ends
	p.CreatedAt = phase.CreatedAt
	p.UpdatedAt = phase.UpdatedAt
	p.TLDName = string(phase.TLDName)
	p.PhasePolicy = phase.Policy
	p.LifecyclePolicyName = phase.LifecyclePolicyName
	if p.LifecyclePolicyName == "" {
		p.LifecyclePolicyName = entities.LifecyclePolicyStandard
	}
	p.LaunchMode = phase.Launch.Mode.String()
	p.LaunchModel = phase.Launch.Model.String()
	p.LaunchAcceptSignedMarks = phase.Launch.AcceptSignedMarks
	p.LaunchAcceptCodeMarks = phase.Launch.AcceptCodeMarks
	p.LaunchRetainMarks = phase.Launch.RetainMarks
	p.RenewalPricingMode = string(phase.RenewalPricing.Mode)
	if p.RenewalPricingMode == "" {
		p.RenewalPricingMode = string(entities.RenewalPricingCurrent)
	}
	p.RenewalLockEnds = phase.RenewalPricing.LockEnds
	p.RenewalLockYears = phase.RenewalPricing.LockYears

	if phase.PremiumListName != nil {
		p.PremiumListName = phase.PremiumListName
	}
}
