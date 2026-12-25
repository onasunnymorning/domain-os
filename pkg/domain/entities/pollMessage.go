package entities

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrPollMessageNotFound: an acknowledgement of a message that is not in
// the registrar's queue (RFC 5730 §2.9.2.3: 2303). Another registrar's
// message is not in it.
var ErrPollMessageNotFound = errors.New("no such message in the registrar's queue")

// PollMessage is a service message in a registrar's queue (RFC 5730
// §2.9.2.3). A registrar reads the oldest with <poll op="req"> and removes
// it with <poll op="ack">. A message belongs to one registrar, and is seen
// and acknowledged only by it (ADR 0006).
type PollMessage struct {
	// ID is the message's identifier (<msgQ id>), increasing in the order
	// messages are queued.
	ID int64
	// ClID is the registrar whose queue it is in.
	ClID ClIDType
	// CreatedAt is when it was queued (<qDate>).
	CreatedAt time.Time
	// Message is its human-readable text (<msg>).
	Message string
	// Transfer is the transfer the message is about, as it stood when the
	// message was queued: its <domain:trnData>. Nil for a message about
	// something else, such as a lapsed restore, which is its text alone.
	Transfer *DomainTransfer
	// Application is the launch application the message is about, as it
	// stood when the message was queued: its <launch:infData> (RFC 8334
	// §3.1.2; ADR 0024 §3). Nil for a message about something else.
	Application *LaunchApplication
}

// Poll message texts, by what the transfer has become.
const (
	PollMsgTransferRequested       = "Transfer requested"
	PollMsgTransferApproved        = "Transfer approved"
	PollMsgTransferRejected        = "Transfer rejected"
	PollMsgTransferCancelled       = "Transfer cancelled"
	PollMsgTransferServerApproved  = "Transfer approved by the registry"
	PollMsgTransferServerCancelled = "Transfer cancelled by the registry"
)

// NewTransferPollMessages returns the messages a step of transfer t queues:
// one for each of its two registrars that did not take the step. actor is
// the registrar that did, or empty when the registry did, in which case
// both are told. t is copied as it stands. contacts is what an approval did
// about the domain's contacts, nil otherwise: the gaining registrar's
// message says which contacts it now holds and which roles were cleared
// (TransferContactPlan.PollNote; ADR 0006, amended 2026-12-25). What the
// approval did about hosts is known only inside the write: the store adds
// it there (AddTransferHostNote).
func NewTransferPollMessages(t *DomainTransfer, actor ClIDType, now time.Time, contacts *TransferContactPlan) []*PollMessage {
	var text string
	switch t.Status {
	case TransferStatusPending:
		text = PollMsgTransferRequested
	case TransferStatusClientApproved:
		text = PollMsgTransferApproved
	case TransferStatusClientRejected:
		text = PollMsgTransferRejected
	case TransferStatusClientCancelled:
		text = PollMsgTransferCancelled
	case TransferStatusServerApproved:
		text = PollMsgTransferServerApproved
	case TransferStatusServerCancelled:
		text = PollMsgTransferServerCancelled
	}
	var out []*PollMessage
	for _, to := range []ClIDType{t.LosingClID, t.RequestingClID} {
		if to == actor {
			continue
		}
		msg := text
		if to == t.RequestingClID && t.Status.IsApproved() {
			msg += contacts.PollNote()
		}
		snapshot := *t
		out = append(out, &PollMessage{ClID: to, CreatedAt: now, Message: msg, Transfer: &snapshot})
	}
	return out
}

// maxHostsInTransferNote is how many hosts a transfer's poll message names:
// a domain can have any number of hosts under it, and a message is read by
// a person.
const maxHostsInTransferNote = 20

// TransferHostPollNote is what the losing registrar's poll message says
// about its hosts on an approved transfer: the names in stripped, hosts at
// or under the domain that it still holds and that no longer have
// addresses, because the addresses went with the domain to the gaining
// registrar's host of the same name (PlanTransferHosts: a step with
// TakeAddresses). The names are sorted, and past maxHostsInTransferNote
// counted instead of named. Empty when stripped is.
func TransferHostPollNote(stripped []DomainName) string {
	if len(stripped) == 0 {
		return ""
	}
	names := make([]string, len(stripped))
	for i, n := range stripped {
		names[i] = n.String()
	}
	slices.Sort(names)
	var more string
	if extra := len(names) - maxHostsInTransferNote; extra > 0 {
		names = names[:maxHostsInTransferNote]
		more = fmt.Sprintf(" and %d more", extra)
	}
	return "; addresses removed from your hosts: " + strings.Join(names, ", ") + more
}

// AddTransferHostNote adds TransferHostPollNote(stripped) to the message
// in msgs for the losing registrar of the approved transfer t, and to no
// other. The store that writes the approval calls it once the hosts are
// written and before the messages are queued, with the hosts it took
// addresses from: an address taken, not a step planned, since a host that
// had none lost none. The losing registrar has a message only when it did
// not approve the transfer itself (NewTransferPollMessages); when it did,
// msgs is unchanged.
func AddTransferHostNote(msgs []*PollMessage, t *DomainTransfer, stripped []DomainName) {
	note := TransferHostPollNote(stripped)
	if note == "" || !t.Status.IsApproved() {
		return
	}
	for _, m := range msgs {
		if m.ClID == t.LosingClID && m.Transfer != nil {
			m.Message += note
		}
	}
}

// PollMsgRestoreLapsed begins the message a registrar gets when its
// restore request lapses (NewRestoreLapsedPollMessage).
const PollMsgRestoreLapsed = "Restore lapsed"

// NewRestoreLapsedPollMessage returns the message for d's sponsor when the
// registry reverts its lapsed restore (Domain.RevertRestore): the restore
// report was not sent by deadline. It says where the domain now stands, d as
// reverted: back in its redemption period, so a restore can be requested
// again, or past it, waiting to be purged. RFC 3915 defines no poll data,
// so the message is text alone.
func NewRestoreLapsedPollMessage(d *Domain, deadline, now time.Time) *PollMessage {
	text := fmt.Sprintf("%s: no restore report for %s by %s", PollMsgRestoreLapsed, d.Name, deadline.UTC().Format(time.RFC3339))
	if now.Before(d.RGPStatus.RedemptionPeriodEnd) {
		text += fmt.Sprintf("; it is back in its redemption period until %s, and a restore can be requested again",
			d.RGPStatus.RedemptionPeriodEnd.UTC().Format(time.RFC3339))
	} else {
		text += fmt.Sprintf("; its redemption period has ended, and it is purged after %s", d.RGPStatus.PurgeDate.UTC().Format(time.RFC3339))
	}
	return &PollMessage{ClID: d.ClID, CreatedAt: now, Message: text}
}

// Poll message texts, by what an application has become (RFC 8334 §2.4).
const (
	PollMsgApplicationValidated = "Application validated"
	PollMsgApplicationInvalid   = "Application invalid"
	PollMsgApplicationAllocated = "Application allocated"
	PollMsgApplicationRejected  = "Application rejected"
)

// NewApplicationPollMessage returns the message the applicant gets when the
// operator moves its application to a new status: the text for that status,
// with the reason when there is one, and the application as it stands, for
// <launch:infData>. a is copied as it stands.
func NewApplicationPollMessage(a *LaunchApplication, now time.Time) *PollMessage {
	var text string
	switch a.Status {
	case ApplicationStatusPendingAllocation:
		text = PollMsgApplicationValidated
	case ApplicationStatusInvalid:
		text = PollMsgApplicationInvalid
	case ApplicationStatusAllocated:
		text = PollMsgApplicationAllocated
	case ApplicationStatusRejected:
		text = PollMsgApplicationRejected
	default:
		text = "Application " + string(a.Status)
	}
	text += " for " + a.Name.String()
	if a.Reason != "" && (a.Status == ApplicationStatusInvalid || a.Status == ApplicationStatusRejected) {
		text += ": " + a.Reason
	}
	return &PollMessage{ClID: a.ClID, CreatedAt: now, Message: text, Application: a.DeepCopy()}
}
