package postgres

import (
	"context"
	"fmt"
	"net/netip"
	"sort"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"gorm.io/gorm"
)

// glueFixture builds hosts and domains inside one transaction of the
// DomainSuite, for the cases of GetActiveDomainGlue. Hosts are created with
// InBailiwick unset, as an import leaves them: glue is decided by name and
// by the zone, never by that flag.
type glueFixture struct {
	s    *DomainSuite
	tx   *gorm.DB
	repo *DomainRepository
	n    int
}

func (s *DomainSuite) glueFixture() (*glueFixture, func()) {
	tx := s.db.Begin()
	return &glueFixture{s: s, tx: tx, repo: NewDomainRepository(tx, "APEX")}, func() { tx.Rollback() }
}

// host creates a host of the suite's registrar with the given addresses.
func (f *glueFixture) host(name string, addrs ...string) *entities.Host {
	return f.hostOf("domaintestRar", name, addrs...)
}

// hostOf creates a host sponsored by clid with the given addresses.
func (f *glueFixture) hostOf(clid, name string, addrs ...string) *entities.Host {
	f.n++
	h, err := entities.NewHost(name, fmt.Sprintf("77%d_HOST-APEX", f.n), clid)
	f.s.Require().NoError(err)
	created, err := NewGormHostRepository(f.tx, "APEX").CreateHost(context.Background(), h)
	f.s.Require().NoError(err)
	id, err := created.RoID.Int64()
	f.s.Require().NoError(err)
	for _, a := range addrs {
		addr, err := netip.ParseAddr(a)
		f.s.Require().NoError(err)
		_, err = NewGormHostAddressRepository(f.tx).CreateHostAddress(context.Background(), id, &addr)
		f.s.Require().NoError(err)
	}
	return created
}

// domain creates a domain with hosts as its nameservers; status, when given,
// changes it before it is stored.
func (f *glueFixture) domain(name string, hosts []*entities.Host, status func(*entities.DomainStatus)) {
	f.domainOf("domaintestRar", name, hosts, status)
}

// domainOf is domain for a domain sponsored by clid.
func (f *glueFixture) domainOf(clid, name string, hosts []*entities.Host, status func(*entities.DomainStatus)) {
	f.n++
	d, err := entities.NewDomain(fmt.Sprintf("77%d_DOM-APEX", f.n), name, clid, "Tr4nsf3r-C0de-Xq9#Lm2!")
	f.s.Require().NoError(err)
	d.RegistrantID, d.AdminID, d.TechID, d.BillingID = "myTestContact007", "myTestContact007", "myTestContact007", "myTestContact007"
	// As a command reads them before it writes: Create links a host only
	// if it is still at the version it was read with, and each link
	// advances it.
	for _, h := range hosts {
		id, err := h.RoID.Int64()
		f.s.Require().NoError(err)
		read, err := NewGormHostRepository(f.tx, "APEX").GetHostByRoid(context.Background(), id)
		f.s.Require().NoError(err)
		d.Hosts = append(d.Hosts, read)
	}
	d.Status.Inactive = len(hosts) == 0
	if status != nil {
		status(&d.Status)
	}
	_, err = f.repo.Create(context.Background(), d)
	f.s.Require().NoError(err)
}

// glue is the zone's glue for tld, as "name type address", sorted.
func (f *glueFixture) glue(tld string) []string {
	rrs, err := f.repo.GetActiveDomainGlue(context.Background(), tld)
	f.s.Require().NoError(err)
	out := []string{}
	for _, rr := range rrs {
		var typ, addr string
		_, err := fmt.Sscanf(rr.String(), rr.Header().Name+"\t3600\tIN\t%s\t%s", &typ, &addr)
		f.s.Require().NoError(err, rr.String())
		out = append(out, rr.Header().Name+" "+typ+" "+addr)
	}
	sort.Strings(out)
	return out
}

const glueTLD, glueOtherTLD = "domaintesttld", "domaintesttld0"

// A host of one TLD that is also a nameserver of a domain of another TLD is
// out of that other zone's bailiwick: its addresses are published only in
// its own TLD's zone.
func (s *DomainSuite) TestGlue_OtherTLDGetsNone() {
	f, done := s.glueFixture()
	defer done()
	ns := f.host("ns1.a."+glueTLD, "192.0.2.1")
	f.domain("a."+glueTLD, []*entities.Host{ns}, nil)
	f.domain("b."+glueOtherTLD, []*entities.Host{ns}, nil)

	s.Equal([]string{"ns1.a." + glueTLD + ". A 192.0.2.1"}, f.glue(glueTLD))
	s.Empty(f.glue(glueOtherTLD))
}

// A host under no TLD of the zone gets no glue, whatever its flag says and
// whatever addresses it was stored with.
func (s *DomainSuite) TestGlue_ExternalHostGetsNone() {
	f, done := s.glueFixture()
	defer done()
	ns := f.host("ns1.example.net", "192.0.2.1")
	s.Require().NoError(f.tx.Exec("UPDATE hosts SET in_bailiwick = true WHERE name = ?", "ns1.example.net").Error)
	f.domain("a."+glueTLD, []*entities.Host{ns}, nil)

	s.Empty(f.glue(glueTLD))
}

// A host that several domains of the TLD use is published once per address.
func (s *DomainSuite) TestGlue_OncePerAddress() {
	f, done := s.glueFixture()
	defer done()
	ns := f.host("ns1.a."+glueTLD, "192.0.2.1", "2001:db8::1")
	f.domain("a."+glueTLD, []*entities.Host{ns}, nil)
	f.domain("b."+glueTLD, []*entities.Host{ns}, nil)
	f.domain("c."+glueTLD, []*entities.Host{ns}, nil)

	s.Equal([]string{
		"ns1.a." + glueTLD + ". A 192.0.2.1",
		"ns1.a." + glueTLD + ". AAAA 2001:db8::1",
	}, f.glue(glueTLD))
}

// A host whose own domain is not delegated gets no glue through another
// domain that uses it: with no zone cut above it the address would be
// authoritative data of the TLD, and orphan glue (SAC048).
func (s *DomainSuite) TestGlue_NoneWhenOwnDomainNotDelegated() {
	for name, status := range map[string]func(*entities.DomainStatus){
		"clientHold":    func(st *entities.DomainStatus) { st.ClientHold = true },
		"serverHold":    func(st *entities.DomainStatus) { st.ServerHold = true },
		"pendingDelete": func(st *entities.DomainStatus) { st.PendingDelete = true },
	} {
		s.Run(name, func() {
			f, done := s.glueFixture()
			defer done()
			ns := f.host("ns1.a."+glueTLD, "192.0.2.1")
			f.domain("a."+glueTLD, []*entities.Host{ns}, status)
			f.domain("b."+glueTLD, []*entities.Host{ns}, nil)

			s.Empty(f.glue(glueTLD))
		})
	}
	s.Run("inactive", func() {
		f, done := s.glueFixture()
		defer done()
		ns := f.host("ns1.a."+glueTLD, "192.0.2.1")
		f.domain("a."+glueTLD, nil, nil)
		f.domain("b."+glueTLD, []*entities.Host{ns}, nil)

		s.Empty(f.glue(glueTLD))
	})
	s.Run("not registered", func() {
		f, done := s.glueFixture()
		defer done()
		ns := f.host("ns1.a."+glueTLD, "192.0.2.1")
		f.domain("b."+glueTLD, []*entities.Host{ns}, nil)

		s.Empty(f.glue(glueTLD))
	})
}

// A host that only domains out of the zone use gets no glue: nothing in the
// zone refers to it.
func (s *DomainSuite) TestGlue_NoneWhenNoDelegatedDomainUsesIt() {
	f, done := s.glueFixture()
	defer done()
	ns, other := f.host("ns1.a."+glueTLD, "192.0.2.1"), f.host("ns1.example.net")
	f.domain("a."+glueTLD, []*entities.Host{other}, nil)
	f.domain("b."+glueTLD, []*entities.Host{ns}, func(st *entities.DomainStatus) { st.ClientHold = true })

	s.Empty(f.glue(glueTLD))
}

// In-domain glue at any depth: a host two labels below its domain.
func (s *DomainSuite) TestGlue_HostDeeperBelowItsDomain() {
	f, done := s.glueFixture()
	defer done()
	ns := f.host("ns1.sub.a."+glueTLD, "192.0.2.1")
	f.domain("a."+glueTLD, []*entities.Host{ns}, nil)

	s.Equal([]string{"ns1.sub.a." + glueTLD + ". A 192.0.2.1"}, f.glue(glueTLD))
}

// Sibling glue: a host below one delegated domain of the TLD that only
// another uses. Two domains that serve each other resolve on nothing else.
func (s *DomainSuite) TestGlue_SiblingDomains() {
	f, done := s.glueFixture()
	defer done()
	nsA, nsB := f.host("ns1.a."+glueTLD, "192.0.2.1"), f.host("ns1.b."+glueTLD, "192.0.2.2")
	f.domain("a."+glueTLD, []*entities.Host{nsB}, nil)
	f.domain("b."+glueTLD, []*entities.Host{nsA}, nil)

	s.Equal([]string{
		"ns1.a." + glueTLD + ". A 192.0.2.1",
		"ns1.b." + glueTLD + ". A 192.0.2.2",
	}, f.glue(glueTLD))
}

// Host names are unique per registrar only. A host that another registrar
// holds under a domain it does not sponsor gets no glue there, whether its
// address differs from the sponsor's host or repeats it.
func (s *DomainSuite) TestGlue_OnlyTheDomainSponsorsHost() {
	f, done := s.glueFixture()
	defer done()
	other, err := entities.NewRegistrar("gluetestRar2", "glueRar2Name", "email2@gobro.com", 198, getValidRegistrarPostalInfoArr())
	s.Require().NoError(err)
	_, err = NewGormRegistrarRepository(f.tx).Create(context.Background(), other)
	s.Require().NoError(err)

	ns := f.host("ns1.a."+glueTLD, "192.0.2.1")
	f.domain("a."+glueTLD, []*entities.Host{ns}, nil)
	theirs := f.hostOf("gluetestRar2", "ns1.a."+glueTLD, "192.0.2.1", "203.0.113.9")
	f.domainOf("gluetestRar2", "b."+glueTLD, []*entities.Host{theirs}, nil)

	s.Equal([]string{"ns1.a." + glueTLD + ". A 192.0.2.1"}, f.glue(glueTLD))
}

// The name half of the rule is written twice, in the domain layer and in
// the query: they must agree.
func (s *DomainSuite) TestGlue_QueryAgreesWithDomainRule() {
	for _, c := range []struct{ host, tld string }{
		{"ns1.example.org", "org"},
		{"ns1.sub.example.org", "org"},
		{"example.org", "org"},
		{"ns1.example.org", "net"},
		{"ns1.example.borg", "org"},
		{"org", "org"},
		{"ns1.x.co.uk", "co.uk"},
		{"ns1.x.co.uk", "uk"},
	} {
		var got *string
		s.Require().NoError(s.db.Raw("SELECT "+glueDomainSQL+" FROM (SELECT CAST(@host AS text) AS name) h",
			map[string]any{"host": c.host, "tld": c.tld}).Scan(&got).Error)
		host := entities.DomainName(c.host)
		want, ok := host.GlueDomainIn(entities.DomainName(c.tld))
		if !ok {
			s.Nil(got, "%s in %s", c.host, c.tld)
			continue
		}
		s.Require().NotNil(got, "%s in %s", c.host, c.tld)
		s.Equal(want.String(), *got, "%s in %s", c.host, c.tld)
	}
}
