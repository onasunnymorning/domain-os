package entities

import (
	"errors"
	"fmt"
	"time"
)

// The trademark record (ADR 0026 decision 6): what a rights-protected
// registration rested on. One per domain or application. It is the audit
// trail of why the registration was allowed, the queue the report to the
// Clearinghouse's database (the LORDN, RFC 9361 §5.2.3.3 and §5.3.3) is
// drawn from, and the source for the UI and the metrics. The signed mark
// itself is not kept here; where it is kept is the phase's RetainMarks.

var (
	// ErrInvalidTrademarkRecord: a record that does not hold together.
	ErrInvalidTrademarkRecord = errors.New("invalid trademark record")
	// ErrTrademarkRecordNotFound: no record for the domain or application.
	ErrTrademarkRecordNotFound = errors.New("trademark record not found")
	// ErrTrademarkRecordExists: the domain or application already has a
	// record. A registration rests on one piece of evidence.
	ErrTrademarkRecordExists = errors.New("the domain or application already has a trademark record")
)

// TrademarkReportDeadline is how long after a registration its report is
// due at the Clearinghouse's database (RFC 9361 §5.2.3.3).
const TrademarkReportDeadline = 26 * time.Hour

// TrademarkRecordKind is which mechanism the registration went through.
type TrademarkRecordKind string

const (
	// TrademarkRecordSunrise: registered on a signed mark.
	TrademarkRecordSunrise TrademarkRecordKind = "sunrise"
	// TrademarkRecordClaims: registered on an accepted claims notice.
	TrademarkRecordClaims TrademarkRecordKind = "claims"
)

// TrademarkReportingState is where the record stands toward the
// Clearinghouse's database.
type TrademarkReportingState string

const (
	// TrademarkReportingWaiting: nothing is registered yet (an application
	// not allocated), so there is nothing to report.
	TrademarkReportingWaiting TrademarkReportingState = "waiting"
	// TrademarkReportingPending: registered, not yet reported.
	TrademarkReportingPending TrademarkReportingState = "pending"
	// TrademarkReportingReported: included in an upload.
	TrademarkReportingReported TrademarkReportingState = "reported"
)

// TrademarkRecord is the evidence behind one rights-protected registration.
type TrademarkRecord struct {
	ID   int64               `json:"id"`
	Kind TrademarkRecordKind `json:"kind"`
	Name DomainName          `json:"name"`
	// ClID is the registrar that sent the evidence.
	ClID      ClIDType `json:"clID"`
	PhaseName ClIDType `json:"phaseName,omitempty"`
	// ApplicationID is the application the evidence came with, when it
	// came with one; DomainRoID the domain, once there is one.
	ApplicationID RoidType `json:"applicationID,omitempty"`
	DomainRoID    RoidType `json:"domainRoID,omitempty"`

	// Sunrise: the signed mark's ID and validity.
	SMDID        string     `json:"smdID,omitempty"`
	SMDNotBefore *time.Time `json:"smdNotBefore,omitempty"`
	SMDNotAfter  *time.Time `json:"smdNotAfter,omitempty"`
	// Claims: the notice's ID, expiry and acceptance time.
	NoticeID         string     `json:"noticeID,omitempty"`
	NoticeNotAfter   *time.Time `json:"noticeNotAfter,omitempty"`
	NoticeAcceptedAt *time.Time `json:"noticeAcceptedAt,omitempty"`

	// VerifiedAt is when the registry verified the evidence.
	VerifiedAt time.Time `json:"verifiedAt"`
	// RegisteredAt is when the domain was registered; nil while the record
	// belongs to an application only.
	RegisteredAt *time.Time `json:"registeredAt,omitempty"`

	Reporting  TrademarkReportingState `json:"reporting"`
	ReportedAt *time.Time              `json:"reportedAt,omitempty"`
}

func newTrademarkRecord(kind TrademarkRecordKind, name, clid string, phase *Phase, verifiedAt time.Time) (*TrademarkRecord, error) {
	dn, err := NewDomainName(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTrademarkRecord, err)
	}
	c, err := NewClIDType(clid)
	if err != nil {
		return nil, fmt.Errorf("%w: registrar: %w", ErrInvalidTrademarkRecord, err)
	}
	r := &TrademarkRecord{Kind: kind, Name: *dn, ClID: c, VerifiedAt: verifiedAt.UTC(), Reporting: TrademarkReportingWaiting}
	if phase != nil && phase.Type == PhaseTypeLaunch {
		r.PhaseName = phase.Name
	}
	return r, nil
}

// NewSunriseTrademarkRecord records that name was admitted in phase on the
// signed mark, verified at verifiedAt.
func NewSunriseTrademarkRecord(mark *SignedMark, name, clid string, phase *Phase, verifiedAt time.Time) (*TrademarkRecord, error) {
	if mark == nil || mark.ID == "" {
		return nil, fmt.Errorf("%w: no signed mark", ErrInvalidTrademarkRecord)
	}
	r, err := newTrademarkRecord(TrademarkRecordSunrise, name, clid, phase, verifiedAt)
	if err != nil {
		return nil, err
	}
	notBefore, notAfter := mark.NotBefore.UTC(), mark.NotAfter.UTC()
	r.SMDID, r.SMDNotBefore, r.SMDNotAfter = mark.ID, &notBefore, &notAfter
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

// NewClaimsTrademarkRecord records that name was admitted in phase on the
// accepted notice, verified at verifiedAt.
func NewClaimsTrademarkRecord(notice ClaimsNotice, name, clid string, phase *Phase, verifiedAt time.Time) (*TrademarkRecord, error) {
	if notice.ID == "" {
		return nil, fmt.Errorf("%w: no claims notice", ErrInvalidTrademarkRecord)
	}
	r, err := newTrademarkRecord(TrademarkRecordClaims, name, clid, phase, verifiedAt)
	if err != nil {
		return nil, err
	}
	notAfter, accepted := notice.NotAfter.UTC(), notice.AcceptedAt.UTC()
	r.NoticeID, r.NoticeNotAfter, r.NoticeAcceptedAt = notice.ID, &notAfter, &accepted
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

// Covers reports whether the record is the evidence for a registration of
// name by clid in phase: a registration is made on the evidence verified
// for it, never on another's.
func (r *TrademarkRecord) Covers(name DomainName, clid ClIDType, phase *Phase) bool {
	return r != nil && phase != nil && r.Name == name && r.ClID == clid && r.PhaseName == phase.Name
}

// ForApplication ties the record to the application its evidence came with.
func (r *TrademarkRecord) ForApplication(id RoidType) error {
	if err := id.Validate(); err != nil {
		return fmt.Errorf("%w: application ID: %w", ErrInvalidTrademarkRecord, err)
	}
	r.ApplicationID = id
	return nil
}

// Registered records that the domain with this ROID was registered on the
// evidence at registeredAt. From then the report is due (ReportDueAt).
func (r *TrademarkRecord) Registered(domainRoID RoidType, registeredAt time.Time) error {
	if err := domainRoID.Validate(); err != nil {
		return fmt.Errorf("%w: domain ROID: %w", ErrInvalidTrademarkRecord, err)
	}
	if r.RegisteredAt != nil {
		return fmt.Errorf("%w: already registered as %s", ErrInvalidTrademarkRecord, r.DomainRoID)
	}
	if registeredAt.IsZero() {
		return fmt.Errorf("%w: no registration time", ErrInvalidTrademarkRecord)
	}
	at := registeredAt.UTC()
	r.DomainRoID, r.RegisteredAt, r.Reporting = domainRoID, &at, TrademarkReportingPending
	return nil
}

// ReportDueAt is when the report is due at the Clearinghouse's database;
// false while nothing is registered.
func (r *TrademarkRecord) ReportDueAt() (time.Time, bool) {
	if r.RegisteredAt == nil {
		return time.Time{}, false
	}
	return r.RegisteredAt.Add(TrademarkReportDeadline), true
}

// ReportOverdueAt reports whether the report is due and has not been made.
func (r *TrademarkRecord) ReportOverdueAt(now time.Time) bool {
	due, ok := r.ReportDueAt()
	return ok && r.Reporting == TrademarkReportingPending && now.After(due)
}

// Reported records that the record went out in an upload at reportedAt.
func (r *TrademarkRecord) Reported(reportedAt time.Time) error {
	if r.Reporting != TrademarkReportingPending {
		return fmt.Errorf("%w: reporting is %s, not pending", ErrInvalidTrademarkRecord, r.Reporting)
	}
	if reportedAt.IsZero() {
		return fmt.Errorf("%w: no report time", ErrInvalidTrademarkRecord)
	}
	at := reportedAt.UTC()
	r.Reporting, r.ReportedAt = TrademarkReportingReported, &at
	return nil
}

// Validate checks the record holds together: a known kind with the
// evidence of that kind and no other, a name and a registrar.
func (r *TrademarkRecord) Validate() error {
	if err := r.Name.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidTrademarkRecord, err)
	}
	if err := r.ClID.Validate(); err != nil {
		return fmt.Errorf("%w: registrar: %w", ErrInvalidTrademarkRecord, err)
	}
	// Evidence of a kind is whole or absent: an ID with both its times, none
	// of them zero. A half-filled set is neither, and is refused either way.
	hasMark := r.SMDID != "" || r.SMDNotBefore != nil || r.SMDNotAfter != nil
	hasNotice := r.NoticeID != "" || r.NoticeNotAfter != nil || r.NoticeAcceptedAt != nil
	switch r.Kind {
	case TrademarkRecordSunrise:
		if hasNotice {
			return fmt.Errorf("%w: a sunrise record holds a signed mark and no notice", ErrInvalidTrademarkRecord)
		}
		if r.SMDID == "" || !timeSet(r.SMDNotBefore) || !timeSet(r.SMDNotAfter) {
			return fmt.Errorf("%w: a sunrise record holds a signed mark's ID and validity", ErrInvalidTrademarkRecord)
		}
		if !r.SMDNotBefore.Before(*r.SMDNotAfter) {
			return fmt.Errorf("%w: the signed mark's validity ends before it starts", ErrInvalidTrademarkRecord)
		}
	case TrademarkRecordClaims:
		if hasMark {
			return fmt.Errorf("%w: a claims record holds a notice and no signed mark", ErrInvalidTrademarkRecord)
		}
		if r.NoticeID == "" || !timeSet(r.NoticeNotAfter) || !timeSet(r.NoticeAcceptedAt) {
			return fmt.Errorf("%w: a claims record holds a notice's ID, expiry and acceptance time", ErrInvalidTrademarkRecord)
		}
	default:
		return fmt.Errorf("%w: kind %q", ErrInvalidTrademarkRecord, r.Kind)
	}
	if r.VerifiedAt.IsZero() {
		return fmt.Errorf("%w: not verified", ErrInvalidTrademarkRecord)
	}
	switch r.Reporting {
	case TrademarkReportingWaiting, TrademarkReportingPending, TrademarkReportingReported:
	default:
		return fmt.Errorf("%w: reporting state %q", ErrInvalidTrademarkRecord, r.Reporting)
	}
	// A registered record names its domain, and only a registered one
	// does; a reported record says when, and only a reported one does.
	if (r.RegisteredAt == nil) != (r.DomainRoID == "") {
		return fmt.Errorf("%w: a registered record names its domain, and no other does", ErrInvalidTrademarkRecord)
	}
	if r.DomainRoID != "" {
		if err := r.DomainRoID.Validate(); err != nil {
			return fmt.Errorf("%w: domain: %w", ErrInvalidTrademarkRecord, err)
		}
	}
	if r.RegisteredAt != nil && r.RegisteredAt.IsZero() {
		return fmt.Errorf("%w: no registration time", ErrInvalidTrademarkRecord)
	}
	if r.ReportedAt != nil && r.ReportedAt.IsZero() {
		return fmt.Errorf("%w: no report time", ErrInvalidTrademarkRecord)
	}
	if (r.ReportedAt != nil) != (r.Reporting == TrademarkReportingReported) {
		return fmt.Errorf("%w: a reported record says when it was reported, and no other does", ErrInvalidTrademarkRecord)
	}
	if (r.RegisteredAt == nil) != (r.Reporting == TrademarkReportingWaiting) {
		return fmt.Errorf("%w: reporting %s does not fit its registration", ErrInvalidTrademarkRecord, r.Reporting)
	}
	return nil
}

// timeSet reports whether t points at an instant that is not the zero time.
func timeSet(t *time.Time) bool { return t != nil && !t.IsZero() }
