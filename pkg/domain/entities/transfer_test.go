package entities

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const transferTestCode = "Tr4nsf3r-C0de-Xq9#Lm2!" // #nosec G101 -- a test fixture's authInfo, not a credential

// transferTestDomain is a domain sponsored by losing, a year old, with
// transferTestCode set and out of its transfer lock.
func transferTestDomain(t *testing.T, now time.Time) *Domain {
	t.Helper()
	h, err := HashAuthInfo(transferTestCode)
	require.NoError(t, err)
	return &Domain{
		RoID: "1_DOM-TEST", Name: "move.example", TLDName: "example", ClID: "losing",
		CreatedAt: now.AddDate(-1, 0, 0), ExpiryDate: now.AddDate(0, 2, 0),
		AuthInfo: h, Status: DomainStatus{OK: true},
		RGPStatus: DomainRGPStatus{TransferLockPeriodEnd: now.AddDate(0, -10, 0)},
	}
}

func transferTestPhase() *Phase {
	return &Phase{Name: "GA", Policy: NewPhasePolicy()}
}

func TestDomain_RequestTransfer(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	phase := transferTestPhase()

	t.Run("a valid request: pendingTransfer, and a pending transfer to answer within the pending period", func(t *testing.T) {
		d := transferTestDomain(t, now)
		tr, err := d.RequestTransfer("gaining", transferTestCode, 0, phase, now)
		require.NoError(t, err)
		assert.True(t, d.Status.PendingTransfer)
		assert.False(t, d.Status.OK)
		assert.Equal(t, ClIDType("losing"), d.ClID, "the sponsor changes only on approval")
		assert.Equal(t, TransferStatusPending, tr.Status)
		assert.Equal(t, ClIDType("gaining"), tr.RequestingClID)
		assert.Equal(t, ClIDType("losing"), tr.LosingClID)
		assert.Equal(t, ClIDType("losing"), tr.ActingClID, "acID: the registrar that should act")
		assert.Equal(t, now.AddDate(0, 0, PendingTransferPeriod), tr.ActionDate)
		assert.Equal(t, 1, tr.Years, "one year when no period is given")
		assert.Equal(t, d.ExpiryDate.AddDate(1, 0, 0), tr.ExpiryDate)
	})

	refused := func(t *testing.T, d *Domain, gaining ClIDType, code string, years int, want error) {
		t.Helper()
		before := d.DeepCopy()
		_, err := d.RequestTransfer(gaining, code, years, phase, now)
		require.ErrorIs(t, err, want)
		assert.Equal(t, before, d, "a refused request changes nothing")
	}
	t.Run("the sponsor cannot transfer to itself: 2106", func(t *testing.T) {
		refused(t, transferTestDomain(t, now), "losing", transferTestCode, 1, ErrTransferToSponsor)
	})
	t.Run("a wrong, empty or unset code: 2202, before any status check", func(t *testing.T) {
		d := transferTestDomain(t, now)
		refused(t, d, "gaining", transferTestCode+"x", 1, ErrEPPAuthInfoMismatch)
		refused(t, d, "gaining", "", 1, ErrEPPAuthInfoMismatch)
		d.Status.ServerTransferProhibited = true
		refused(t, d, "gaining", "wrong-code", 1, ErrEPPAuthInfoMismatch)
		d = transferTestDomain(t, now)
		d.AuthInfo = ""
		refused(t, d, "gaining", transferTestCode, 1, ErrEPPAuthInfoMismatch)
	})
	t.Run("already pending transfer: 2300", func(t *testing.T) {
		d := transferTestDomain(t, now)
		d.Status = DomainStatus{PendingTransfer: true}
		refused(t, d, "gaining", transferTestCode, 1, ErrTransferPending)
	})
	t.Run("another pending action, or a transfer prohibition: 2304", func(t *testing.T) {
		for _, st := range []DomainStatus{{PendingDelete: true}, {PendingDelete: true, PendingRestore: true}, {ClientTransferProhibited: true}, {ServerTransferProhibited: true}} {
			d := transferTestDomain(t, now)
			d.Status = st
			refused(t, d, "gaining", transferTestCode, 1, ErrTransferProhibited)
		}
	})
	t.Run("an update prohibition does not stop a transfer", func(t *testing.T) {
		d := transferTestDomain(t, now)
		d.Status = DomainStatus{ClientUpdateProhibited: true, ServerUpdateProhibited: true}
		_, err := d.RequestTransfer("gaining", transferTestCode, 1, phase, now)
		require.NoError(t, err)
	})
	t.Run("in the transfer lock period: 2106", func(t *testing.T) {
		d := transferTestDomain(t, now)
		d.RGPStatus.TransferLockPeriodEnd = now.Add(time.Hour)
		refused(t, d, "gaining", transferTestCode, 1, ErrTransferNotEligible)
	})
	t.Run("a period taking the expiry beyond the maximum horizon: 2306", func(t *testing.T) {
		refused(t, transferTestDomain(t, now), "gaining", transferTestCode, 10, ErrTransferExceedsMaxHorizon)
		_, err := transferTestDomain(t, now).RequestTransfer("gaining", transferTestCode, 9, phase, now)
		assert.NoError(t, err, "nine years on an expiry two months out stays within ten")
	})
}

func TestDomainTransfer_Resolve(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	pending := func() *DomainTransfer {
		tr, err := transferTestDomain(t, now).RequestTransfer("gaining", transferTestCode, 1, transferTestPhase(), now)
		require.NoError(t, err)
		return tr
	}
	later := now.Add(time.Hour)

	tr := pending()
	require.NoError(t, tr.Resolve(TransferStatusClientApproved, "losing", later))
	assert.Equal(t, ClIDType("losing"), tr.ActingClID)
	assert.Equal(t, later, tr.ActionDate, "acDate: when it was answered")
	assert.False(t, tr.ExpiryDate.IsZero(), "an approval changes the expiry")
	assert.ErrorIs(t, tr.Resolve(TransferStatusClientRejected, "losing", later), ErrTransferNotPending, "answered once")

	tr = pending()
	require.NoError(t, tr.Resolve(TransferStatusClientCancelled, "gaining", later))
	assert.Equal(t, ClIDType("gaining"), tr.ActingClID, "acID: the registrar that acted")
	assert.True(t, tr.ExpiryDate.IsZero(), "no exDate: a cancellation changes no expiry")

	tr = pending()
	require.NoError(t, tr.Resolve(TransferStatusServerApproved, "", later))
	assert.Equal(t, ClIDType("losing"), tr.ActingClID, "the registry acted: acID stays the losing registrar")

	assert.ErrorIs(t, pending().Resolve(TransferStatusPending, "losing", later), ErrInvalidTransferStatus)
	assert.ErrorIs(t, pending().Resolve(TransferStatusClientApproved, "", later), ErrInvalidTransferStatus)
}

func TestDomain_CompleteTransfer(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	phase := transferTestPhase()
	d := transferTestDomain(t, now)
	d.Status.ClientUpdateProhibited = true
	d.RGPStatus.AddPeriodEnd = now.Add(time.Hour)
	d.RGPStatus.RenewPeriodEnd = now.Add(time.Hour)
	d.RGPStatus.AutoRenewPeriodEnd = now.Add(time.Hour)
	d.GrandFathering = DomainGrandFathering{GFAmount: 500, GFCurrency: "USD", GFExpiryCondition: GFConditionTransfer}
	d.RegistrantID = "losing-contact"
	expiry := d.ExpiryDate
	tr, err := d.RequestTransfer("gaining", transferTestCode, 2, phase, now)
	require.NoError(t, err)
	at := now.Add(time.Hour)
	require.NoError(t, tr.Resolve(TransferStatusClientApproved, "losing", at))
	require.NoError(t, d.CompleteTransfer(tr, phase, at))

	assert.Equal(t, ClIDType("gaining"), d.ClID)
	assert.Equal(t, expiry.AddDate(2, 0, 0), d.ExpiryDate, "extended by the period")
	assert.Equal(t, d.ExpiryDate, tr.ExpiryDate)
	assert.Equal(t, at, d.TransferredAt)
	assert.False(t, d.AuthInfo.IsSet(), "the code is used once (RFC 9154)")
	assert.False(t, d.Status.PendingTransfer)
	assert.True(t, d.Status.ClientUpdateProhibited, "the client statuses stay")
	assert.Equal(t, []string{RGPStatusTransferPeriod}, d.RGPStatuses(at), "only the transfer grace period: the losing registrar's grace periods end")
	assert.Equal(t, at.AddDate(0, 0, TransferGP), d.RGPStatus.TransferPeriodEnd)
	assert.Equal(t, at.AddDate(0, 0, TransferLockPeriod), d.RGPStatus.TransferLockPeriodEnd)
	assert.False(t, d.IsGrandFathered(), "grandfathering until transfer ends")
	assert.Equal(t, ClIDType("losing-contact"), d.RegistrantID, "contacts stay as they are")

	t.Run("a zero lock leaves the domain transferable at once", func(t *testing.T) {
		p := transferTestPhase()
		p.LifecyclePolicy = &LifecyclePolicy{Settings: LifecycleSettings{TransferLockPeriod: intPtr(0)}}
		d := transferTestDomain(t, now)
		tr, err := d.RequestTransfer("gaining", transferTestCode, 1, p, now)
		require.NoError(t, err)
		require.NoError(t, tr.Resolve(TransferStatusServerApproved, "", now))
		require.NoError(t, d.CompleteTransfer(tr, p, now))
		d.AuthInfo, _ = HashAuthInfo(transferTestCode)
		_, err = d.RequestTransfer("losing", transferTestCode, 1, p, now.Add(time.Second))
		assert.NoError(t, err)
	})
	t.Run("only an approval completes a transfer", func(t *testing.T) {
		d := transferTestDomain(t, now)
		tr, err := d.RequestTransfer("gaining", transferTestCode, 1, phase, now)
		require.NoError(t, err)
		assert.ErrorIs(t, d.CompleteTransfer(tr, phase, now), ErrInvalidTransferStatus)
	})
}

func TestDomain_EndTransfer(t *testing.T) {
	now := time.Now().UTC()
	d := transferTestDomain(t, now)
	before := d.DeepCopy()
	_, err := d.RequestTransfer("gaining", transferTestCode, 1, transferTestPhase(), now)
	require.NoError(t, err)
	d.EndTransfer()
	assert.Equal(t, before, d, "a rejection or cancellation leaves the domain as it was, code included")
}

func TestNewTransferPollMessages(t *testing.T) {
	now := time.Now().UTC()
	tr, err := transferTestDomain(t, now).RequestTransfer("gaining", transferTestCode, 1, transferTestPhase(), now)
	require.NoError(t, err)

	msgs := NewTransferPollMessages(tr, "gaining", now, nil)
	require.Len(t, msgs, 1, "the requester is answered; the losing registrar is told")
	assert.Equal(t, ClIDType("losing"), msgs[0].ClID)
	assert.Equal(t, PollMsgTransferRequested, msgs[0].Message)

	require.NoError(t, tr.Resolve(TransferStatusClientApproved, "losing", now))
	contacts := &TransferContactPlan{
		Copies:  []TransferContact{{From: "old", ID: "RY-1", Roles: []string{TransferContactRoleRegistrant, TransferContactRoleTech}}},
		Cleared: []string{TransferContactRoleAdmin},
	}
	msgs = NewTransferPollMessages(tr, "losing", now, contacts)
	require.Len(t, msgs, 1)
	assert.Equal(t, ClIDType("gaining"), msgs[0].ClID)
	assert.Equal(t, PollMsgTransferApproved+"; contacts copied to you: registrant and tech RY-1; contact roles cleared: admin", msgs[0].Message,
		"the gaining registrar is told which contacts it now holds")

	msgs = NewTransferPollMessages(tr, "", now, contacts)
	require.Len(t, msgs, 2, "when the registry acts, both registrars are told")
	assert.Equal(t, ClIDType("losing"), msgs[0].ClID)
	assert.Equal(t, PollMsgTransferApproved, msgs[0].Message, "the losing registrar is not told the gaining registrar's contact IDs")

	snapshot := msgs[0].Transfer
	tr.Status = TransferStatusClientRejected
	assert.Equal(t, TransferStatusClientApproved, snapshot.Status, "a message keeps the transfer as it stood")
}

func TestTransferHostPollNote(t *testing.T) {
	assert.Empty(t, TransferHostPollNote(nil), "no host lost an address: nothing to say")
	assert.Equal(t, "; addresses removed from your hosts: ns1.b.example, ns3.b.example",
		TransferHostPollNote([]DomainName{"ns3.b.example", "ns1.b.example"}), "sorted, whatever order the store found them in")

	many := make([]DomainName, 0, maxHostsInTransferNote+3)
	for i := range maxHostsInTransferNote + 3 {
		many = append(many, DomainName(fmt.Sprintf("ns%02d.b.example", i)))
	}
	note := TransferHostPollNote(many)
	assert.Contains(t, note, fmt.Sprintf("ns%02d.b.example and 3 more", maxHostsInTransferNote-1), "past the limit the rest are counted")
	assert.NotContains(t, note, fmt.Sprintf("ns%02d.b.example", maxHostsInTransferNote))
}

func TestAddTransferHostNote(t *testing.T) {
	now := time.Now().UTC()
	stripped := []DomainName{"ns1.example.test"}
	const note = "; addresses removed from your hosts: ns1.example.test"
	pending := func(t *testing.T) *DomainTransfer {
		t.Helper()
		tr, err := transferTestDomain(t, now).RequestTransfer("gaining", transferTestCode, 1, transferTestPhase(), now)
		require.NoError(t, err)
		return tr
	}
	contacts := &TransferContactPlan{Copies: []TransferContact{{From: "old", ID: "RY-1", Roles: []string{TransferContactRoleRegistrant}}}}

	t.Run("approved by the registry: the losing registrar is told, the gaining registrar's message is unchanged", func(t *testing.T) {
		tr := pending(t)
		require.NoError(t, tr.Resolve(TransferStatusServerApproved, "", now))
		msgs := NewTransferPollMessages(tr, "", now, contacts)
		require.Len(t, msgs, 2)
		gaining := msgs[1].Message
		AddTransferHostNote(msgs, tr, stripped)
		assert.Equal(t, ClIDType("losing"), msgs[0].ClID)
		assert.Equal(t, PollMsgTransferServerApproved+note, msgs[0].Message)
		assert.Equal(t, ClIDType("gaining"), msgs[1].ClID)
		assert.Equal(t, gaining, msgs[1].Message)
	})
	t.Run("no host lost an address: no message changes", func(t *testing.T) {
		tr := pending(t)
		require.NoError(t, tr.Resolve(TransferStatusServerApproved, "", now))
		msgs := NewTransferPollMessages(tr, "", now, nil)
		AddTransferHostNote(msgs, tr, nil)
		assert.Equal(t, PollMsgTransferServerApproved, msgs[0].Message)
		assert.Equal(t, PollMsgTransferServerApproved, msgs[1].Message)
	})
	t.Run("approved by the losing registrar: it has no message, and gets none", func(t *testing.T) {
		tr := pending(t)
		require.NoError(t, tr.Resolve(TransferStatusClientApproved, "losing", now))
		msgs := NewTransferPollMessages(tr, "losing", now, nil)
		AddTransferHostNote(msgs, tr, stripped)
		require.Len(t, msgs, 1)
		assert.Equal(t, ClIDType("gaining"), msgs[0].ClID)
		assert.Equal(t, PollMsgTransferApproved, msgs[0].Message)
	})
	t.Run("a transfer that was not approved moves no host", func(t *testing.T) {
		tr := pending(t)
		require.NoError(t, tr.Resolve(TransferStatusServerCancelled, "", now))
		msgs := NewTransferPollMessages(tr, "", now, nil)
		AddTransferHostNote(msgs, tr, stripped)
		for _, m := range msgs {
			assert.Equal(t, PollMsgTransferServerCancelled, m.Message)
		}
	})
	t.Run("a message about something else in the same write is left alone", func(t *testing.T) {
		tr := pending(t)
		require.NoError(t, tr.Resolve(TransferStatusServerApproved, "", now))
		other := &PollMessage{ClID: "losing", Message: "something else"}
		AddTransferHostNote([]*PollMessage{other}, tr, stripped)
		assert.Equal(t, "something else", other.Message)
	})
}

func TestPlanTransferHosts(t *testing.T) {
	// b.example moves from losing to gaining.
	tr := &DomainTransfer{DomainName: "b.example", LosingClID: "losing", RequestingClID: "gaining"}
	plan := func(s TransferHostState) []TransferHostStep { return PlanTransferHosts(tr, []TransferHostState{s}) }
	one := func(t *testing.T, s TransferHostState) TransferHostStep {
		t.Helper()
		steps := plan(s)
		require.Len(t, steps, 1)
		return steps[0]
	}

	t.Run("a host under the transferred domain that nothing else uses moves, addresses and all", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.b.example", NameserverOf: "losing", LosingHolds: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.b.example", Source: TransferHostMoved}, got,
			"the object moves: nothing to re-link, and its addresses stay on it")
	})
	t.Run("a host named as the domain itself is under it", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "b.example", NameserverOf: "losing", LosingHolds: true})
		assert.Equal(t, TransferHostMoved, got.Source)
	})
	t.Run("a host under the domain that the domain does not use moves too", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns9.b.example", LosingHolds: true})
		assert.Equal(t, TransferHostStep{Name: "ns9.b.example", Source: TransferHostMoved}, got)
	})
	t.Run("a host under the domain that the losing registrar's other domains use: it keeps the object without addresses, the gaining registrar gets its own with them", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.b.example", NameserverOf: "losing", LosingHolds: true, UsedElsewhere: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.b.example", Source: TransferHostCreated, TakeAddresses: true, Relink: true}, got)
	})
	t.Run("the same for a host under the domain that only the other domains use", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns9.b.example", LosingHolds: true, UsedElsewhere: true})
		assert.Equal(t, TransferHostStep{Name: "ns9.b.example", Source: TransferHostCreated, TakeAddresses: true}, got,
			"the glue goes with the domain; there is no link of the domain's to move")
	})
	t.Run("the gaining registrar already holds the name under the domain: its host takes the addresses", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.b.example", NameserverOf: "losing", LosingHolds: true, GainingHolds: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.b.example", Source: TransferHostKept, TakeAddresses: true, Relink: true}, got)
	})
	t.Run("a host under another domain of the registry: the gaining registrar's own, created without addresses", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.a.example", NameserverOf: "losing", LosingHolds: true, UsedElsewhere: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.a.example", Source: TransferHostCreated, Relink: true}, got,
			"no address is copied, and the losing registrar's host is left alone")
	})
	t.Run("an external host: the gaining registrar's own, created", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.dns.net", NameserverOf: "losing"})
		assert.Equal(t, TransferHostStep{Name: "ns1.dns.net", Source: TransferHostCreated, Relink: true}, got)
	})
	t.Run("the gaining registrar already holds the name outside the domain: used as it is", func(t *testing.T) {
		for _, name := range []DomainName{"ns1.a.example", "ns1.dns.net"} {
			got := one(t, TransferHostState{Name: name, NameserverOf: "losing", GainingHolds: true})
			assert.Equal(t, TransferHostStep{Name: name, Source: TransferHostKept, Relink: true}, got)
		}
	})
	t.Run("a name that only resembles the domain's is not under it", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.ab.example", NameserverOf: "losing", LosingHolds: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.ab.example", Source: TransferHostCreated, Relink: true}, got)
	})
	t.Run("a nameserver that is already the gaining registrar's host keeps its link", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.dns.net", NameserverOf: "gaining", GainingHolds: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.dns.net", Source: TransferHostKept}, got)
	})
	t.Run("a nameserver that is a third registrar's host is re-linked like any other", func(t *testing.T) {
		got := one(t, TransferHostState{Name: "ns1.dns.net", NameserverOf: "third"})
		assert.Equal(t, TransferHostStep{Name: "ns1.dns.net", Source: TransferHostCreated, Relink: true}, got)
		// Under the domain, with the losing registrar's own object unused:
		// that object moves, and the link goes to it.
		got = one(t, TransferHostState{Name: "ns1.b.example", NameserverOf: "third", LosingHolds: true})
		assert.Equal(t, TransferHostStep{Name: "ns1.b.example", Source: TransferHostMoved, Relink: true}, got)
	})
	t.Run("a name that is neither a nameserver nor the losing registrar's host under the domain gets no step", func(t *testing.T) {
		assert.Empty(t, plan(TransferHostState{Name: "ns1.b.example", GainingHolds: true}))
		assert.Empty(t, plan(TransferHostState{Name: "ns1.a.example", LosingHolds: true, UsedElsewhere: true}))
	})

	t.Run("the rule holds for every state: the domain's nameservers end the gaining registrar's, and glue leaves the losing registrar", func(t *testing.T) {
		for _, name := range []DomainName{"b.example", "ns1.b.example", "ns1.a.example", "ns1.dns.net"} {
			for _, ns := range []ClIDType{"", "losing", "gaining", "third"} {
				for bits := 0; bits < 8; bits++ {
					s := TransferHostState{Name: name, NameserverOf: ns, LosingHolds: bits&1 != 0, UsedElsewhere: bits&2 != 0, GainingHolds: bits&4 != 0}
					if (ns == "losing" && !s.LosingHolds) || (ns == "gaining" && !s.GainingHolds) || (s.UsedElsewhere && !s.LosingHolds) {
						continue // not a state a store can be in
					}
					steps := plan(s)
					under := tr.DomainName.IsAtOrAbove(name)
					if ns == "" && (!s.LosingHolds || !under) {
						require.Empty(t, steps, "%+v", s)
						continue
					}
					require.Len(t, steps, 1, "%+v", s)
					step := steps[0]
					// Whose object the domain's nameserver is afterwards.
					movedIsNameserver := step.Source == TransferHostMoved && ns == "losing"
					if ns != "" {
						assert.True(t, step.Relink || ns == "gaining" || movedIsNameserver, "the nameserver is the gaining registrar's: %+v", s)
					}
					assert.False(t, step.Relink && ns == "", "nothing to re-link: %+v", s)
					assert.Equal(t, !s.GainingHolds, step.Source != TransferHostKept, "kept only when held: %+v", s)
					if step.Source == TransferHostMoved {
						assert.True(t, under && s.LosingHolds && !s.UsedElsewhere, "an object moves only from under the domain, and only when no other domain uses it: %+v", s)
					}
					// Glue: the losing registrar's host under the domain
					// either moves or gives its addresses up.
					assert.Equal(t, under && s.LosingHolds, step.Source == TransferHostMoved || step.TakeAddresses, "%+v", s)
				}
			}
		}
	})
}

func TestDomainName_IsAtOrAbove(t *testing.T) {
	d := DomainName("b.example")
	for host, want := range map[DomainName]bool{
		"b.example": true, "ns1.b.example": true, "a.ns1.B.Example": true,
		"ab.example": false, "example": false, "ns1.a.example": false, "": false,
	} {
		assert.Equal(t, want, d.IsAtOrAbove(host), host)
	}
	empty := DomainName("")
	assert.False(t, empty.IsAtOrAbove("ns1.b.example"))
}
