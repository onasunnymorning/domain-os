package entities

import (
	"errors"
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"
	"time"
)

// Claims notices (ADR 0026 decision 7, RFC 9361 §5.3.2). A registration of
// a label under claims carries the notice the registrant accepted: its ID,
// when it expires and when it was accepted. The registry checks all three;
// it never fetches the notice itself (TMCH Requirements §3.3.2).
//
// Each check that can fail has its own refusal, so EPP, the UI and the
// documentation name the same reason.
var (
	// ErrClaimsNoticeRequired: the label is under claims and the
	// registration carries no notice.
	ErrClaimsNoticeRequired = errors.New("the label is under claims; the registration needs an accepted claims notice")
	// ErrClaimsNoticeMalformed: the notice ID is not a checksum and a
	// notice number, or a time is missing.
	ErrClaimsNoticeMalformed = errors.New("the claims notice is malformed")
	// ErrClaimsNoticeChecksum: the notice ID's checksum does not match the
	// label and the expiry given, so the notice is for another name or was
	// altered.
	ErrClaimsNoticeChecksum = errors.New("the claims notice is not for this label")
	// ErrClaimsNoticeExpired: the notice's notAfter has passed.
	ErrClaimsNoticeExpired = errors.New("the claims notice has expired")
	// ErrClaimsNoticeAcceptedInFuture: the acceptance time is ahead of the
	// registry's clock.
	ErrClaimsNoticeAcceptedInFuture = errors.New("the claims notice was accepted in the future")
	// ErrClaimsNoticeAcceptanceTooOld: the notice was accepted longer ago
	// than the round allows (RPMRuleset.AcceptanceCutoff).
	ErrClaimsNoticeAcceptanceTooOld = errors.New("the claims notice was accepted too long ago")
	// ErrRegistrarNotTMCHTested: a registration under claims from a
	// registrar that has not completed TMCH integration testing (TMCH
	// Requirements §1.4).
	ErrRegistrarNotTMCHTested = errors.New("the registrar has not completed TMCH integration testing")
)

// ClaimsGracePeriod is how long after a label joins the DNL list a
// registration of it is accepted without a notice (RFC 9361 §5.3.2): a
// registrar working from yesterday's list could not have shown one.
const ClaimsGracePeriod = 24 * time.Hour

// claimsNoticeChecksumLength is the length of the checksum that leads a
// notice ID: a CRC32 in eight hexadecimal digits.
const claimsNoticeChecksumLength = 8

// ClaimsNotice is the claims notice a registration carries, as RFC 8334
// §2.6.3 sends it in <launch:notice>.
type ClaimsNotice struct {
	// ID is the notice ID (TCNID): eight hexadecimal digits of checksum,
	// then the Clearinghouse's notice number.
	ID string `json:"id"`
	// NotAfter is when the notice expires.
	NotAfter time.Time `json:"notAfter"`
	// AcceptedAt is when the registrant accepted it.
	AcceptedAt time.Time `json:"acceptedAt"`
}

// ClaimsNoticeChecksum is the checksum a notice ID for label must lead
// with: the CRC32 of the label, the expiry as Unix seconds and the notice
// number, written one after the other (RFC 9361 §6.1).
func ClaimsNoticeChecksum(label string, notAfter time.Time, noticeNumber string) string {
	sum := crc32.ChecksumIEEE([]byte(strings.ToLower(label) + strconv.FormatInt(notAfter.Unix(), 10) + noticeNumber))
	return fmt.Sprintf("%08x", sum)
}

// Verify checks the notice for a registration of label received at now,
// under the round's rules, in the order of RFC 9361 §5.3.2: the ID is well
// formed (ErrClaimsNoticeMalformed), its checksum matches the label and the
// expiry (ErrClaimsNoticeChecksum), the notice has not expired
// (ErrClaimsNoticeExpired), and it was accepted, not in the future
// (ErrClaimsNoticeAcceptedInFuture) and not longer ago than the round
// allows (ErrClaimsNoticeAcceptanceTooOld).
func (n ClaimsNotice) Verify(ruleset RPMRuleset, label string, now time.Time) error {
	id := strings.ToLower(strings.TrimSpace(n.ID))
	if len(id) <= claimsNoticeChecksumLength || n.NotAfter.IsZero() || n.AcceptedAt.IsZero() {
		return ErrClaimsNoticeMalformed
	}
	checksum, number := id[:claimsNoticeChecksumLength], id[claimsNoticeChecksumLength:]
	if _, err := strconv.ParseUint(checksum, 16, 32); err != nil {
		return fmt.Errorf("%w: the ID does not start with a checksum", ErrClaimsNoticeMalformed)
	}
	if strings.TrimLeft(number, "0123456789") != "" {
		return fmt.Errorf("%w: the notice number is not a number", ErrClaimsNoticeMalformed)
	}
	if checksum != ClaimsNoticeChecksum(label, n.NotAfter, number) {
		return ErrClaimsNoticeChecksum
	}
	if !now.Before(n.NotAfter) {
		return fmt.Errorf("%w: on %s", ErrClaimsNoticeExpired, n.NotAfter.UTC().Format(time.RFC3339))
	}
	if n.AcceptedAt.After(now) {
		return ErrClaimsNoticeAcceptedInFuture
	}
	if cutoff := ruleset.AcceptanceCutoff(now); n.AcceptedAt.Before(cutoff) {
		return fmt.Errorf("%w: on %s, before %s", ErrClaimsNoticeAcceptanceTooOld, n.AcceptedAt.UTC().Format(time.RFC3339), cutoff.UTC().Format(time.RFC3339))
	}
	return nil
}
