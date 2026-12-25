package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// failingTombstones refuses every tombstone, as a database refusing the row
// would.
type failingTombstones struct {
	repositories.TombstoneRepository
}

func (failingTombstones) CreateTombstone(context.Context, *entities.DomainTombstone) (*entities.DomainTombstone, error) {
	return nil, errors.New("tombstones unavailable")
}

// purgeFixture is the EPP fixture with a tombstone repository, as the admin
// API and the lifecycle worker wire the DomainService, and the helpers the
// purge tests share.
type purgeFixture struct {
	*eppFixture
	t          *testing.T
	tombstones *postgres.GormTombstoneRepository
}

func newPurgeFixture(t *testing.T) *purgeFixture {
	t.Helper()
	f := newEPPFixture(t)
	tombstones := postgres.NewGormTombstoneRepository(f.db)
	f.registry.SetTombstoneRepo(tombstones)
	return &purgeFixture{eppFixture: f, t: t, tombstones: tombstones}
}

// purgeable registers label under the fixture's TLD with hosts nameservers
// of its registrar's, and puts it past its purge date. It returns the
// domain as stored.
func (f *purgeFixture) purgeable(label string, hosts int) *entities.Domain {
	f.t.Helper()
	ctx := context.Background()
	hostSvc := NewHostService(f.hostRepo, postgres.NewGormHostAddressRepository(f.db), f.roids, f.events)
	names := make([]string, hosts)
	for i := range names {
		names[i] = fmt.Sprintf("ns%d.%s-%s.net", i+1, label, f.tld)
		_, err := hostSvc.CreateHost(ctx, &commands.CreateHostCommand{
			Name: names[i], ClID: entities.ClIDType(f.rar1), CrRr: entities.ClIDType(f.rar1),
		})
		require.NoError(f.t, err)
	}
	name := label + "." + f.tld
	_, err := f.domains.Create(ctx, entities.RegistrarClID(f.rar1), commands.EPPCreateDomainCommand{
		Name: name, Period: 1, PeriodUnit: "y", RegistrantID: "c" + f.rar1,
		Contacts:  []commands.EPPDomainContact{{Type: "tech", ID: "c" + f.rar1}},
		HostNames: names,
	})
	require.NoError(f.t, err)
	require.NoError(f.t, f.db.Exec("UPDATE domains SET pending_delete = true, purge_date = ? WHERE name = ?",
		time.Now().UTC().Add(-time.Hour), name).Error)
	d, err := f.domainRepo.GetDomainByName(ctx, name, true)
	require.NoError(f.t, err)
	require.Len(f.t, d.Hosts, hosts)
	require.True(f.t, d.CanBePurged())
	return d
}

func (f *purgeFixture) count(table, where string, args ...any) int64 {
	f.t.Helper()
	var n int64
	require.NoError(f.t, f.db.Table(table).Where(where, args...).Count(&n).Error)
	return n
}

// purged asserts what a purge of d leaves: no domain, no host links, its
// hosts kept and no longer linked, one domain.purged event and exactly one
// tombstone, with the fields the single-domain path has always written.
func (f *purgeFixture) purged(d *entities.Domain) {
	f.t.Helper()
	ctx := context.Background()
	name, roid := d.Name.String(), d.RoID.String()
	_, err := f.domainRepo.GetDomainByName(ctx, name, false)
	assert.ErrorIs(f.t, err, entities.ErrDomainNotFound)
	id, err := d.RoID.Int64()
	require.NoError(f.t, err)
	assert.Zero(f.t, f.count("domain_hosts", "domain_ro_id = ?", id), "no host link is left")
	for _, h := range d.Hosts {
		stored, err := f.hostRepo.GetHostByRoid(ctx, mustInt64(f.t, h.RoID))
		require.NoError(f.t, err, "the host object outlives the domain")
		assert.False(f.t, stored.Status.Linked, "%s is no longer linked", h.Name)
	}
	assert.Equal(f.t, int64(1), f.count("domain_events", "subject = ? AND type = ?", name, "domain.purged"))
	assert.Equal(f.t, int64(1), f.count("domain_events", "type = ? AND ro_id = ?", "domain.purged", roid),
		"the event carries the ROID the backfill matches tombstones on")

	assert.Equal(f.t, int64(1), f.count("domain_tombstones", "name = ?", name), "exactly one tombstone")
	ts, err := f.tombstones.GetTombstoneByRoID(ctx, roid)
	require.NoError(f.t, err)
	assert.Equal(f.t, d.Name, ts.Name)
	assert.Equal(f.t, d.UName, ts.UName)
	assert.Equal(f.t, d.TLDName, ts.TLDName)
	assert.Equal(f.t, d.ClID.String(), ts.RegistrarClID)
	assert.WithinDuration(f.t, d.CreatedAt, ts.RegisteredAt, time.Second)
	assert.Nil(f.t, ts.ExpiredAt, "it had not expired: its expiry date is a year out")
	assert.WithinDuration(f.t, time.Now(), ts.PurgedAt, time.Minute)
	assert.Equal(f.t, ts.PurgedAt.Unix(), ts.CreatedAt.Unix())
	assert.Equal(f.t, "expired", ts.PurgeReason, "pendingDelete when it was purged")
	assert.Equal(f.t, d.DropCatch, ts.DropCatch)

	// The snapshot is the domain as it was before the purge touched it:
	// nameservers included, the transfer code not.
	raw, err := json.Marshal(ts.LastSnapshot)
	require.NoError(f.t, err)
	var snapshot struct {
		Name  string
		Hosts []struct{ Name string }
	}
	require.NoError(f.t, json.Unmarshal(raw, &snapshot))
	assert.Equal(f.t, name, snapshot.Name)
	assert.Len(f.t, snapshot.Hosts, len(d.Hosts))
}

// inPlace asserts that d is exactly as it was: stored, with every host
// link, and with nothing a purge writes.
func (f *purgeFixture) inPlace(d *entities.Domain) {
	f.t.Helper()
	stored, err := f.domainRepo.GetDomainByName(context.Background(), d.Name.String(), true)
	require.NoError(f.t, err, "the domain is still there")
	assert.Len(f.t, stored.Hosts, len(d.Hosts), "with its nameservers")
	assert.False(f.t, stored.Status.Inactive)
	assert.Zero(f.t, f.count("domain_tombstones", "name = ?", d.Name.String()))
	assert.Zero(f.t, f.count("domain_events", "subject = ? AND type IN ?", d.Name.String(),
		[]string{"domain.purged", "domain.hosts_cleared"}), "and no event says otherwise")
	assert.Zero(f.t, f.count("nndns", "name = ?", d.Name.String()))
}

func mustInt64(t *testing.T, r entities.RoidType) int64 {
	t.Helper()
	id, err := r.Int64()
	require.NoError(t, err)
	return id
}

// The purge loop purges a domain whatever its number of nameservers. From
// three on it used to fail as "host removal failed: host not found" on
// every run: RemoveAllDomainHosts ranged over the slice it was removing
// from.
func TestBatchPurgeDomainsRemovesEveryHost(t *testing.T) {
	f := newPurgeFixture(t)
	var doms []*entities.Domain
	var names []string
	for _, n := range []int{1, 2, 3, 4, 8} {
		d := f.purgeable(fmt.Sprintf("hosts%d", n), n)
		doms, names = append(doms, d), append(names, d.Name.String())
	}

	res := f.registry.BatchPurgeDomains(context.Background(), testPlatformScope, names)

	assert.Empty(t, res.Failed)
	assert.Empty(t, res.Skipped)
	assert.ElementsMatch(t, names, res.Succeeded)
	for _, d := range doms {
		t.Run(fmt.Sprintf("%d hosts", len(d.Hosts)), func(t *testing.T) {
			f.t = t
			f.purged(d)
		})
	}
	f.t = t

	t.Run("a second run of the same batch skips them all and writes nothing", func(t *testing.T) {
		before, err := f.tombstones.GetTombstoneByRoID(context.Background(), doms[2].RoID.String())
		require.NoError(t, err)

		again := f.registry.BatchPurgeDomains(context.Background(), testPlatformScope, names)

		assert.ElementsMatch(t, names, again.Skipped)
		assert.Empty(t, again.Succeeded)
		assert.Empty(t, again.Failed)
		for _, name := range names {
			assert.Equal(t, int64(1), f.count("domain_tombstones", "name = ?", name))
			assert.Equal(t, int64(1), f.count("domain_events", "subject = ? AND type = ?", name, "domain.purged"))
		}
		after, err := f.tombstones.GetTombstoneByRoID(context.Background(), doms[2].RoID.String())
		require.NoError(t, err)
		assert.Equal(t, before.PurgedAt, after.PurgedAt, "the tombstone is the first run's")
	})

	t.Run("the backfill has nothing to add for them", func(t *testing.T) {
		// What TombstoneBackfill counts as left to do: purge events whose
		// ROID has no tombstone.
		var missing int64
		require.NoError(t, f.db.Raw(`SELECT COUNT(*) FROM domain_events e
			WHERE e.type = 'domain.purged' AND e.subject IN ?
			AND NOT EXISTS (SELECT 1 FROM domain_tombstones t WHERE t.ro_id = e.ro_id)`, names).Scan(&missing).Error)
		assert.Zero(t, missing)
	})
}

// The single-domain purge and the batch share one path: the same purge,
// the same tombstone.
func TestPurgeDomainLeavesTheSameTombstone(t *testing.T) {
	f := newPurgeFixture(t)
	d := f.purgeable("single", 3)

	require.NoError(t, f.registry.PurgeDomain(context.Background(), testPlatformScope, d.Name.String()))

	f.purged(d)
	assert.ErrorIs(t, f.registry.PurgeDomain(context.Background(), testPlatformScope, d.Name.String()),
		entities.ErrDomainNotFound, "purged once")
}

// A drop-caught domain leaves its NNDN and its tombstone together.
func TestPurgeOfADropCaughtDomain(t *testing.T) {
	f := newPurgeFixture(t)
	d := f.purgeable("dropcatch", 2)
	require.NoError(t, f.db.Exec("UPDATE domains SET drop_catch = true WHERE name = ?", d.Name.String()).Error)
	d.DropCatch = true

	res := f.registry.BatchPurgeDomains(context.Background(), testPlatformScope, []string{d.Name.String()})

	require.Empty(t, res.Failed)
	f.purged(d)
	assert.Equal(t, int64(1), f.count("nndns", "name = ?", d.Name.String()))
}

// A purge and its tombstone are one transaction: when the tombstone cannot
// be written the purge fails, and the domain, its nameservers and the
// event log are as they were.
func TestPurgeWithoutItsTombstonePurgesNothing(t *testing.T) {
	f := newPurgeFixture(t)
	ctx := context.Background()

	t.Run("the batch: the tombstone is refused", func(t *testing.T) {
		f.t = t
		d := f.purgeable("refused", 3)
		require.NoError(t, f.db.Exec("UPDATE domains SET drop_catch = true WHERE name = ?", d.Name.String()).Error)
		f.registry.SetTombstoneRepo(failingTombstones{})
		defer f.registry.SetTombstoneRepo(f.tombstones)

		res := f.registry.BatchPurgeDomains(ctx, testPlatformScope, []string{d.Name.String()})

		require.Len(t, res.Failed, 1)
		assert.Contains(t, res.Failed[0].Error, "tombstone save failed: tombstones unavailable")
		assert.Empty(t, res.Succeeded)
		assert.Empty(t, res.Skipped)
		f.inPlace(d)
	})

	t.Run("the single purge: the tombstone is refused", func(t *testing.T) {
		f.t = t
		d := f.purgeable("refused1", 3)
		f.registry.SetTombstoneRepo(failingTombstones{})
		defer f.registry.SetTombstoneRepo(f.tombstones)

		err := f.registry.PurgeDomain(ctx, testPlatformScope, d.Name.String())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "tombstones unavailable")
		f.inPlace(d)
	})

	t.Run("a process with nowhere to write tombstones purges nothing", func(t *testing.T) {
		f.t = t
		d := f.purgeable("nowhere", 3)
		f.registry.SetTombstoneRepo(nil)
		defer f.registry.SetTombstoneRepo(f.tombstones)

		err := f.registry.PurgeDomain(ctx, testPlatformScope, d.Name.String())
		assert.ErrorIs(t, err, entities.ErrTombstoneNotConfigured)
		res := f.registry.BatchPurgeDomains(ctx, testPlatformScope, []string{d.Name.String()})
		require.Len(t, res.Failed, 1)
		assert.Contains(t, res.Failed[0].Error, entities.ErrTombstoneNotConfigured.Error())
		f.inPlace(d)
	})

	t.Run("and once it can be written, the same domain is purged", func(t *testing.T) {
		f.t = t
		d, err := f.domainRepo.GetDomainByName(ctx, "nowhere."+f.tld, true)
		require.NoError(t, err)
		res := f.registry.BatchPurgeDomains(ctx, testPlatformScope, []string{d.Name.String()})
		require.Empty(t, res.Failed)
		f.purged(d)
	})
}
