package postgres

import (
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TLD is a GORM struct representing a TLD in the database
type TLD struct {
	Name              string `gorm:"primary_key"`
	Type              string `gorm:"index"`
	UName             string
	AllowEscrowImport bool
	EnableDNS         bool
	// One to Many relationship with Phases
	Phases []Phase `gorm:"foreignKey:TLDName;references:Name;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	// FK relationship with RegistryOperator
	RyID      string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Many to Many relationship with Registrars (AKA accreditations)
	Registrars []Registrar `gorm:"many2many:accreditations;"`
	// FK relationships with domains
	DNSRecord []*TLDDNSRecord `gorm:"foreignKey:Zone"`
	// The launch plan (ADR 0026), in typed columns (ADR 0018). A TLD has a
	// plan when RPMBasis is set; the claims window is ClaimsStarts and
	// ClaimsEnds, absent when ClaimsStarts is NULL and open-ended when only
	// ClaimsEnds is.
	RPMBasis     string `gorm:"column:rpm_basis;size:32;not null;default:''"`
	RPMRuleset   string `gorm:"column:rpm_ruleset;size:8;not null;default:''"`
	SunriseType  string `gorm:"size:16;not null;default:''"`
	ClaimsStarts *time.Time
	ClaimsEnds   *time.Time
}

// ToDBTLD converts a TLD struct to a DBTLD struct
func ToDBTLD(tld *entities.TLD) *TLD {
	dbTLD := &TLD{
		Name:              tld.Name.String(),
		Type:              tld.Type.String(),
		UName:             tld.UName.String(),
		RyID:              tld.RyID.String(),
		AllowEscrowImport: tld.AllowEscrowImport,
		EnableDNS:         tld.EnableDNS,
		CreatedAt:         tld.CreatedAt,
		UpdatedAt:         tld.UpdatedAt,
	}

	if plan := tld.LaunchPlan; plan != nil {
		dbTLD.RPMBasis = string(plan.Basis)
		dbTLD.RPMRuleset = string(plan.Ruleset)
		dbTLD.SunriseType = string(plan.SunriseType)
		if plan.Claims != nil {
			starts := plan.Claims.Starts.UTC()
			dbTLD.ClaimsStarts = &starts
			if plan.Claims.Ends != nil {
				ends := plan.Claims.Ends.UTC()
				dbTLD.ClaimsEnds = &ends
			}
		}
	}

	for _, phase := range tld.Phases {
		dbPhase := &Phase{}
		dbPhase.FromEntity(&phase)
		dbTLD.Phases = append(dbTLD.Phases, *dbPhase)
	}
	return dbTLD
}

// FromDBTLD converts a DBTLD struct to a TLD struct
func FromDBTLD(dbtld *TLD) *entities.TLD {
	tld := &entities.TLD{
		Name:              entities.DomainName(dbtld.Name),
		Type:              entities.TLDType(dbtld.Type),
		UName:             entities.DomainName(dbtld.UName),
		RyID:              entities.ClIDType(dbtld.RyID),
		AllowEscrowImport: dbtld.AllowEscrowImport,
		EnableDNS:         dbtld.EnableDNS,
		CreatedAt:         dbtld.CreatedAt.UTC(),
		UpdatedAt:         dbtld.UpdatedAt.UTC(),
	}
	if dbtld.RPMBasis != "" {
		plan := &entities.LaunchPlan{
			Basis:       entities.RPMBasis(dbtld.RPMBasis),
			Ruleset:     entities.RPMRuleset(dbtld.RPMRuleset),
			SunriseType: entities.SunriseType(dbtld.SunriseType),
		}
		if dbtld.ClaimsStarts != nil {
			plan.Claims = &entities.ClaimsWindow{Starts: dbtld.ClaimsStarts.UTC()}
			if dbtld.ClaimsEnds != nil {
				ends := dbtld.ClaimsEnds.UTC()
				plan.Claims.Ends = &ends
			}
		}
		tld.LaunchPlan = plan
	}
	for _, dbphase := range dbtld.Phases {
		phase := dbphase.ToEntity()
		tld.Phases = append(tld.Phases, *phase)

	}
	return tld
}
