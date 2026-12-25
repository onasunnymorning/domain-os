package services

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"gorm.io/gorm"
)

// TestEPPDomainTransferOverPostgres runs a transfer through DomainService
// and the Postgres repositories, as cmd/epp wires them: the request, the
// poll queue, and the approval's one transaction, which moves the domain,
// re-links its nameservers and queues the gaining registrar's message.
func TestEPPDomainTransferOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	ctx, db, tld, rar1, rar2 := context.Background(), f.db, f.tld, f.rar1, f.rar2
	scope1, scope2 := entities.RegistrarClID(rar1), entities.RegistrarClID(rar2)
	transfers := postgres.NewDomainTransferRepository(db, "EPPTEST")
	f.registry.SetTransferRepo(transfers)
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: f.domainRepo, NNDNs: postgres.NewGormNNDNRepository(db), TLDs: f.tldRepo, Phases: postgres.NewGormPhaseRepository(db),
		Contacts: postgres.NewContactRepository(db, "EPPTEST"), Hosts: f.hostRepo, Registrars: postgres.NewGormRegistrarRepository(db),
		Transfers: transfers, Register: f.registry,
	})
	hosts := NewEPPHostService(EPPHostServiceDeps{Hosts: f.hostRepo, Domains: f.domainRepo, TLDs: f.tldRepo, Roids: f.roids})
	polls := NewEPPPollService(transfers)
	require.NoError(t, NewAccreditationService(postgres.NewAccreditationRepository(db), postgres.NewGormRegistrarRepository(db), f.tldRepo, f.events).
		CreateAccreditation(ctx, tld, rar2))
	// No transfer lock, as for an RST TLD: the domain is transferable at once.
	noLock(t, db, tld)

	const code = "Tr4nsf3r-C0de-Xq9#Lm2!" // #nosec G101 -- a test fixture's authInfo, not a credential
	name, other := "move."+tld, "other."+tld
	for _, n := range []string{name, other} {
		_, err := svc.Create(ctx, scope1, commands.EPPCreateDomainCommand{
			Name: n, RegistrantID: "c" + rar1, Contacts: []commands.EPPDomainContact{{Type: "tech", ID: "c" + rar1}},
			HostNames: []string{"ns1." + rar1 + ".net"}, AuthInfo: code,
		})
		require.NoError(t, err)
	}
	// name itself is a host under the domain too (RFC 5732: its
	// superordinate domain is the domain): it moves with it.
	for _, h := range []string{"ns1." + name, "ns." + other, name} {
		_, err := hosts.Create(ctx, scope1, commands.EPPCreateHostCommand{Name: h, Addresses: []commands.EPPHostAddress{{Address: "208.77.190.196"}}})
		require.NoError(t, err)
	}
	_, err := svc.Update(ctx, scope1, commands.EPPUpdateDomainCommand{Name: name, AddHostNames: []string{"ns1." + name, "ns." + other}})
	require.NoError(t, err)

	hostRow := func(name, clid string) *postgres.Host {
		var h postgres.Host
		if err := db.Where("name = ? AND cl_id = ?", name, clid).First(&h).Error; err != nil {
			return nil
		}
		return &h
	}

	t.Run("a request over a stale read is refused, to be read again", func(t *testing.T) {
		stale, err := f.domainRepo.GetDomainByName(ctx, name, true)
		require.NoError(t, err)
		_, err = svc.Update(ctx, scope1, commands.EPPUpdateDomainCommand{Name: name, AddStatuses: []string{entities.DomainStatusClientHold}})
		require.NoError(t, err)
		_, _, err = f.registry.RequestTransferAsRead(ctx, stale, entities.ClIDType(rar2), code, 1)
		require.ErrorIs(t, err, entities.ErrDomainChanged)
	})

	tr, err := svc.TransferRequest(ctx, scope2, commands.EPPTransferDomainCommand{Name: name, AuthInfo: ptr(code)})
	require.NoError(t, err)
	require.Equal(t, entities.TransferStatusPending, tr.Status)
	require.NotZero(t, tr.ID)

	t.Run("the request: pendingTransfer, recorded, and the losing registrar told", func(t *testing.T) {
		dom, err := f.domainRepo.GetDomainByName(ctx, name, false)
		require.NoError(t, err)
		assert.True(t, dom.Status.PendingTransfer)
		latest, err := transfers.LatestTransfer(ctx, dom.RoID)
		require.NoError(t, err)
		assert.Equal(t, tr.ID, latest.ID)
		assert.Equal(t, entities.ClIDType(rar2), latest.RequestingClID)
		// Postgres keeps microseconds; the transfer's times are taken to the
		// microsecond, so the answer and the stored transfer agree.
		assert.WithinDuration(t, tr.ActionDate, latest.ActionDate, time.Microsecond)
		assert.Equal(t, tr.ActionDate, tr.ActionDate.Truncate(time.Microsecond))
		msg, n, err := polls.Request(ctx, scope1)
		require.NoError(t, err)
		require.NotNil(t, msg)
		assert.Equal(t, int64(1), n)
		assert.Equal(t, entities.PollMsgTransferRequested, msg.Message)
		assert.Equal(t, tr.ID, msg.Transfer.ID)
		assert.Equal(t, entities.TransferStatusPending, msg.Transfer.Status)
		_, err = polls.Ack(ctx, scope2, strconv.FormatInt(msg.ID, 10))
		require.ErrorIs(t, err, entities.ErrPollMessageNotFound, "another registrar's message")
		left, err := polls.Ack(ctx, scope1, strconv.FormatInt(msg.ID, 10))
		require.NoError(t, err)
		assert.Zero(t, left)
	})

	t.Run("an approval planned over a renamed nameserver is refused whole, to be planned again", func(t *testing.T) {
		stale, err := f.domainRepo.GetDomainByName(ctx, name, true)
		require.NoError(t, err)
		pending, err := transfers.LatestTransfer(ctx, stale.RoID)
		require.NoError(t, err)
		// A rename does not change the domain's version.
		_, err = hosts.Update(ctx, scope1, commands.EPPUpdateHostCommand{Name: "ns1." + rar1 + ".net", NewName: "ns9." + rar1 + ".net"})
		require.NoError(t, err)
		// The plan is made from stale's nameservers, read before the rename.
		_, _, err = f.registry.ResolveTransferAsRead(ctx, stale, pending, entities.TransferStatusClientApproved, entities.ClIDType(rar1))
		require.ErrorIs(t, err, entities.ErrDomainChanged)
		dom, err := f.domainRepo.GetDomainByName(ctx, name, false)
		require.NoError(t, err)
		assert.Equal(t, entities.ClIDType(rar1), dom.ClID, "nothing written")
		assert.NotNil(t, hostRow("ns1."+name, rar1), "no host moved")
		_, err = hosts.Update(ctx, scope1, commands.EPPUpdateHostCommand{Name: "ns9." + rar1 + ".net", NewName: "ns1." + rar1 + ".net"})
		require.NoError(t, err)
	})

	t.Run("an approval whose contact copy has an ID that exists is refused whole, to be planned again", func(t *testing.T) {
		dom, err := f.domainRepo.GetDomainByName(ctx, name, true)
		require.NoError(t, err)
		pending, err := transfers.LatestTransfer(ctx, dom.RoID)
		require.NoError(t, err)
		require.NoError(t, pending.Resolve(entities.TransferStatusClientApproved, entities.ClIDType(rar1), time.Now().UTC()))
		roid, err := f.roids.GenerateRoid(entities.RoidTypeContact)
		require.NoError(t, err)
		// The losing registrar's own contact ID stands in for one a
		// registrar happened to choose.
		_, err = transfers.ResolveTransfer(ctx, &entities.TransferResolution{Domain: dom, Transfer: pending,
			GainingContacts: []entities.TransferContact{{From: entities.ClIDType("c" + rar1), ID: entities.ClIDType("c" + rar1), RoID: roid, AuthInfo: code}}})
		require.ErrorIs(t, err, entities.ErrDomainChanged)
		_, err = transfers.ResolveTransfer(ctx, &entities.TransferResolution{Domain: dom, Transfer: pending,
			GainingContacts: []entities.TransferContact{{From: "no-such-contact", ID: "RY-GONE", RoID: roid, AuthInfo: code}}})
		require.ErrorIs(t, err, entities.ErrDomainChanged, "a source deleted since the plan was made")
		sponsors, err := transfers.ContactSponsors(ctx, []entities.ClIDType{entities.ClIDType("c" + rar1), "no-such-contact"})
		require.NoError(t, err)
		assert.Equal(t, map[entities.ClIDType]entities.ClIDType{entities.ClIDType("c" + rar1): entities.ClIDType(rar1)}, sponsors,
			"which the next plan finds gone")
		after, err := f.domainRepo.GetDomainByName(ctx, name, false)
		require.NoError(t, err)
		assert.Equal(t, entities.ClIDType(rar1), after.ClID, "nothing written")
		latest, err := transfers.LatestTransfer(ctx, dom.RoID)
		require.NoError(t, err)
		assert.Equal(t, entities.TransferStatusPending, latest.Status)
	})

	tr, err = svc.TransferApprove(ctx, scope1, name)
	require.NoError(t, err)
	require.Equal(t, entities.TransferStatusClientApproved, tr.Status)

	t.Run("approved: the domain is the gaining registrar's", func(t *testing.T) {
		dom, err := f.domainRepo.GetDomainByName(ctx, name, true)
		require.NoError(t, err)
		assert.Equal(t, entities.ClIDType(rar2), dom.ClID)
		assert.False(t, dom.Status.PendingTransfer)
		assert.False(t, dom.AuthInfo.IsSet())
		assert.False(t, dom.TransferredAt.IsZero())
		assert.WithinDuration(t, tr.ExpiryDate, dom.ExpiryDate, time.Microsecond)
		assert.False(t, dom.RGPStatus.TransferPeriodEnd.IsZero())
		byName := map[string]entities.ClIDType{}
		for _, h := range dom.Hosts {
			byName[h.Name.String()] = h.ClID
		}
		assert.Equal(t, map[string]entities.ClIDType{
			"ns1." + name:          entities.ClIDType(rar2), // moved with the domain
			"ns1." + rar1 + ".net": entities.ClIDType(rar2), // the gaining registrar's own
			"ns." + other:          entities.ClIDType(rar2), // the gaining registrar's own, under another's domain
		}, byName)
	})
	t.Run("hosts: moved and created as entities.PlanTransferHosts says", func(t *testing.T) {
		moved := hostRow("ns1."+name, rar2)
		require.NotNil(t, moved)
		assert.Nil(t, hostRow("ns1."+name, rar1), "moved, not copied")
		assert.NotNil(t, hostRow(name, rar2), "a host named as the domain moves too")
		assert.Nil(t, hostRow(name, rar1))
		var addrs int64
		require.NoError(t, db.Table("host_addresses").Where("host_ro_id = ?", moved.RoID).Count(&addrs).Error)
		assert.Equal(t, int64(1), addrs, "its address goes with it")
		assert.True(t, moved.Linked)
		assert.True(t, moved.InBailiwick)
		created := hostRow("ns1."+rar1+".net", rar2)
		require.NotNil(t, created, "created for the gaining registrar")
		assert.True(t, created.Linked)
		left := hostRow("ns1."+rar1+".net", rar1)
		require.NotNil(t, left)
		assert.True(t, left.Linked, "still the nameserver of the losing registrar's other domain")
		own := hostRow("ns."+other, rar2)
		require.NotNil(t, own, "its own host of a name under another registrar's domain")
		assert.True(t, own.Linked)
		require.NoError(t, db.Table("host_addresses").Where("host_ro_id = ?", own.RoID).Count(&addrs).Error)
		assert.Zero(t, addrs, "which holds no addresses")
		kept := hostRow("ns."+other, rar1)
		require.NotNil(t, kept, "the losing registrar's host stays")
		require.NoError(t, db.Table("host_addresses").Where("host_ro_id = ?", kept.RoID).Count(&addrs).Error)
		assert.Equal(t, int64(1), addrs, "with its address: it is under that registrar's own domain")
		assert.False(t, kept.Linked, "no domain uses it now")
		assertOneHostModel(t, db, tld)
	})
	t.Run("contacts: one copy for the gaining registrar, the source untouched", func(t *testing.T) {
		dom, err := f.domainRepo.GetDomainByName(ctx, name, false)
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(dom.RegistrantID.String(), entities.TransferContactIDPrefix), "a registry-minted ID, got %s", dom.RegistrantID)
		assert.Equal(t, dom.RegistrantID, dom.TechID, "one contact in two mandatory roles is copied once")
		var source, made postgres.Contact
		require.NoError(t, db.Where("id = ?", "c"+rar1).First(&source).Error)
		require.NoError(t, db.Where("id = ?", dom.RegistrantID.String()).First(&made).Error)
		assert.Equal(t, rar1, source.ClID, "the losing registrar keeps its contact")
		assert.Equal(t, rar2, made.ClID)
		assert.Equal(t, source.Email, made.Email)
		assert.Equal(t, source.NameInt, made.NameInt)
		assert.NotEqual(t, source.RoID, made.RoID)
		assert.NotEqual(t, source.AuthInfo, made.AuthInfo, "the copy has an authorization code of its own")
		assert.True(t, made.OK)
		var copies int64
		require.NoError(t, db.Model(&postgres.Contact{}).Where("cl_id = ? AND id LIKE ?", rar2, entities.TransferContactIDPrefix+"%").Count(&copies).Error)
		assert.Equal(t, int64(1), copies, "an approval refused and planned again leaves no copy behind")
		kept, err := f.domainRepo.GetDomainByName(ctx, other, false)
		require.NoError(t, err)
		assert.Equal(t, entities.ClIDType("c"+rar1), kept.RegistrantID, "the losing registrar's other domain keeps its contact")
	})
	t.Run("the gaining registrar is told, and the transfer is billed", func(t *testing.T) {
		msg, _, err := polls.Request(ctx, scope2)
		require.NoError(t, err)
		require.NotNil(t, msg)
		dom, err := f.domainRepo.GetDomainByName(ctx, name, false)
		require.NoError(t, err)
		assert.Contains(t, msg.Message, "contacts copied to you: registrant and tech "+dom.RegistrantID.String())
		assert.Equal(t, entities.TransferStatusClientApproved, msg.Transfer.Status)
		var types []string
		require.NoError(t, db.Table("domain_events").Where("subject = ? AND type LIKE ?", name, "domain.transfer%").Pluck("type", &types).Error)
		assert.ElementsMatch(t, []string{EventDomainTransferRequested, EventDomainTransferred}, types)
		var data string
		require.NoError(t, db.Table("domain_events").Select("data::text").Where("subject = ? AND type = ?", name, EventDomainTransferred).Scan(&data).Error)
		assert.Contains(t, data, `"TransactionType": "transfer"`)
		assert.NotContains(t, data, code)
	})
	t.Run("answered once", func(t *testing.T) {
		_, err := svc.TransferApprove(ctx, scope2, name)
		require.ErrorIs(t, err, entities.ErrTransferNotPending)
		_, err = svc.TransferReject(ctx, scope1, name)
		require.ErrorIs(t, err, entities.ErrEPPNotSponsor)
	})
}

func ptr[T any](v T) *T { return &v }

// TestTransferAutoApprovalOverPostgres runs the auto-approval loop's
// service path on Postgres: a transfer past its acDate is listed and
// approved by the registry, both registrars are told, a transfer not yet
// due is left alone, and a second run approves nothing twice.
func TestTransferAutoApprovalOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	ctx, db, tld, rar1, rar2 := context.Background(), f.db, f.tld, f.rar1, f.rar2
	scope1, scope2 := entities.RegistrarClID(rar1), entities.RegistrarClID(rar2)
	transfers := postgres.NewDomainTransferRepository(db, "EPPTEST")
	f.registry.SetTransferRepo(transfers)
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: f.domainRepo, NNDNs: postgres.NewGormNNDNRepository(db), TLDs: f.tldRepo, Phases: postgres.NewGormPhaseRepository(db),
		Contacts: postgres.NewContactRepository(db, "EPPTEST"), Hosts: f.hostRepo, Registrars: postgres.NewGormRegistrarRepository(db),
		Transfers: transfers, Register: f.registry,
	})
	polls := NewEPPPollService(transfers)
	require.NoError(t, NewAccreditationService(postgres.NewAccreditationRepository(db), postgres.NewGormRegistrarRepository(db), f.tldRepo, f.events).
		CreateAccreditation(ctx, tld, rar2))
	noLock(t, db, tld)

	const code = "Tr4nsf3r-C0de-Xq9#Lm2!" // #nosec G101 -- a test fixture's authInfo, not a credential
	due, notDue, gone := "due."+tld, "later."+tld, "gone."+tld
	for _, n := range []string{due, notDue, gone} {
		_, err := svc.Create(ctx, scope1, commands.EPPCreateDomainCommand{
			Name: n, RegistrantID: "c" + rar1, Contacts: []commands.EPPDomainContact{{Type: "tech", ID: "c" + rar1}},
			HostNames: []string{"ns1." + rar1 + ".net"}, AuthInfo: code,
		})
		require.NoError(t, err)
		_, err = svc.TransferRequest(ctx, scope2, commands.EPPTransferDomainCommand{Name: n, AuthInfo: ptr(code)})
		require.NoError(t, err)
	}
	// The losing registrar did not answer in time: due's pending period ended
	// an hour ago.
	require.NoError(t, db.Exec("UPDATE domain_transfers SET action_date = ? WHERE domain_name = ?", time.Now().UTC().Add(-time.Hour), due).Error)
	// gone was due earlier still, but the domain has since been deleted: its
	// transfer stays pending in the history, and must not hold up the sweep.
	require.NoError(t, db.Exec("UPDATE domain_transfers SET action_date = ? WHERE domain_name = ?", time.Now().UTC().Add(-2*time.Hour), gone).Error)
	goneDom, err := f.domainRepo.GetDomainByName(ctx, gone, false)
	require.NoError(t, err)
	goneID, err := goneDom.RoID.Int64()
	require.NoError(t, err)
	require.NoError(t, db.Exec("DELETE FROM domain_hosts WHERE domain_ro_id = ?", goneID).Error)
	require.NoError(t, db.Exec("DELETE FROM domains WHERE ro_id = ?", goneID).Error)
	for _, s := range []entities.RegistrarClID{scope1, scope2} {
		for {
			m, _, err := polls.Request(ctx, s)
			require.NoError(t, err)
			if m == nil {
				break
			}
			_, err = polls.Ack(ctx, s, strconv.FormatInt(m.ID, 10))
			require.NoError(t, err)
		}
	}

	now := time.Now().UTC()
	listed, err := f.registry.ListDueTransfers(ctx, now, time.Time{}, 0, 1000)
	require.NoError(t, err)
	names := dueNames(listed)
	require.Contains(t, names, due)
	require.NotContains(t, names, notDue, "not yet due")
	require.NotContains(t, names, gone, "the domain no longer exists")

	t.Run("the cursor passes over what a sweep has listed", func(t *testing.T) {
		var mine DueTransfer
		for _, d := range listed {
			if d.DomainName == due {
				mine = d
			}
		}
		after, err := f.registry.ListDueTransfers(ctx, now, mine.ActionDate, mine.ID, 1000)
		require.NoError(t, err)
		assert.NotContains(t, dueNames(after), due)
	})

	// notDue is passed too: the batch re-checks each domain, and skips it.
	res := f.registry.BatchApproveDueTransfers(ctx, []string{due, notDue}, now)
	assert.Equal(t, []string{due}, res.Succeeded)
	assert.Equal(t, []string{notDue}, res.Skipped)
	assert.Empty(t, res.Failed)

	t.Run("approved by the registry", func(t *testing.T) {
		dom, err := f.domainRepo.GetDomainByName(ctx, due, true)
		require.NoError(t, err)
		assert.Equal(t, entities.ClIDType(rar2), dom.ClID)
		assert.False(t, dom.Status.PendingTransfer)
		tr, err := transfers.LatestTransfer(ctx, dom.RoID)
		require.NoError(t, err)
		assert.Equal(t, entities.TransferStatusServerApproved, tr.Status)
		assert.Equal(t, entities.ClIDType(rar1), tr.ActingClID, "acID stays the losing registrar when the registry acts")
		assert.Equal(t, entities.ClIDType(rar2), dom.Hosts[0].ClID, "the external nameserver is re-linked to the gaining registrar's")
	})
	t.Run("both registrars are told", func(t *testing.T) {
		for _, s := range []entities.RegistrarClID{scope1, scope2} {
			m, n, err := polls.Request(ctx, s)
			require.NoError(t, err)
			require.NotNil(t, m, "registrar %s", s)
			assert.Equal(t, int64(1), n)
			assert.Contains(t, m.Message, entities.PollMsgTransferServerApproved)
			assert.Equal(t, entities.TransferStatusServerApproved, m.Transfer.Status)
		}
	})
	t.Run("the domain not due stays pending", func(t *testing.T) {
		dom, err := f.domainRepo.GetDomainByName(ctx, notDue, false)
		require.NoError(t, err)
		assert.True(t, dom.Status.PendingTransfer)
		assert.Equal(t, entities.ClIDType(rar1), dom.ClID)
	})
	t.Run("a second run approves nothing twice", func(t *testing.T) {
		again := f.registry.BatchApproveDueTransfers(ctx, []string{due}, now)
		assert.Empty(t, again.Succeeded)
		assert.Equal(t, []string{due}, again.Skipped)
		listed, err := f.registry.ListDueTransfers(ctx, now, time.Time{}, 0, 1000)
		require.NoError(t, err)
		assert.NotContains(t, dueNames(listed), due)
	})

	// A registrar that is not connected cannot answer a transfer request,
	// so every request for one of its domains is approved by the registry
	// when the pending period ends. That is intended (ADR 0028, decision
	// 5): the registrant is not held hostage to an onboarding. The losing
	// registrar's message waits in its queue, where the daily check counts
	// it.
	t.Run("a losing registrar that is not connected is approved the same way", func(t *testing.T) {
		var was string
		require.NoError(t, db.Raw("SELECT COALESCE(connection, '') FROM registrars WHERE cl_id = ?", rar1).Scan(&was).Error)
		require.NoError(t, db.Exec("UPDATE registrars SET connection = 'provisioned' WHERE cl_id = ?", rar1).Error)
		t.Cleanup(func() {
			require.NoError(t, db.Exec("UPDATE registrars SET connection = ? WHERE cl_id = ?", was, rar1).Error)
		})
		require.NoError(t, db.Exec("UPDATE domain_transfers SET action_date = ? WHERE domain_name = ?", time.Now().UTC().Add(-time.Hour), notDue).Error)

		res := f.registry.BatchApproveDueTransfers(ctx, []string{notDue}, time.Now().UTC())
		assert.Equal(t, []string{notDue}, res.Succeeded)
		assert.Empty(t, res.Failed)
		dom, err := f.domainRepo.GetDomainByName(ctx, notDue, false)
		require.NoError(t, err)
		assert.Equal(t, entities.ClIDType(rar2), dom.ClID)

		depths, err := postgres.NewUnconnectedRegistrarRepository(db).PollQueueDepths(ctx, 1)
		require.NoError(t, err)
		var waiting int
		for _, d := range depths {
			if d.ClID == rar1 {
				waiting = d.Depth
			}
		}
		assert.GreaterOrEqual(t, waiting, 1, "the losing registrar's message is queued for when it connects")
	})
}

// The losing registrar is told which of its hosts lost their addresses when
// the registry approves a transfer (entities.AddTransferHostNote): the note
// is made inside the write, from the hosts as it found them.
func TestTransferHostNoteOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	ctx, db, tld, rar1, rar2 := context.Background(), f.db, f.tld, f.rar1, f.rar2
	scope1, scope2 := entities.RegistrarClID(rar1), entities.RegistrarClID(rar2)
	transfers := postgres.NewDomainTransferRepository(db, "EPPTEST")
	f.registry.SetTransferRepo(transfers)
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: f.domainRepo, NNDNs: postgres.NewGormNNDNRepository(db), TLDs: f.tldRepo, Phases: postgres.NewGormPhaseRepository(db),
		Contacts: postgres.NewContactRepository(db, "EPPTEST"), Hosts: f.hostRepo, Registrars: postgres.NewGormRegistrarRepository(db),
		Transfers: transfers, Register: f.registry,
	})
	hosts := NewEPPHostService(EPPHostServiceDeps{Hosts: f.hostRepo, Domains: f.domainRepo, TLDs: f.tldRepo, Roids: f.roids})
	polls := NewEPPPollService(transfers)
	require.NoError(t, NewAccreditationService(postgres.NewAccreditationRepository(db), postgres.NewGormRegistrarRepository(db), f.tldRepo, f.events).
		CreateAccreditation(ctx, tld, rar2))
	noLock(t, db, tld)

	const code = "Tr4nsf3r-C0de-Xq9#Lm2!" // #nosec G101 -- a test fixture's authInfo, not a credential
	// rar1 sponsors moving, plain, own and kept. Under moving: ns1 (used by
	// moving and kept, with an address: rar1 keeps it, stripped), ns2 (used
	// by moving alone: it moves), ns3 (used by kept alone, with an address:
	// stripped) and ns4 (used by kept, without an address: nothing to lose).
	moving, plain, own, kept := "moving."+tld, "plain."+tld, "own."+tld, "kept."+tld
	for _, n := range []string{moving, plain, own, kept} {
		_, err := svc.Create(ctx, scope1, commands.EPPCreateDomainCommand{
			Name: n, RegistrantID: "c" + rar1, Contacts: []commands.EPPDomainContact{{Type: "tech", ID: "c" + rar1}},
			HostNames: []string{"ns1." + rar1 + ".net"}, AuthInfo: code,
		})
		require.NoError(t, err)
	}
	host := func(name string, addrs ...string) {
		t.Helper()
		cmd := commands.EPPCreateHostCommand{Name: name}
		for _, a := range addrs {
			cmd.Addresses = append(cmd.Addresses, commands.EPPHostAddress{Address: a})
		}
		_, err := hosts.Create(ctx, scope1, cmd)
		require.NoError(t, err)
	}
	use := func(name string, hostNames ...string) {
		t.Helper()
		_, err := svc.Update(ctx, scope1, commands.EPPUpdateDomainCommand{Name: name, AddHostNames: hostNames})
		require.NoError(t, err)
	}
	host("ns1."+moving, "208.77.190.196")
	host("ns2."+moving, "208.77.190.197")
	host("ns3."+moving, "208.77.190.198")
	host("ns4." + moving)
	use(moving, "ns1."+moving, "ns2."+moving)
	use(kept, "ns1."+moving, "ns3."+moving, "ns4."+moving)
	// own has a host under it that kept uses, with an address: stripped
	// too, by the approval the losing registrar gives itself.
	host("ns1."+own, "208.77.190.199")
	host("ns2."+own, "208.77.190.200")
	use(own, "ns1."+own)
	use(kept, "ns2."+own)

	drain := func() {
		t.Helper()
		for _, s := range []entities.RegistrarClID{scope1, scope2} {
			for {
				m, _, err := polls.Request(ctx, s)
				require.NoError(t, err)
				if m == nil {
					break
				}
				_, err = polls.Ack(ctx, s, strconv.FormatInt(m.ID, 10))
				require.NoError(t, err)
			}
		}
	}
	next := func(s entities.RegistrarClID) *entities.PollMessage {
		t.Helper()
		m, _, err := polls.Request(ctx, s)
		require.NoError(t, err)
		if m != nil {
			_, err = polls.Ack(ctx, s, strconv.FormatInt(m.ID, 10))
			require.NoError(t, err)
		}
		return m
	}
	autoApprove := func(name string) {
		t.Helper()
		_, err := svc.TransferRequest(ctx, scope2, commands.EPPTransferDomainCommand{Name: name, AuthInfo: ptr(code)})
		require.NoError(t, err)
		require.NoError(t, db.Exec("UPDATE domain_transfers SET action_date = ? WHERE domain_name = ?", time.Now().UTC().Add(-time.Hour), name).Error)
		drain()
		res := f.registry.BatchApproveDueTransfers(ctx, []string{name}, time.Now().UTC())
		require.Equal(t, []string{name}, res.Succeeded, "failed: %v", res.Failed)
	}

	t.Run("the registry approves: the losing registrar's message names the hosts that lost addresses", func(t *testing.T) {
		autoApprove(moving)
		losing := next(scope1)
		require.NotNil(t, losing)
		assert.Equal(t, entities.PollMsgTransferServerApproved+"; addresses removed from your hosts: ns1."+moving+", ns3."+moving, losing.Message,
			"not ns2, which moved with the domain, nor ns4, which had no address")
		assert.Equal(t, entities.TransferStatusServerApproved, losing.Transfer.Status)
		gaining := next(scope2)
		require.NotNil(t, gaining)
		assert.Contains(t, gaining.Message, entities.PollMsgTransferServerApproved)
		assert.NotContains(t, gaining.Message, "addresses removed", "the gaining registrar's message is about its contacts only")
		assertOneHostModel(t, db, tld)
	})
	t.Run("no host lost an address: the message is the approval alone", func(t *testing.T) {
		autoApprove(plain)
		losing := next(scope1)
		require.NotNil(t, losing)
		assert.Equal(t, entities.PollMsgTransferServerApproved, losing.Message)
	})
	t.Run("the losing registrar approves: it gets no message", func(t *testing.T) {
		_, err := svc.TransferRequest(ctx, scope2, commands.EPPTransferDomainCommand{Name: own, AuthInfo: ptr(code)})
		require.NoError(t, err)
		drain()
		tr, err := svc.TransferApprove(ctx, scope1, own)
		require.NoError(t, err)
		require.Equal(t, entities.TransferStatusClientApproved, tr.Status)
		assert.Nil(t, next(scope1), "it took the step itself")
		gaining := next(scope2)
		require.NotNil(t, gaining)
		assert.NotContains(t, gaining.Message, "addresses removed")
	})
}

func dueNames(due []DueTransfer) []string {
	out := make([]string, len(due))
	for i, d := range due {
		out[i] = d.DomainName
	}
	return out
}

// noLock gives tld's phases a lifecycle policy without a transfer lock, so
// a domain just created can be transferred at once.
func noLock(t *testing.T, db *gorm.DB, tld string) {
	t.Helper()
	zero := 0
	policy, err := entities.NewLifecyclePolicy("nolock-"+tld, "", entities.LifecycleSettings{TransferLockPeriod: &zero})
	require.NoError(t, err)
	policy.UpdatedAt = time.Now().UTC()
	require.NoError(t, postgres.NewLifecyclePolicyRepository(db).SavePolicy(context.Background(), policy, func(*entities.LifecyclePolicy) ([]entities.DomainEvent, error) { return nil, nil }))
	require.NoError(t, db.Exec("UPDATE phases SET lifecycle_policy_name = ? WHERE tld_name = ?", policy.Name, tld).Error)
}

// assertOneHostModel asserts what ADR 0006 (amended 2026-12-24) says of the
// hosts of tld as stored: no domain has a nameserver another registrar
// holds, and no host under a registered name holds addresses unless that
// name's sponsor holds it.
func assertOneHostModel(t *testing.T, db *gorm.DB, tld string) {
	t.Helper()
	var cross []string
	require.NoError(t, db.Raw(`SELECT d.name || ' (' || d.cl_id || ') -> ' || h.name || ' (' || h.cl_id || ')'
		FROM domain_hosts dh JOIN domains d ON d.ro_id = dh.domain_ro_id JOIN hosts h ON h.ro_id = dh.host_ro_id
		WHERE d.tld_name = ? AND d.cl_id <> h.cl_id`, tld).Scan(&cross).Error)
	assert.Empty(t, cross, "a domain's nameservers are its sponsor's host objects")
	var foreign []string
	require.NoError(t, db.Raw(`SELECT h.name || ' (' || h.cl_id || ') under ' || d.name || ' (' || d.cl_id || ')'
		FROM hosts h JOIN domains d ON (h.name = d.name OR reverse(h.name) LIKE reverse('.' || d.name) || '%')
		WHERE d.tld_name = ? AND d.cl_id <> h.cl_id
		AND EXISTS (SELECT 1 FROM host_addresses ha WHERE ha.host_ro_id = h.ro_id)`, tld).Scan(&foreign).Error)
	assert.Empty(t, foreign, "a registrar's host under another registrar's domain holds no addresses")
}

// TestTransferHostsOverPostgres approves transfers over the Postgres
// repositories with a host of every kind entities.PlanTransferHosts tells
// apart, there and back, and checks what is stored against the one host
// model: links, addresses and the zone's glue.
func TestTransferHostsOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	ctx, db, tld, rar1, rar2 := context.Background(), f.db, f.tld, f.rar1, f.rar2
	scope1, scope2 := entities.RegistrarClID(rar1), entities.RegistrarClID(rar2)
	transfers := postgres.NewDomainTransferRepository(db, "EPPTEST")
	f.registry.SetTransferRepo(transfers)
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: f.domainRepo, NNDNs: postgres.NewGormNNDNRepository(db), TLDs: f.tldRepo, Phases: postgres.NewGormPhaseRepository(db),
		Contacts: postgres.NewContactRepository(db, "EPPTEST"), Hosts: f.hostRepo, Registrars: postgres.NewGormRegistrarRepository(db),
		Transfers: transfers, Register: f.registry,
	})
	hosts := NewEPPHostService(EPPHostServiceDeps{Hosts: f.hostRepo, Domains: f.domainRepo, TLDs: f.tldRepo, Roids: f.roids})
	require.NoError(t, NewAccreditationService(postgres.NewAccreditationRepository(db), postgres.NewGormRegistrarRepository(db), f.tldRepo, f.events).
		CreateAccreditation(ctx, tld, rar2))
	noLock(t, db, tld)

	const code = "Tr4nsf3r-C0de-Xq9#Lm2!" // #nosec G101 -- a test fixture's authInfo, not a credential
	const addr1, addr2, addr3, addr4 = "208.77.190.196", "208.77.190.197", "208.77.190.198", "208.77.190.199"
	// rar1 sponsors a, b and c; b is the one that moves. Each has rar1's
	// external ns1.<rar1>.net from its creation; shared is an external name
	// both registrars hold already.
	a, b, c := "a."+tld, "b."+tld, "c."+tld
	shared := "ns.shared" + tld + ".net"
	domain := func(scope entities.RegistrarClID, name string) {
		t.Helper()
		_, err := svc.Create(ctx, scope, commands.EPPCreateDomainCommand{
			Name: name, RegistrantID: "c" + scope.String(), Contacts: []commands.EPPDomainContact{{Type: "tech", ID: "c" + scope.String()}},
			HostNames: []string{"ns1." + scope.String() + ".net"}, AuthInfo: code,
		})
		require.NoError(t, err)
	}
	host := func(scope entities.RegistrarClID, name string, addrs ...string) {
		t.Helper()
		cmd := commands.EPPCreateHostCommand{Name: name}
		for _, a := range addrs {
			cmd.Addresses = append(cmd.Addresses, commands.EPPHostAddress{Address: a})
		}
		_, err := hosts.Create(ctx, scope, cmd)
		require.NoError(t, err)
	}
	use := func(scope entities.RegistrarClID, name string, hostNames ...string) {
		t.Helper()
		_, err := svc.Update(ctx, scope, commands.EPPUpdateDomainCommand{Name: name, AddHostNames: hostNames})
		require.NoError(t, err)
	}
	for _, n := range []string{a, b, c} {
		domain(scope1, n)
	}
	host(scope1, "ns1."+b, addr1) // under b, used by b and c: rar1 keeps it for c
	host(scope1, "ns2."+b, addr2) // under b, used by b alone: it moves
	host(scope1, "ns3."+b, addr3) // under b, used by c alone
	host(scope1, "ns1."+a, addr4) // under a, rar1's own domain, used by b and c
	host(scope1, shared)
	host(scope2, shared) // the gaining registrar holds this name already
	// A name stored in a form entities.NewHost would rewrite, as an import
	// can leave one: the transfer keeps it as stored and is not held up.
	odd := "NS.Odd" + tld + ".NET"
	host(scope1, strings.ToLower(odd))
	use(scope1, b, "ns1."+b, "ns2."+b, "ns1."+a, shared, strings.ToLower(odd))
	require.NoError(t, db.Exec("UPDATE hosts SET name = ? WHERE name = ? AND cl_id = ?", odd, strings.ToLower(odd), rar1).Error)
	use(scope1, c, "ns1."+b, "ns3."+b, "ns1."+a)

	row := func(name, clid string) *postgres.Host {
		t.Helper()
		var h postgres.Host
		if err := db.Where("name = ? AND cl_id = ?", name, clid).First(&h).Error; err != nil {
			return nil
		}
		return &h
	}
	addresses := func(h *postgres.Host) []string {
		t.Helper()
		require.NotNil(t, h)
		var out []string
		require.NoError(t, db.Table("host_addresses").Where("host_ro_id = ?", h.RoID).Order("address").Pluck("address", &out).Error)
		return out
	}
	nameservers := func(name string) map[string]string {
		t.Helper()
		dom, err := f.domainRepo.GetDomainByName(ctx, name, true)
		require.NoError(t, err)
		out := map[string]string{}
		for _, h := range dom.Hosts {
			out[h.Name.String()] = h.ClID.String()
		}
		return out
	}
	glue := func() map[string][]string {
		t.Helper()
		rrs, err := f.domainRepo.GetActiveDomainGlue(ctx, tld)
		require.NoError(t, err)
		out := map[string][]string{}
		for _, rr := range rrs {
			fields := strings.Fields(rr.String())
			out[strings.TrimSuffix(fields[0], ".")] = append(out[strings.TrimSuffix(fields[0], ".")], fields[len(fields)-1])
		}
		return out
	}
	transfer := func(name string, from, to entities.RegistrarClID) {
		t.Helper()
		_, err := svc.Update(ctx, from, commands.EPPUpdateDomainCommand{Name: name, AuthInfo: ptr(code)})
		require.NoError(t, err)
		_, err = svc.TransferRequest(ctx, to, commands.EPPTransferDomainCommand{Name: name, AuthInfo: ptr(code)})
		require.NoError(t, err)
		tr, err := svc.TransferApprove(ctx, from, name)
		require.NoError(t, err)
		require.Equal(t, entities.TransferStatusClientApproved, tr.Status)
	}

	before := map[string]int64{}
	for _, n := range []string{"ns1." + b, "ns2." + b, "ns3." + b, "ns1." + a, shared} {
		before[n] = row(n, rar1).RoID
	}
	sharedOfGaining := row(shared, rar2).RoID
	glueBefore := glue()
	require.Equal(t, map[string][]string{"ns1." + b: {addr1}, "ns2." + b: {addr2}, "ns3." + b: {addr3}, "ns1." + a: {addr4}}, glueBefore)
	assertOneHostModel(t, db, tld)

	transfer(b, scope1, scope2)

	t.Run("every nameserver of the transferred domain is the gaining registrar's host", func(t *testing.T) {
		assert.Equal(t, map[string]string{"ns1." + rar1 + ".net": rar2, "ns1." + b: rar2, "ns2." + b: rar2, "ns1." + a: rar2, shared: rar2, odd: rar2}, nameservers(b))
	})
	t.Run("the losing registrar's other domain keeps its own hosts", func(t *testing.T) {
		assert.Equal(t, map[string]string{"ns1." + rar1 + ".net": rar1, "ns1." + b: rar1, "ns3." + b: rar1, "ns1." + a: rar1}, nameservers(c))
	})
	t.Run("no link crosses sponsors, and no registrar holds addresses under another's domain", func(t *testing.T) {
		assertOneHostModel(t, db, tld)
	})
	t.Run("a host under the domain that only the domain used moves, with its ROID and address", func(t *testing.T) {
		moved := row("ns2."+b, rar2)
		require.NotNil(t, moved)
		assert.Equal(t, before["ns2."+b], moved.RoID)
		assert.Equal(t, []string{addr2}, addresses(moved))
		assert.Nil(t, row("ns2."+b, rar1))
	})
	t.Run("a host under the domain that another domain uses stays the losing registrar's, without its address; the gaining registrar's own has it", func(t *testing.T) {
		kept := row("ns1."+b, rar1)
		require.NotNil(t, kept)
		assert.Equal(t, before["ns1."+b], kept.RoID)
		assert.Empty(t, addresses(kept))
		assert.True(t, kept.Linked, "c still uses it")
		own := row("ns1."+b, rar2)
		require.NotNil(t, own)
		assert.NotEqual(t, kept.RoID, own.RoID)
		assert.Equal(t, []string{addr1}, addresses(own))
		assert.True(t, own.Linked)
		assert.True(t, own.InBailiwick)
	})
	t.Run("the same for a host under the domain that only the other domain uses", func(t *testing.T) {
		assert.Empty(t, addresses(row("ns3."+b, rar1)))
		own := row("ns3."+b, rar2)
		require.NotNil(t, own, "the glue of the domain goes with it")
		assert.Equal(t, []string{addr3}, addresses(own))
		assert.False(t, own.Linked, "no domain of the gaining registrar uses it")
	})
	t.Run("a host under another of the losing registrar's domains: the gaining registrar's own, without addresses", func(t *testing.T) {
		own := row("ns1."+a, rar2)
		require.NotNil(t, own)
		assert.Empty(t, addresses(own))
		assert.True(t, own.Linked)
		left := row("ns1."+a, rar1)
		assert.Equal(t, before["ns1."+a], left.RoID)
		assert.Equal(t, []string{addr4}, addresses(left), "the losing registrar's is untouched")
	})
	t.Run("a name the gaining registrar already holds is used, not created again", func(t *testing.T) {
		assert.Equal(t, sharedOfGaining, row(shared, rar2).RoID)
		assert.True(t, row(shared, rar2).Linked)
		assert.False(t, row(shared, rar1).Linked, "the losing registrar's is left, unused")
	})
	t.Run("the zone's glue names each host once, from the sponsor of the name above it", func(t *testing.T) {
		// ns3.b is no nameserver of a domain of rar2's, so it is no glue
		// now: c names it, and b's own zone answers for it.
		assert.Equal(t, map[string][]string{"ns1." + b: {addr1}, "ns2." + b: {addr2}, "ns1." + a: {addr4}}, glue())
	})

	t.Run("update: the holder of a host under another registrar's domain adds no addresses, and is not asked for one", func(t *testing.T) {
		// rar1's ns1.b is a nameserver of c and has no addresses.
		_, err := hosts.Update(ctx, scope1, commands.EPPUpdateHostCommand{Name: "ns1." + b, AddAddresses: []commands.EPPHostAddress{{Address: addr1}}})
		require.ErrorIs(t, err, entities.ErrEPPHostAddressNotSponsor)
		_, err = hosts.Update(ctx, scope1, commands.EPPUpdateHostCommand{Name: "ns1." + b, AddStatuses: []string{entities.HostStatusClientUpdateProhibited}})
		require.NoError(t, err, "a linked host with no addresses under another's domain takes a status")
		_, err = hosts.Update(ctx, scope1, commands.EPPUpdateHostCommand{Name: "ns1." + b, RemoveStatuses: []string{entities.HostStatusClientUpdateProhibited}})
		require.NoError(t, err)
		// rar2's ns1.a, the same the other way round.
		_, err = hosts.Update(ctx, scope2, commands.EPPUpdateHostCommand{Name: "ns1." + a, AddAddresses: []commands.EPPHostAddress{{Address: addr4}}})
		require.ErrorIs(t, err, entities.ErrEPPHostAddressNotSponsor)
		assertOneHostModel(t, db, tld)
	})
	t.Run("update: under its own domain a registrar adds addresses, and a nameserver keeps one, as before", func(t *testing.T) {
		_, err := hosts.Update(ctx, scope2, commands.EPPUpdateHostCommand{Name: "ns1." + b, AddAddresses: []commands.EPPHostAddress{{Address: addr3}},
			RemoveAddresses: []commands.EPPHostAddress{{Address: addr1}}})
		require.NoError(t, err)
		_, err = hosts.Update(ctx, scope2, commands.EPPUpdateHostCommand{Name: "ns1." + b, RemoveAddresses: []commands.EPPHostAddress{{Address: addr3}}})
		require.ErrorIs(t, err, entities.ErrEPPHostNeedsAddress)
		_, err = hosts.Update(ctx, scope2, commands.EPPUpdateHostCommand{Name: "ns1." + b, AddAddresses: []commands.EPPHostAddress{{Address: addr1}},
			RemoveAddresses: []commands.EPPHostAddress{{Address: addr3}}})
		require.NoError(t, err)
	})

	// And back: rar1 holds ns1.b and ns3.b already, without addresses, and
	// rar2's ns1.a, ns2.b and shared host are used by b alone.
	transfer(b, scope2, scope1)

	t.Run("back: the registrar's own hosts are used again, and take the glue back", func(t *testing.T) {
		assert.Equal(t, map[string]string{"ns1." + rar1 + ".net": rar1, "ns1." + b: rar1, "ns2." + b: rar1, "ns1." + a: rar1, shared: rar1, odd: rar1}, nameservers(b))
		assert.Equal(t, before["ns1."+b], row("ns1."+b, rar1).RoID, "the host it kept")
		assert.Equal(t, []string{addr1}, addresses(row("ns1."+b, rar1)))
		assert.Equal(t, []string{addr3}, addresses(row("ns3."+b, rar1)))
		assert.Equal(t, before["ns2."+b], row("ns2."+b, rar1).RoID, "moved back")
		assert.Equal(t, before["ns1."+a], row("ns1."+a, rar1).RoID)
		assert.Equal(t, before[shared], row(shared, rar1).RoID)
		for _, n := range []string{"ns1." + b, "ns3." + b} {
			assert.Empty(t, addresses(row(n, rar2)), "%s: what the other registrar is left with holds no addresses", n)
		}
		assertOneHostModel(t, db, tld)
		assert.Equal(t, glueBefore, glue(), "the zone is as it was before either transfer")
	})
}
