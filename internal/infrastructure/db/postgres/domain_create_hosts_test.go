package postgres

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Create links the hosts a command checked only if each is still as it was
// checked, and locks them as an update does (ADR 0006, one host model: a
// host that an approved transfer has just made another registrar's is not
// linked).

// createFixture is a registrar's host, committed, and a domain that names
// it, not yet stored.
type createFixture struct {
	s    *DomainSuite
	repo *DomainRepository
	host *entities.Host
	id   int64
	dom  *entities.Domain
}

func (s *DomainSuite) createFixture(n int) *createFixture {
	ctx := context.Background()
	hosts := NewGormHostRepository(s.db, "APEX")
	h, err := entities.NewHost(fmt.Sprintf("ns%d.createlock.example", n), fmt.Sprintf("88%d_HOST-APEX", n), s.rarClid)
	s.Require().NoError(err)
	created, err := hosts.CreateHost(ctx, h)
	s.Require().NoError(err)
	id, err := created.RoID.Int64()
	s.Require().NoError(err)
	// As a command reads it before it writes.
	read, err := hosts.GetHostByRoid(ctx, id)
	s.Require().NoError(err)

	d, err := entities.NewDomain(fmt.Sprintf("88%d_DOM-APEX", n), fmt.Sprintf("createlock%d.%s", n, s.tld), s.rarClid, "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	d.RegistrantID, d.AdminID, d.TechID, d.BillingID = "myTestContact007", "myTestContact007", "myTestContact007", "myTestContact007"
	d.Hosts = []*entities.Host{read}
	d.Status.Inactive = false

	f := &createFixture{s: s, repo: NewDomainRepository(s.db, "APEX"), host: read, id: id, dom: d}
	s.T().Cleanup(func() {
		s.db.Exec("DELETE FROM domain_hosts WHERE host_ro_id = ?", id)
		s.db.Exec("DELETE FROM domains WHERE name = ?", d.Name.String())
		s.db.Exec("DELETE FROM hosts WHERE ro_id = ?", id)
	})
	return f
}

// nothingWritten requires that the refused create left no domain and no
// link.
func (f *createFixture) nothingWritten() {
	var n int64
	f.s.Require().NoError(f.s.db.Table("domains").Where("name = ?", f.dom.Name.String()).Count(&n).Error)
	f.s.Equal(int64(0), n, "no domain")
	f.s.Require().NoError(f.s.db.Table("domain_hosts").Where("host_ro_id = ?", f.id).Count(&n).Error)
	f.s.Equal(int64(0), n, "no link")
	var stored Host
	f.s.Require().NoError(f.s.db.First(&stored, f.id).Error)
	f.s.False(stored.Linked, "the host is not marked linked")
}

// otherRegistrar is a second registrar, for a host to change sponsor to.
func (s *DomainSuite) otherRegistrar() string {
	const clid = "createlockRar2"
	repo := NewGormRegistrarRepository(s.db)
	_ = repo.Delete(context.Background(), clid)
	rar, err := entities.NewRegistrar(clid, "createlockRar2Name", "createlock2@example.com", 197, getValidRegistrarPostalInfoArr())
	s.Require().NoError(err)
	_, err = repo.Create(context.Background(), rar)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = repo.Delete(context.Background(), clid) })
	return clid
}

func (s *DomainSuite) TestCreate_LinksHostsAsChecked() {
	f := s.createFixture(1)
	addr := netip.MustParseAddr("192.0.2.53")
	_, err := NewGormHostAddressRepository(s.db).CreateHostAddress(context.Background(), f.id, &addr)
	s.Require().NoError(err)
	s.T().Cleanup(func() { s.db.Exec("DELETE FROM host_addresses WHERE host_ro_id = ?", f.id) })
	created, err := f.repo.Create(context.Background(), f.dom)
	s.Require().NoError(err)
	s.Require().Len(created.Hosts, 1)
	s.Equal(f.host.RoID, created.Hosts[0].RoID)
	s.True(created.Hosts[0].Status.Linked, "the stored flag, read back")
	s.Equal([]netip.Addr{addr}, created.Hosts[0].Addresses, "returned with its addresses, as the event records it")

	var stored Host
	s.Require().NoError(s.db.First(&stored, f.id).Error)
	s.True(stored.Linked)
	s.True(stored.UpdatedAt.After(f.host.UpdatedAt), "the link advances the host's version, so a host update that read it before is refused")

	// The same reading of the host is stale now: a second domain naming it
	// is checked again.
	second, err := entities.NewDomain("889_DOM-APEX", "createlock9."+s.tld, s.rarClid, "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	second.RegistrantID, second.AdminID, second.TechID, second.BillingID = "myTestContact007", "myTestContact007", "myTestContact007", "myTestContact007"
	second.Hosts = []*entities.Host{f.host}
	_, err = f.repo.Create(context.Background(), second)
	s.Require().ErrorIs(err, entities.ErrDomainChanged)
}

func (s *DomainSuite) TestCreate_RefusesAHostChangedSinceItWasChecked() {
	ctx := context.Background()
	s.Run("another version", func() {
		f := s.createFixture(2)
		s.Require().NoError(s.db.Exec("UPDATE hosts SET updated_at = ? WHERE ro_id = ?", time.Now().UTC().Add(time.Second), f.id).Error)
		_, err := f.repo.Create(ctx, f.dom)
		s.Require().ErrorIs(err, entities.ErrDomainChanged)
		f.nothingWritten()
	})
	s.Run("another sponsor, even at the same version", func() {
		f := s.createFixture(3)
		s.Require().NoError(s.db.Exec("UPDATE hosts SET cl_id = ? WHERE ro_id = ?", s.otherRegistrar(), f.id).Error)
		_, err := f.repo.Create(ctx, f.dom)
		s.Require().ErrorIs(err, entities.ErrDomainChanged)
		f.nothingWritten()
	})
	s.Run("deleted", func() {
		f := s.createFixture(4)
		s.Require().NoError(s.db.Exec("DELETE FROM hosts WHERE ro_id = ?", f.id).Error)
		_, err := f.repo.Create(ctx, f.dom)
		s.Require().ErrorIs(err, entities.ErrDomainChanged)
		var n int64
		s.Require().NoError(s.db.Table("domains").Where("name = ?", f.dom.Name.String()).Count(&n).Error)
		s.Equal(int64(0), n)
	})
	s.Run("a name already registered is still that, not a changed host", func() {
		f := s.createFixture(5)
		_, err := f.repo.Create(ctx, f.dom)
		s.Require().NoError(err)
		_, err = f.repo.Create(ctx, f.dom)
		s.Require().ErrorIs(err, entities.ErrDomainAlreadyExists)
	})
}

// The race the lock closes: an approved transfer holds the host's row while
// it makes the host the gaining registrar's. A create that checked the host
// before waits for the row, then finds it changed.
func (s *DomainSuite) TestCreate_WaitsForAHostBeingMovedAndIsRefused() {
	f := s.createFixture(6)
	gaining := s.otherRegistrar()

	approval := s.db.Begin()
	defer approval.Rollback()
	// As moveHostsWithDomain locks and moves a host.
	var locked []int64
	s.Require().NoError(approval.Raw("SELECT ro_id FROM hosts WHERE ro_id IN ? ORDER BY ro_id FOR UPDATE", []int64{f.id}).Scan(&locked).Error)
	s.Require().NoError(approval.Exec("UPDATE hosts SET cl_id = ?, up_rr = ?, updated_at = ? WHERE ro_id = ?", gaining, gaining, time.Now().UTC(), f.id).Error)

	done := make(chan error, 1)
	go func() {
		_, err := f.repo.Create(context.Background(), f.dom)
		done <- err
	}()
	select {
	case err := <-done:
		s.FailNow("the create did not wait for the host's row", "it returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	s.Require().NoError(approval.Commit().Error)

	select {
	case err := <-done:
		s.Require().ErrorIs(err, entities.ErrDomainChanged)
	case <-time.After(10 * time.Second):
		s.FailNow("the create did not return once the host's row was released")
	}
	f.nothingWritten()
	var stored Host
	s.Require().NoError(s.db.First(&stored, f.id).Error)
	s.Equal(gaining, stored.ClID, "the host is the gaining registrar's, and no domain of the other registrar names it")
}
