package entities

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Signed marks (ADR 0026 decision 7, RFC 9361 §5.2.2). A sunrise
// registration carries a Signed Mark Data file (SMD): a trademark record
// signed by a Trademark Validator, whose certificate ICANN's TMCH CA issued.
// The registry verifies it in eight steps, in the RFC's order. SignedMark is
// what was read from the file and Verify runs the steps; each step that can
// fail has its own refusal, so EPP, the UI and the documentation name the
// same reason.
//
// The domain decides; it does not parse. Reading the XML (step 1) and
// checking the XML signature against a public key (the mechanics of step 5)
// belong to the adapter that parses the file, which hands the result here
// as a SignedMark with a SignatureCheck.
var (
	// ErrSMDMalformed (step 1): the file did not parse, or lacks an ID, a
	// validity, a label, a certificate or a signature.
	ErrSMDMalformed = errors.New("the signed mark is malformed")
	// ErrSMDCertificateUntrusted (step 2): the validator's certificate was
	// not issued by a certificate of the TMCH CA bundle.
	ErrSMDCertificateUntrusted = errors.New("the signed mark's certificate was not issued by the TMCH CA")
	// ErrSMDCertificateNotValid (step 3): now is outside the certificate's
	// validity.
	ErrSMDCertificateNotValid = errors.New("the signed mark's certificate is not valid now")
	// ErrSMDCertificateRevoked (step 4): the certificate is on the TMCH CA's
	// revocation list.
	ErrSMDCertificateRevoked = errors.New("the signed mark's certificate has been revoked")
	// ErrSMDSignatureInvalid (step 5): the signature does not verify with
	// the certificate's key.
	ErrSMDSignatureInvalid = errors.New("the signed mark's signature is not valid")
	// ErrSMDNotValidYet and ErrSMDExpired (step 6): now is outside the
	// signed mark's own validity.
	ErrSMDNotValidYet = errors.New("the signed mark is not valid yet")
	ErrSMDExpired     = errors.New("the signed mark has expired")
	// ErrSMDRevoked (step 7): the signed mark is on the SMD revocation list.
	ErrSMDRevoked = errors.New("the signed mark has been revoked")
	// ErrSMDLabelMismatch (step 8): the name's label is not one of the
	// signed mark's labels.
	ErrSMDLabelMismatch = errors.New("the signed mark does not cover this label")
	// ErrTMVRevocationListInvalid: a certificate revocation list that does
	// not parse or was not signed by the TMCH CA.
	ErrTMVRevocationListInvalid = errors.New("invalid TMCH certificate revocation list")
	// ErrTMVRevocationListExpired: the stored certificate revocation list
	// is outside its own validity (thisUpdate to nextUpdate). A list past
	// its nextUpdate may be missing a revocation the CA has since
	// published, so nothing is verified against it.
	ErrTMVRevocationListExpired = errors.New("the TMCH certificate revocation list is outside its validity")
	// ErrSMDRevocationListStale: the stored SMD revocation list was
	// generated more than SMDRevocationListMaxAge ago. The Clearinghouse
	// publishes one at least daily, so a list this old may be missing a
	// revocation, and nothing is verified against it.
	ErrSMDRevocationListStale = errors.New("the SMD revocation list is too old to verify against")
)

// SignatureCheck verifies a parsed file's XML signature with the public key
// of cert. The parser that read the file supplies it.
type SignatureCheck interface {
	VerifySignature(cert *x509.Certificate) error
}

// SignedMark is a Signed Mark Data file as read.
type SignedMark struct {
	// ID is the <smd:id>, which the SMD revocation list is keyed by.
	ID        string
	NotBefore time.Time
	NotAfter  time.Time
	// Labels are the <mark:label> values: the labels the mark may be used
	// to register.
	Labels []string
	// Certificate is the validator's certificate, from the signature's
	// key info.
	Certificate *x509.Certificate
	// Signature checks the XML signature.
	Signature SignatureCheck
}

// SMDTrust is the Clearinghouse data a signed mark is verified against, as
// this registry stores it: the TMCH CA bundle, the CA's certificate
// revocation list and the SMD revocation list. All three must have been
// fetched.
type SMDTrust struct {
	Certificates *TMCHCertificates
	Revoked      *TMVRevocationList
	SMDRL        *SMDRevocationList
}

// Verify runs the eight steps of RFC 9361 §5.2.2 for a registration of
// label at now, and returns the first refusal. Trust data that was never
// fetched is ErrTMCHDataMissing: a registry that cannot check does not
// admit.
func (m *SignedMark) Verify(trust SMDTrust, label string, now time.Time) error {
	if trust.Certificates == nil || trust.Revoked == nil || trust.SMDRL == nil {
		return fmt.Errorf("%w: the signed mark cannot be verified", ErrTMCHDataMissing)
	}
	// 1. The file is a signed mark.
	if m == nil || strings.TrimSpace(m.ID) == "" || m.NotBefore.IsZero() || m.NotAfter.IsZero() ||
		len(m.Labels) == 0 || m.Certificate == nil || m.Signature == nil {
		return ErrSMDMalformed
	}
	// 2. The certificate was issued by the TMCH CA: by a certificate of the
	// bundle that is itself within its validity. A bundle fetched while
	// valid can expire in storage, and a signature check does not look at
	// the signer's dates.
	if !trust.Certificates.ValidAt(now) {
		return ErrTMCHCertificatesExpired
	}
	issuers, err := trust.Certificates.parsed()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(issuers, func(ca *x509.Certificate) bool {
		return !now.Before(ca.NotBefore) && now.Before(ca.NotAfter) && m.Certificate.CheckSignatureFrom(ca) == nil
	})
	if i < 0 {
		return ErrSMDCertificateUntrusted
	}
	issuer := issuers[i]
	// 3. The certificate is within its validity.
	if now.Before(m.Certificate.NotBefore) || !now.Before(m.Certificate.NotAfter) {
		return fmt.Errorf("%w: valid %s to %s", ErrSMDCertificateNotValid, m.Certificate.NotBefore.UTC().Format(time.RFC3339), m.Certificate.NotAfter.UTC().Format(time.RFC3339))
	}
	// 4. The certificate has not been revoked, by the list of the CA that
	// issued it: another CA's list not naming the serial says nothing.
	// The list is checked against the clock here as well as when it was
	// stored: a list can pass its nextUpdate in storage.
	if !trust.Revoked.ValidAt(now) {
		return fmt.Errorf("%w: issued %s, next due %s", ErrTMVRevocationListExpired, trust.Revoked.GeneratedAt.UTC().Format(time.RFC3339), trust.Revoked.NextUpdate.UTC().Format(time.RFC3339))
	}
	if trust.Revoked.Issuer != certificateFingerprint(issuer) {
		return fmt.Errorf("%w: no revocation list from the CA that issued the signed mark's certificate", ErrTMCHDataMissing)
	}
	if trust.Revoked.Revoked(m.Certificate.SerialNumber.Text(16)) {
		return ErrSMDCertificateRevoked
	}
	// 5. The signature verifies with the certificate's key.
	if err := m.Signature.VerifySignature(m.Certificate); err != nil {
		return fmt.Errorf("%w: %w", ErrSMDSignatureInvalid, err)
	}
	// 6. The signed mark is within its own validity.
	if now.Before(m.NotBefore) {
		return fmt.Errorf("%w: from %s", ErrSMDNotValidYet, m.NotBefore.UTC().Format(time.RFC3339))
	}
	if !now.Before(m.NotAfter) {
		return fmt.Errorf("%w: on %s", ErrSMDExpired, m.NotAfter.UTC().Format(time.RFC3339))
	}
	// 7. The signed mark has not been revoked, by a list recent enough to
	// say so: the list carries no expiry of its own, so its age is bounded
	// here.
	if !trust.SMDRL.CurrentAt(now) {
		return fmt.Errorf("%w: generated %s", ErrSMDRevocationListStale, trust.SMDRL.GeneratedAt.UTC().Format(time.RFC3339))
	}
	if trust.SMDRL.Revoked(m.ID) {
		return ErrSMDRevoked
	}
	// 8. The label is one of the mark's.
	label = strings.ToLower(strings.TrimSpace(label))
	if !slices.ContainsFunc(m.Labels, func(l string) bool { return strings.ToLower(strings.TrimSpace(l)) == label }) {
		return fmt.Errorf("%w: %s", ErrSMDLabelMismatch, label)
	}
	return nil
}

// certificateFingerprint is the SHA-256 of a certificate, in hexadecimal.
func certificateFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// parsed returns the bundle's certificates as parsed.
func (c *TMCHCertificates) parsed() ([]*x509.Certificate, error) {
	out := make([]*x509.Certificate, 0, len(c.Certificates))
	for _, stored := range c.Certificates {
		block, _ := pem.Decode([]byte(stored.PEM))
		if block == nil {
			return nil, fmt.Errorf("%w: %s", ErrTMCHCertificateInvalid, stored.Subject)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrTMCHCertificateInvalid, err)
		}
		out = append(out, cert)
	}
	return out, nil
}

// TMCHSetCRL names the fourth TMCH data set: the TMCH CA's certificate
// revocation list, which says which validator certificates no longer count
// (RFC 9361 §5.2.2 step 4). It is a different list from the SMD revocation
// list, which names signed marks.
const TMCHSetCRL = "crl"

// EventTMCHCRLRefreshed is the outbox event for a replaced revocation list.
const EventTMCHCRLRefreshed = "tmch.crl.refreshed"

// TMVRevocationList is the TMCH CA's certificate revocation list as issued
// at GeneratedAt (the CRL's thisUpdate) and fetched at FetchedAt from
// Source: the serial numbers of the revoked certificates, in order, in
// lower-case hexadecimal as TMCHCertificate.SerialNumber writes them.
type TMVRevocationList struct {
	// Issuer is the SHA-256 fingerprint, in hexadecimal, of the CA
	// certificate that signed the list. The list speaks only for
	// certificates that CA issued.
	Issuer      string
	Serials     []string
	GeneratedAt time.Time
	// NextUpdate is when the CA said it would issue the next list.
	NextUpdate time.Time
	FetchedAt  time.Time
	Source     string
}

// NewTMVRevocationList reads a certificate revocation list, PEM or DER, and
// keeps it only if a certificate of the TMCH CA bundle signed it
// (ErrTMVRevocationListInvalid otherwise): a list anyone could have written
// must not be able to revoke, or by omission un-revoke, a certificate.
func NewTMVRevocationList(crl []byte, ca *TMCHCertificates, source string, now time.Time) (*TMVRevocationList, error) {
	if ca == nil {
		return nil, fmt.Errorf("%w: %s", ErrTMCHDataMissing, TMCHSetCertificates)
	}
	if block, _ := pem.Decode(crl); block != nil {
		crl = block.Bytes
	}
	list, err := x509.ParseRevocationList(crl)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTMVRevocationListInvalid, err)
	}
	issuers, err := ca.parsed()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(issuers, func(issuer *x509.Certificate) bool { return list.CheckSignatureFrom(issuer) == nil })
	if i < 0 {
		return nil, fmt.Errorf("%w: not signed by the TMCH CA", ErrTMVRevocationListInvalid)
	}
	// A list with no nextUpdate could never be told to be out of date, and
	// one already outside its validity is not worth storing.
	if list.NextUpdate.IsZero() {
		return nil, fmt.Errorf("%w: no nextUpdate", ErrTMVRevocationListInvalid)
	}
	if now.Before(list.ThisUpdate) || !now.Before(list.NextUpdate) {
		return nil, fmt.Errorf("%w: issued %s, next due %s", ErrTMVRevocationListExpired, list.ThisUpdate.UTC().Format(time.RFC3339), list.NextUpdate.UTC().Format(time.RFC3339))
	}
	serials := make([]string, 0, len(list.RevokedCertificateEntries))
	for _, e := range list.RevokedCertificateEntries {
		serials = append(serials, e.SerialNumber.Text(16))
	}
	sort.Strings(serials)
	return &TMVRevocationList{Issuer: certificateFingerprint(issuers[i]), Serials: slices.Compact(serials), GeneratedAt: list.ThisUpdate.UTC(), NextUpdate: list.NextUpdate.UTC(), FetchedAt: now.UTC(), Source: source}, nil
}

// Holds reports whether the bundle has the CA certificate with this SHA-256
// fingerprint (hexadecimal), which is how a revocation list names its
// issuer.
func (c *TMCHCertificates) Holds(fingerprint string) bool {
	certs, err := c.parsed()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(certs, func(cert *x509.Certificate) bool { return certificateFingerprint(cert) == fingerprint })
}

// Supersedes reports whether the list should replace the stored one, given
// the CA bundle as stored now. From the same CA it is the later list that
// counts, so a mirror behind the one last read never brings back
// certificates since revoked. From another CA the dates say nothing (each CA
// dates its own lists), and the list replaces the stored one whenever the
// bundle holds its issuer: after a CA rollover the old CA's list would
// refuse every mark the new CA's validators sign. A list whose issuer the
// bundle does not hold is ErrTMVRevocationListInvalid.
func (l *TMVRevocationList) Supersedes(stored *TMVRevocationList, ca *TMCHCertificates) (bool, error) {
	if stored == nil {
		return true, nil
	}
	if stored.Issuer == l.Issuer {
		status, was := l.Status(), stored.Status()
		return status.Supersedes(&was), nil
	}
	if ca == nil || !ca.Holds(l.Issuer) {
		return false, fmt.Errorf("%w: its issuer is not in the TMCH CA bundle", ErrTMVRevocationListInvalid)
	}
	return true, nil
}

// ValidAt reports whether now is within the list's validity: from its
// thisUpdate until its nextUpdate.
func (l *TMVRevocationList) ValidAt(now time.Time) bool {
	return !now.Before(l.GeneratedAt) && !l.NextUpdate.IsZero() && now.Before(l.NextUpdate)
}

// Revoked reports whether the certificate with this serial number
// (hexadecimal) is on the list.
func (l *TMVRevocationList) Revoked(serial string) bool {
	serial = strings.ToLower(strings.TrimSpace(serial))
	i := sort.SearchStrings(l.Serials, serial)
	return i < len(l.Serials) && l.Serials[i] == serial
}

// Status describes the list for the freshness report. ExpiresAt is the
// list's nextUpdate: past it, the list is stale by the CA's own word.
func (l *TMVRevocationList) Status() TMCHSetStatus {
	next := l.NextUpdate
	return TMCHSetStatus{Set: TMCHSetCRL, GeneratedAt: l.GeneratedAt, FetchedAt: l.FetchedAt, Source: l.Source, Entries: len(l.Serials), ExpiresAt: &next}
}
