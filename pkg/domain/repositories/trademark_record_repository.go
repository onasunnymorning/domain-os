package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TrademarkRecordRepository stores trademark records
// (entities.TrademarkRecord, ADR 0026 decision 6): what each
// rights-protected registration rested on. Every write joins the
// transaction ctx carries, so a record commits with the domain or the
// application it belongs to or not at all.
//
// A record outlives its domain: it is the audit trail of why the
// registration was allowed and what is reported to the Clearinghouse, and
// a deleted domain was still registered.
type TrademarkRecordRepository interface {
	// CreateTrademarkRecord stores r, which must hold together
	// (entities.TrademarkRecord.Validate), and returns it with its ID. An
	// application or a domain that already has a record is
	// entities.ErrTrademarkRecordExists.
	CreateTrademarkRecord(ctx context.Context, r *entities.TrademarkRecord) (*entities.TrademarkRecord, error)
	// GetTrademarkRecordByApplication returns the record of the application
	// with this ID, or entities.ErrTrademarkRecordNotFound.
	GetTrademarkRecordByApplication(ctx context.Context, applicationID entities.RoidType) (*entities.TrademarkRecord, error)
	// GetTrademarkRecordByDomain returns the record of the domain with this
	// ROID, or entities.ErrTrademarkRecordNotFound.
	GetTrademarkRecordByDomain(ctx context.Context, domainRoID entities.RoidType) (*entities.TrademarkRecord, error)
	// UpdateTrademarkRecord writes r over the stored record with its ID
	// (an application allocated, a report made) and returns it as stored.
	// A missing record is entities.ErrTrademarkRecordNotFound; a domain
	// that already has another record is entities.ErrTrademarkRecordExists.
	UpdateTrademarkRecord(ctx context.Context, r *entities.TrademarkRecord) (*entities.TrademarkRecord, error)
	// ListTrademarkRecordsToReport returns the records registered and not
	// yet reported (entities.TrademarkReportingPending), in the order they
	// were stored: at most pageSize, those with an ID above afterID.
	ListTrademarkRecordsToReport(ctx context.Context, pageSize int, afterID int64) ([]*entities.TrademarkRecord, error)
}

// NameClaimsCoverageRepository stores the claims window of each name
// released from reservation once its TLD's Claims Period had started
// (entities.NameClaimsCoverage, ADR 0026 decision 1).
type NameClaimsCoverageRepository interface {
	// SaveNameClaimsCoverage stores c in place of what the name had, in
	// the transaction ctx carries: a name released again starts a new
	// window.
	SaveNameClaimsCoverage(ctx context.Context, c *entities.NameClaimsCoverage) error
	// GetNameClaimsCoverage returns the name's coverage, nil when it has
	// none, which is what entities.TLD.ClaimsRequiredAt takes for a name
	// never released.
	GetNameClaimsCoverage(ctx context.Context, name string) (*entities.NameClaimsCoverage, error)
	// DeleteNameClaimsCoverage removes the name's coverage; a name with
	// none is not an error.
	DeleteNameClaimsCoverage(ctx context.Context, name string) error
}
