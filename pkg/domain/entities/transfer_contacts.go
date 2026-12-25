package entities

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TransferContactIDPrefix begins the ID of a contact the registry made for
// the gaining registrar of a transfer (NewTransferContactID).
const TransferContactIDPrefix = "RY-"

// The roles a domain refers to a contact in, as a transfer names them.
const (
	TransferContactRoleRegistrant = "registrant"
	TransferContactRoleAdmin      = "admin"
	TransferContactRoleTech       = "tech"
	TransferContactRoleBilling    = "billing"
)

// NewTransferContactID is the ID of the copy with ROID roid: the prefix and
// the ROID's number in base 36, which fits a contact ID (16 characters) and
// is as unique as the ROID. A registrar may have chosen the same ID; the
// write then fails as a contact that exists, and the approval is planned
// again with another.
func NewTransferContactID(roid RoidType) (ClIDType, error) {
	n, err := roid.Int64()
	if err != nil {
		return "", err
	}
	return NewClIDType(TransferContactIDPrefix + strings.ToUpper(strconv.FormatInt(n, 36)))
}

// TransferContact is one contact an approved transfer copies to the gaining
// registrar: the contact the domain referred to, the identity of the copy
// and the roles the domain now has the copy in.
type TransferContact struct {
	// From is the losing registrar's contact.
	From ClIDType
	// ID, RoID and AuthInfo are the copy's own: the registry's, never the
	// source's.
	ID       ClIDType
	RoID     RoidType
	AuthInfo AuthInfoType
	// Roles the domain has the copy in, in the order registrant, admin,
	// tech, billing.
	Roles []string
}

// TransferContactPlan is what an approved transfer does about the domain's
// contacts (Domain.PlanTransferContacts).
type TransferContactPlan struct {
	// Copies, one for each distinct contact that is copied.
	Copies []TransferContact
	// Cleared are the roles the domain had a contact in and now has none.
	Cleared []string
}

// TransferContactIdentity is the identity of one copy, minted by the caller.
type TransferContactIdentity struct {
	RoID     RoidType
	AuthInfo AuthInfoType
}

// PlanTransferContacts decides what an approved transfer to gaining does
// about d's contacts, and points d at the result (ADR 0006, amended
// 2026-12-25), so that afterwards d refers only to contacts gaining holds.
// sponsors names the sponsor of each contact d refers to; a contact it does
// not name is not stored.
//
//   - a contact gaining already holds stays, unless policy prohibits its
//     role;
//   - another registrar's contact in a role policy makes mandatory is copied
//     to gaining, once however many such roles it is in, and d refers to the
//     copy;
//   - every other role is cleared, a role whose contact is not stored
//     included. The registry cannot tell a registrant's data from a handle
//     of the losing registrar, so no more is copied than a domain must have.
//
// A mandatory role d has no contact in stays empty: a transfer is not held
// up by the contacts it finds. mint gives each copy its identity.
func (d *Domain) PlanTransferContacts(policy ContactDataPolicy, gaining ClIDType, sponsors map[ClIDType]ClIDType, mint func() (TransferContactIdentity, error)) (*TransferContactPlan, error) {
	plan := &TransferContactPlan{}
	copies := map[ClIDType]int{}
	for _, role := range []struct {
		name   string
		policy ContactDataPolicyType
		id     *ClIDType
	}{
		{TransferContactRoleRegistrant, policy.RegistrantContactDataPolicy, &d.RegistrantID},
		{TransferContactRoleAdmin, policy.AdminContactDataPolicy, &d.AdminID},
		{TransferContactRoleTech, policy.TechContactDataPolicy, &d.TechID},
		{TransferContactRoleBilling, policy.BillingContactDataPolicy, &d.BillingID},
	} {
		from := *role.id
		if from == "" {
			continue
		}
		sponsor, stored := sponsors[from]
		if stored && sponsor == gaining && role.policy != ContactDataPolicyTypeProhibited {
			continue
		}
		if !stored || sponsor == gaining || role.policy != ContactDataPolicyTypeMandatory {
			*role.id = ""
			plan.Cleared = append(plan.Cleared, role.name)
			continue
		}
		i, ok := copies[from]
		if !ok {
			identity, err := mint()
			if err != nil {
				return nil, err
			}
			id, err := NewTransferContactID(identity.RoID)
			if err != nil {
				return nil, err
			}
			i = len(plan.Copies)
			copies[from] = i
			plan.Copies = append(plan.Copies, TransferContact{From: from, ID: id, RoID: identity.RoID, AuthInfo: identity.AuthInfo})
		}
		plan.Copies[i].Roles = append(plan.Copies[i].Roles, role.name)
		*role.id = plan.Copies[i].ID
	}
	return plan, nil
}

// ContactIDs are the contacts d refers to, each once.
func (d *Domain) ContactIDs() []ClIDType {
	var out []ClIDType
	for _, id := range []ClIDType{d.RegistrantID, d.AdminID, d.TechID, d.BillingID} {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// PollNote is what the gaining registrar's poll message says about the
// contacts: the ID of each copy by role, and the roles cleared. Empty when
// the transfer changed no contact.
func (p *TransferContactPlan) PollNote() string {
	if p == nil {
		return ""
	}
	var note string
	if len(p.Copies) > 0 {
		parts := make([]string, 0, len(p.Copies))
		for _, c := range p.Copies {
			parts = append(parts, fmt.Sprintf("%s %s", strings.Join(c.Roles, " and "), c.ID))
		}
		note += "; contacts copied to you: " + strings.Join(parts, ", ")
	}
	if len(p.Cleared) > 0 {
		note += "; contact roles cleared: " + strings.Join(p.Cleared, ", ")
	}
	return note
}

// TransferCopy is the contact the gaining registrar gets in place of c on
// an approved transfer: c's postal data (an incomplete form included), voice, fax, email and disclosure
// preferences as they stand, under the identity in tc, sponsored and
// created by gaining at now. It carries none of c's authorization
// information, client statuses or history, and nothing refers back to c.
// Statuses the registry set on c are kept.
func (c *Contact) TransferCopy(tc TransferContact, gaining ClIDType, now time.Time) *Contact {
	out := &Contact{
		ID: tc.ID, RoID: tc.RoID, AuthInfo: tc.AuthInfo,
		Voice: c.Voice, Fax: c.Fax, Email: c.Email, Disclose: c.Disclose,
		ClID: gaining, CrRr: gaining, CreatedAt: now, UpdatedAt: now,
		Status: ContactStatus{
			ServerDeleteProhibited:   c.Status.ServerDeleteProhibited,
			ServerUpdateProhibited:   c.Status.ServerUpdateProhibited,
			ServerTransferProhibited: c.Status.ServerTransferProhibited,
		},
	}
	for i, pi := range c.PostalInfo {
		if pi == nil {
			continue
		}
		info := *pi
		if pi.Address != nil {
			address := *pi.Address
			info.Address = &address
		}
		out.PostalInfo[i] = &info
	}
	for i, pi := range c.IncompletePostalInfo {
		if pi == nil {
			continue
		}
		info := *pi
		if pi.Address != nil {
			address := *pi.Address
			info.Address = &address
		}
		info.Missing = append([]string(nil), pi.Missing...)
		out.IncompletePostalInfo[i] = &info
	}
	out.SetOKStatusIfNeeded()
	return out
}
