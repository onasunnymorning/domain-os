package postgres

import (
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Domain is the GORM model for the Domain entity
type Domain struct {
	RoID         int64  `gorm:"primaryKey"`
	Name         string `gorm:"uniqueIndex;not null"`
	OriginalName string
	UName        string
	RegistrantID *string `gorm:"index"` // These are optional, prohibited or mandatory based on ContactDataPolicy
	AdminID      *string `gorm:"index"` // These are optional, prohibited or mandatory based on ContactDataPolicy
	TechID       *string `gorm:"index"` // These are optional, prohibited or mandatory based on ContactDataPolicy
	BillingID    *string `gorm:"index"` // These are optional, prohibited or mandatory based on ContactDataPolicy
	ClID         string
	CrRr         *string
	UpRr         *string
	TLDName      string `gorm:"not null;foreignKey"`
	TLD          TLD
	// RegistrationPhaseName is the phase the domain was registered in,
	// launch or GA (ADR 0024, ADR 0030); NULL for an import and for a GA
	// registration from before GA phases were recorded.
	RegistrationPhaseName *string   `gorm:"size:16;index"`
	ExpiryDate            time.Time `gorm:"not null;index"`
	DropCatch             bool
	RenewedYears          int
	// AuthInfo is the transfer code's salted hash (RFC 9154), NULL when
	// none is set.
	AuthInfo  *string
	CreatedAt time.Time
	UpdatedAt time.Time
	// TransferredAt is when the domain last moved to another registrar,
	// NULL if it never has.
	TransferredAt                 *time.Time
	entities.DomainStatus         `gorm:"embedded"`
	entities.DomainRGPStatus      `gorm:"embedded"`
	entities.DomainGrandFathering `gorm:"embedded"`
	Hosts                         []Host `gorm:"many2many:domain_hosts;"`
	// DSRecords go with the domain: written by Create, deleted with it.
	DSRecords []DomainDSRecord `gorm:"foreignKey:DomainRoID;constraint:OnDelete:CASCADE"`
}

// DomainDSRecord is one of a domain's DNSSEC delegation signer records.
type DomainDSRecord struct {
	ID         int64  `gorm:"primaryKey"`
	DomainRoID int64  `gorm:"not null;uniqueIndex:idx_domain_ds_records_unique,priority:1"`
	KeyTag     int    `gorm:"not null;uniqueIndex:idx_domain_ds_records_unique,priority:2"`
	Algorithm  int    `gorm:"not null;uniqueIndex:idx_domain_ds_records_unique,priority:3"`
	DigestType int    `gorm:"not null;uniqueIndex:idx_domain_ds_records_unique,priority:4"`
	Digest     string `gorm:"not null;uniqueIndex:idx_domain_ds_records_unique,priority:5"`
}

// TableName pins the table name.
func (DomainDSRecord) TableName() string { return "domain_ds_records" }

// TableName returns the table name for the Domain model
func (Domain) TableName() string {
	return "domains"
}

// ToDomain converts a Domain to a domain model *entities.Domain. Its ROID,
// and its hosts', end in repository: the table stores only the number.
func ToDomain(dbDom *Domain, repository entities.RepositoryID) *entities.Domain {
	d := &entities.Domain{}
	roidString, _ := entities.NewRoidType(dbDom.RoID, entities.RoidTypeDomain, repository)
	d.RoID = roidString
	d.Name = entities.DomainName(dbDom.Name)
	d.OriginalName = entities.DomainName(dbDom.OriginalName)
	d.UName = entities.DomainName(dbDom.UName)
	if dbDom.RegistrantID != nil {
		d.RegistrantID = entities.ClIDType(*dbDom.RegistrantID)
	}
	if dbDom.AdminID != nil {
		d.AdminID = entities.ClIDType(*dbDom.AdminID)
	}
	if dbDom.TechID != nil {
		d.TechID = entities.ClIDType(*dbDom.TechID)
	}
	if dbDom.BillingID != nil {
		d.BillingID = entities.ClIDType(*dbDom.BillingID)
	}
	d.ClID = entities.ClIDType(dbDom.ClID)
	d.TLDName = entities.DomainName(dbDom.TLDName)
	if dbDom.RegistrationPhaseName != nil {
		d.RegistrationPhaseName = entities.ClIDType(*dbDom.RegistrationPhaseName)
	}
	d.ExpiryDate = dbDom.ExpiryDate
	d.DropCatch = dbDom.DropCatch
	d.RenewedYears = dbDom.RenewedYears
	if dbDom.AuthInfo != nil {
		d.AuthInfo = entities.AuthInfoHash(*dbDom.AuthInfo)
	}
	d.CreatedAt = dbDom.CreatedAt
	d.UpdatedAt = dbDom.UpdatedAt
	if dbDom.TransferredAt != nil {
		d.TransferredAt = *dbDom.TransferredAt
	}
	d.Status = dbDom.DomainStatus
	d.RGPStatus = dbDom.DomainRGPStatus
	d.GrandFathering = dbDom.DomainGrandFathering
	if dbDom.CrRr != nil {
		d.CrRr = entities.ClIDType(*dbDom.CrRr)
	}
	if dbDom.UpRr != nil {
		d.UpRr = entities.ClIDType(*dbDom.UpRr)
	}

	for _, h := range dbDom.Hosts {
		d.Hosts = append(d.Hosts, ToHost(&h, repository))
	}
	for _, ds := range dbDom.DSRecords {
		d.DSRecords = append(d.DSRecords, entities.DSRecord{
			KeyTag: uint16(ds.KeyTag), Algorithm: uint8(ds.Algorithm), DigestType: uint8(ds.DigestType), Digest: ds.Digest, // #nosec G115 -- stored from these widths
		})
	}

	return d
}

// FromDomain converts a domain model *entities.Domain to a Domain
func ToDBDomain(d *entities.Domain) *Domain {
	dbDomain := &Domain{}
	dbDomain.RoID, _ = d.RoID.Int64()
	dbDomain.Name = d.Name.String()
	dbDomain.OriginalName = d.OriginalName.String()
	dbDomain.UName = d.UName.String()

	if d.RegistrantID != entities.ClIDType("") {
		s := d.RegistrantID.String()
		dbDomain.RegistrantID = &s
	}

	if d.AdminID != entities.ClIDType("") {
		s := d.AdminID.String()
		dbDomain.AdminID = &s
	}

	if d.TechID != entities.ClIDType("") {
		s := d.TechID.String()
		dbDomain.TechID = &s
	}
	if d.BillingID != entities.ClIDType("") {
		s := d.BillingID.String()
		dbDomain.BillingID = &s
	}
	dbDomain.ClID = d.ClID.String()
	// Copied, not derived. Deriving it here would look like the safer choice,
	// but it launders exactly the input we want refused: the escrow importer
	// stamps the TLD the deposit is being imported as, and both its ON CONFLICT
	// guard and ck_domains_name_under_tld detect a mis-filed deposit only
	// because that intent travels with the row. Domain.Validate() and the
	// constraint reject a mismatch; this mapper must not hide one.
	dbDomain.TLDName = d.TLDName.String()
	if d.RegistrationPhaseName != "" {
		s := d.RegistrationPhaseName.String()
		dbDomain.RegistrationPhaseName = &s
	}
	dbDomain.ExpiryDate = d.ExpiryDate
	dbDomain.DropCatch = d.DropCatch
	dbDomain.RenewedYears = d.RenewedYears
	if d.AuthInfo.IsSet() {
		h := string(d.AuthInfo)
		dbDomain.AuthInfo = &h
	}
	dbDomain.CreatedAt = d.CreatedAt
	dbDomain.UpdatedAt = d.UpdatedAt
	if !d.TransferredAt.IsZero() {
		t := d.TransferredAt
		dbDomain.TransferredAt = &t
	}
	dbDomain.DomainStatus = d.Status
	dbDomain.DomainRGPStatus = d.RGPStatus
	dbDomain.DomainGrandFathering = d.GrandFathering

	if d.CrRr != entities.ClIDType("") {
		rar := d.CrRr.String()
		dbDomain.CrRr = &rar
	}
	if d.UpRr != entities.ClIDType("") {
		rar := d.UpRr.String()
		dbDomain.UpRr = &rar
	}

	for _, ds := range d.DSRecords {
		dbDomain.DSRecords = append(dbDomain.DSRecords, DomainDSRecord{
			DomainRoID: dbDomain.RoID, KeyTag: int(ds.KeyTag), Algorithm: int(ds.Algorithm), DigestType: int(ds.DigestType), Digest: ds.Digest,
		})
	}
	for _, h := range d.Hosts {
		dbDomain.Hosts = append(dbDomain.Hosts, *ToDBHost(h))
	}

	return dbDomain
}
