package queries

import (
	"errors"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var (
	ErrInvalidTimeFormat = errors.New("invalid time format, expected yyyy-mm-dd or RFC3339")
)

// ExpiringDomainsQuery represents a query to get a list of expiring domains.
type ExpiringDomainsQuery struct {
	Before time.Time
	ClID   entities.ClIDType
	TLD    entities.DomainName
	// PageSize caps the number of results returned per page. Zero means the
	// caller's default applies.
	PageSize int
	// Held says what to do with the domains of a registrar whose expiry
	// processing is held (ADR 0028): the zero value lists them with the
	// rest.
	Held entities.HeldFilter
}

// NewExpiringDomainsQuery creates a new instance of ExpiringDomainsQuery. It will return an error if the ClID or date are invalid. It expects date to be in dd-mm-yyyy format. Both date and clid can be empty strings ("").
func NewExpiringDomainsQuery(clid, date, tld string) (*ExpiringDomainsQuery, error) {
	validatedDate, err := parseTimeDefault(date)
	if err != nil {
		return nil, errors.Join(ErrInvalidTimeFormat, err)
	}
	validatedClID, err := parseClID(clid)
	if err != nil {
		return nil, err
	}
	validatedTLD, err := parseTld(tld)
	if err != nil {
		return nil, err
	}
	return &ExpiringDomainsQuery{
		Before: validatedDate,
		ClID:   validatedClID,
		TLD:    *validatedTLD,
	}, nil
}
