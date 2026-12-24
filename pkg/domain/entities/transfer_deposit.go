package entities

import (
	"errors"
	"fmt"
	"time"
)

// A transfer in progress when an escrow deposit was made comes with the
// domain: its <rdeDomain:trnData> block (RFC 9022 §5.1.1.1) and the
// pendingTransfer status. Imported, it is a pending DomainTransfer like one
// requested here, which the losing registrar answers or the
// TransferApprovalLoop approves at its ActionDate. Nothing is approved by
// the import, and no poll message is queued for the request: both
// registrars were told by the registry the deposit comes from.
//
// A pendingTransfer status with no pending transfer behind it is never
// imported: nothing could end it. EndTransfer clears it.

// ErrDepositTransferNotImportable: a deposit's transfer block does not make
// a pending transfer of the domain. The message says why.
var ErrDepositTransferNotImportable = errors.New("the deposit's transfer cannot be imported")

// maxDepositTransferYears bounds the period read from a deposit's transfer
// block: no transfer extends a registration further.
const maxDepositTransferYears = 10

// DepositTransfer is a domain's transfer block as an escrow deposit holds
// it, with its registrars already mapped to registrars of this registry.
type DepositTransfer struct {
	// Status is trStatus.
	Status TransferStatus
	// RequestingClID is reRr, the registrar that requested the transfer (the
	// gaining one), and RequestedAt reDate.
	RequestingClID ClIDType
	RequestedAt    time.Time
	// ActingClID is acRr, the registrar that has to act on the request (the
	// domain's sponsor), and ActionDate acDate: when the transfer is approved
	// if nobody answers.
	ActingClID ClIDType
	ActionDate time.Time
	// ExpiryDate is exDate, the expiry the transfer gives the domain; zero
	// when the block has none, which is a transfer that changes no expiry.
	ExpiryDate time.Time
}

// PendingTransferFromDeposit is the pending transfer of d that b describes,
// or ErrDepositTransferNotImportable when b is not one: d is not
// pendingTransfer, b is not pending, a registrar or date is missing, the
// requester is d's sponsor, or the acting registrar is not (RFC 5731
// §3.2.4: while a transfer is pending, acID is the sponsor's). d is not
// changed.
//
// The period is not in a deposit. It is read from b's expiry: the whole
// number of years, from none to ten, that takes d's expiry nearest to it.
// On approval d's expiry is extended by that period, as for a transfer
// requested here.
func (d *Domain) PendingTransferFromDeposit(b DepositTransfer) (*DomainTransfer, error) {
	refuse := func(why string) (*DomainTransfer, error) {
		return nil, fmt.Errorf("%w: %s", ErrDepositTransferNotImportable, why)
	}
	switch {
	case !d.Status.PendingTransfer:
		return refuse("the domain is not pendingTransfer")
	case b.Status != TransferStatusPending:
		return refuse(fmt.Sprintf("the transfer is %q, not pending", b.Status))
	case b.RequestingClID == "":
		return refuse("no requesting registrar")
	case b.RequestingClID == d.ClID:
		return refuse("the requesting registrar is the domain's sponsor")
	case b.ActingClID != d.ClID:
		return refuse(fmt.Sprintf("the acting registrar %q is not the domain's sponsor", b.ActingClID))
	case b.RequestedAt.IsZero():
		return refuse("no request date")
	case b.ActionDate.IsZero():
		return refuse("no action date")
	}

	years, expiry := 0, d.ExpiryDate
	if !b.ExpiryDate.IsZero() {
		expiry = b.ExpiryDate
		nearest := absDuration(b.ExpiryDate.Sub(d.ExpiryDate))
		for y := 1; y <= maxDepositTransferYears; y++ {
			if gap := absDuration(b.ExpiryDate.Sub(d.ExpiryDate.AddDate(y, 0, 0))); gap < nearest {
				years, nearest = y, gap
			}
		}
	}
	return &DomainTransfer{
		DomainRoID:     d.RoID,
		DomainName:     d.Name,
		Status:         TransferStatusPending,
		RequestingClID: b.RequestingClID,
		RequestedAt:    b.RequestedAt,
		LosingClID:     d.ClID,
		ActingClID:     d.ClID,
		ActionDate:     b.ActionDate,
		Years:          years,
		ExpiryDate:     expiry,
	}, nil
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
