package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// HostSearchSuite reads the hosts list and the host names list over six
// hosts of two registrars of its own; every query names one of them, the
// suite's ROID range or the label its names share, so other suites' hosts
// never show.
type HostSearchSuite struct {
	suite.Suite
	db    *gorm.DB
	repo  *HostRepository
	names *HostNameUsageRepository
	now   time.Time
}

const (
	hsTLD  = "hstld"
	hsRarA = "hsRarA"
	hsRarB = "hsRarB"
	hsRy   = "hsRy"
	hsRoid = int64(9_300_000_000)

	hsShared1 = "ns1.shared.hsx.example"
	hsShared2 = "ns2.shared.hsx.example"
	hsApplied = "ns1.applied.hsx.example"
	hsFinal   = "ns1.final.hsx.example"
	hsOdd     = "ns1.odd_name.hsx.example"
)

func TestHostSearchSuite(t *testing.T) {
	suite.Run(t, new(HostSearchSuite))
}

func (s *HostSearchSuite) cleanup() {
	ctx := context.Background()
	s.db.Exec("DELETE FROM launch_applications WHERE tld_name = ?", hsTLD)
	s.db.Exec("DELETE FROM domain_hosts WHERE host_ro_id BETWEEN ? AND ?", hsRoid, hsRoid+100)
	s.db.Exec("DELETE FROM domains WHERE tld_name = ?", hsTLD)
	s.db.Exec("DELETE FROM hosts WHERE cl_id IN ?", []string{hsRarA, hsRarB})
	s.db.Exec("DELETE FROM host_name_usage WHERE name LIKE '%.hsx.example'")
	_ = NewGormTLDRepo(s.db).DeleteByName(ctx, testPlatformScope, hsTLD)
	for _, clid := range []string{hsRarA, hsRarB} {
		_ = NewGormRegistrarRepository(s.db).Delete(ctx, clid)
	}
	_ = NewGORMRegistryOperatorRepository(s.db).DeleteByRyID(ctx, hsRy)
}

func (s *HostSearchSuite) SetupSuite() {
	ctx := context.Background()
	s.db = getTestDB()
	s.repo = NewGormHostRepository(s.db, "APEX")
	s.names = NewHostNameUsageRepository(s.db)
	s.now = time.Now().UTC().Truncate(time.Microsecond)
	s.cleanup()

	rarRepo := NewGormRegistrarRepository(s.db)
	for i, clid := range []string{hsRarA, hsRarB} {
		rar, err := entities.NewRegistrar(clid, clid+" name", "hs@example.com", 9300+i, getValidRegistrarPostalInfoArr())
		s.Require().NoError(err)
		_, err = rarRepo.Create(ctx, rar)
		s.Require().NoError(err)
	}
	ro, err := entities.NewRegistryOperator(hsRy, hsRy, "hs@example.com")
	s.Require().NoError(err)
	_, err = NewGORMRegistryOperatorRepository(s.db).Create(ctx, ro)
	s.Require().NoError(err)
	tld, err := entities.NewTLD(hsTLD, hsRy)
	s.Require().NoError(err)
	s.Require().NoError(NewGormTLDRepo(s.db).Create(ctx, tld))

	day := 24 * time.Hour
	hosts := []Host{
		// 1: used by three domains, one of them the other registrar's.
		{RoID: hsRoid + 1, Name: hsShared1, ClID: hsRarA, CreatedAt: s.now.Add(-10 * day), HostStatus: entities.HostStatus{OK: true}},
		// 2: the same name, made by the other registrar; used by one domain.
		{RoID: hsRoid + 2, Name: hsShared1, ClID: hsRarB, CreatedAt: s.now.Add(-9 * day), HostStatus: entities.HostStatus{OK: true}},
		// 3: used by nothing; has two addresses.
		{RoID: hsRoid + 3, Name: hsShared2, ClID: hsRarA, CreatedAt: s.now.Add(-8 * day), HostStatus: entities.HostStatus{OK: true},
			Addresses: []HostAddress{{HostRoID: hsRoid + 3, Address: "2001:db8::7", Version: 6}, {HostRoID: hsRoid + 3, Address: "192.0.2.7", Version: 4}}},
		// 4: used only by an open launch application of its registrar.
		{RoID: hsRoid + 4, Name: hsApplied, ClID: hsRarB, CreatedAt: s.now.Add(-7 * day), HostStatus: entities.HostStatus{OK: true}},
		// 5: named only by an application that is final: used by nothing.
		{RoID: hsRoid + 5, Name: hsFinal, ClID: hsRarB, CreatedAt: s.now.Add(-6 * day),
			HostStatus: entities.HostStatus{ServerDeleteProhibited: true, ClientUpdateProhibited: true}},
		// 6: used by nothing, created just now.
		{RoID: hsRoid + 6, Name: hsOdd, ClID: hsRarB, CreatedAt: s.now, HostStatus: entities.HostStatus{OK: true}},
	}
	for i := range hosts {
		hosts[i].UpdatedAt = hosts[i].CreatedAt
		s.Require().NoError(s.db.Create(&hosts[i]).Error, hosts[i].Name)
	}

	domains := []Domain{
		{RoID: hsRoid + 11, Name: "one." + hsTLD, ClID: hsRarA},
		{RoID: hsRoid + 12, Name: "two." + hsTLD, ClID: hsRarA},
		{RoID: hsRoid + 13, Name: "three." + hsTLD, ClID: hsRarB},
	}
	for i := range domains {
		domains[i].TLDName = hsTLD
		domains[i].CreatedAt, domains[i].ExpiryDate = s.now, s.now.Add(365*day)
		s.Require().NoError(s.db.Omit("TLD", "Hosts").Create(&domains[i]).Error, domains[i].Name)
	}
	for _, link := range [][2]int64{{11, 1}, {12, 1}, {13, 1}, {13, 2}} {
		s.Require().NoError(s.db.Exec("INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (?, ?)", hsRoid+link[0], hsRoid+link[1]).Error)
	}

	applications := []LaunchApplicationRecord{
		{Name: "four." + hsTLD, Status: string(entities.ApplicationStatusPendingAllocation), Hosts: []LaunchApplicationHost{{Name: hsApplied}}},
		{Name: "five." + hsTLD, Status: "rejected", Hosts: []LaunchApplicationHost{{Name: hsFinal}}},
	}
	for i := range applications {
		a := &applications[i]
		a.TLDName, a.PhaseName, a.PhaseMode, a.ClID, a.Years, a.QuoteCurrency = hsTLD, "sunrise", "sunrise", hsRarB, 1, "USD"
		s.Require().NoError(s.db.Create(a).Error, a.Name)
	}
}

func (s *HostSearchSuite) TearDownSuite() { s.cleanup() }

// roids lists the hosts a filter matches among the suite's own, in list
// order, as their number within the suite, reading every page at the size
// given.
func (s *HostSearchSuite) roids(filter queries.ListHostsFilter, pageSize int) []int64 {
	out := []int64{}
	for _, item := range s.items(filter, pageSize) {
		n, err := item.RoID.Int64()
		s.Require().NoError(err)
		out = append(out, n-hsRoid)
	}
	return out
}

func (s *HostSearchSuite) items(filter queries.ListHostsFilter, pageSize int) []*entities.HostListItem {
	if filter.RoidGreaterThan == "" {
		filter.RoidGreaterThan = "9300000000_HOST-APEX"
	}
	if filter.RoidLessThan == "" {
		filter.RoidLessThan = "9300000100_HOST-APEX"
	}
	var out []*entities.HostListItem
	cursor := ""
	for page := 0; page < 20; page++ {
		items, next, err := s.repo.ListHosts(context.Background(), queries.ListItemsQuery{PageSize: pageSize, PageCursor: cursor, Filter: filter})
		s.Require().NoError(err)
		out = append(out, items...)
		if next == "" {
			return out
		}
		s.Require().NotEmpty(items, "a cursor came with an empty page")
		cursor = next
	}
	s.FailNow("the list did not end")
	return nil
}

func (s *HostSearchSuite) TestPagesByRoidInBothDirections() {
	all := []int64{1, 2, 3, 4, 5, 6}
	for _, size := range []int{1, 2, 5, 6, 25} {
		s.Equal(all, s.roids(queries.ListHostsFilter{}, size), "page size %d", size)
	}
	s.Equal([]int64{6, 5, 4, 3, 2, 1}, s.roids(queries.ListHostsFilter{SortOrder: "desc"}, 4))
}

func (s *HostSearchSuite) TestSearch() {
	for search, want := range map[string][]int64{
		"shared.hsx":  {1, 2, 3},
		"NS2.Shared":  {3}, // whatever the case
		"odd_name":    {6}, // wildcards are text
		"odd%name":    {},  // and match nothing as wildcards
		"o__.name":    {},
		"nowhere.hsx": {},
	} {
		s.Equal(want, s.roids(queries.ListHostsFilter{Search: search}, 25), "search %q", search)
	}
	// The spaces around a search are not part of it.
	s.Equal([]int64{4}, s.roids(queries.ListHostsFilter{Search: " applied.h "}, 25))
}

func (s *HostSearchSuite) TestFilters() {
	day := 24 * time.Hour
	for name, tc := range map[string]struct {
		filter queries.ListHostsFilter
		want   []int64
	}{
		"a name, once per registrar": {queries.ListHostsFilter{NameEquals: hsShared1}, []int64{1, 2}},
		"a name as typed":            {queries.ListHostsFilter{NameEquals: " NS1.Shared.HSX.example. "}, []int64{1, 2}},
		"a registrar":                {queries.ListHostsFilter{ClidEquals: hsRarB}, []int64{2, 4, 5, 6}},
		"a name and a registrar":     {queries.ListHostsFilter{NameEquals: hsShared1, ClidEquals: hsRarB}, []int64{2}},
		"an IPv4 address":            {queries.ListHostsFilter{Address: "192.0.2.7"}, []int64{3}},
		"an IPv6 address as typed":   {queries.ListHostsFilter{Address: "2001:DB8:0::7"}, []int64{3}},
		"an address no host has":     {queries.ListHostsFilter{Address: "192.0.2.8"}, []int64{}},
		"a status":                   {queries.ListHostsFilter{Statuses: []string{"serverDeleteProhibited"}}, []int64{5}},
		"every status listed":        {queries.ListHostsFilter{Statuses: []string{"serverDeleteProhibited", "ok"}}, []int64{}},
		"created before":             {queries.ListHostsFilter{CreatedBefore: s.now.Add(-8*day - time.Hour)}, []int64{1, 2}},
		"created after":              {queries.ListHostsFilter{CreatedAfter: s.now.Add(-6*day - time.Hour)}, []int64{5, 6}},
		"used":                       {queries.ListHostsFilter{Usage: entities.HostUsageUsed}, []int64{1, 2, 4}},
		"unused":                     {queries.ListHostsFilter{Usage: entities.HostUsageUnused}, []int64{3, 5, 6}},
		"unused and not new":         {queries.ListHostsFilter{Usage: entities.HostUsageUnused, CreatedBefore: s.now.Add(-time.Hour)}, []int64{3, 5}},
		"unused, of a registrar":     {queries.ListHostsFilter{Usage: entities.HostUsageUnused, ClidEquals: hsRarA}, []int64{3}},
	} {
		s.Equal(tc.want, s.roids(tc.filter, 2), name)
	}
}

func (s *HostSearchSuite) TestRowsSayWhatUsesAHost() {
	items := s.items(queries.ListHostsFilter{}, 25)
	s.Require().Len(items, 6)
	type row struct {
		domains int64
		used    bool
	}
	got := []row{}
	for _, item := range items {
		got = append(got, row{item.Domains, item.Used})
		s.False(item.DomainsCapped)
	}
	s.Equal([]row{{3, true}, {1, true}, {0, false}, {0, true}, {0, false}, {0, false}}, got)

	s.Equal(entities.DomainName(hsShared1), items[0].Name)
	s.Equal(entities.ClIDType(hsRarA), items[0].ClID)
	s.Equal("9300000001_HOST-APEX", items[0].RoID.String())
	s.Empty(items[0].Addresses)
	s.NotNil(items[0].Addresses, "a host with no address has an empty list, not null")
	// IPv4 before IPv6, whatever order they were stored in.
	s.Require().Len(items[2].Addresses, 2)
	s.Equal("192.0.2.7", items[2].Addresses[0].String())
	s.Equal("2001:db8::7", items[2].Addresses[1].String())
}

func (s *HostSearchSuite) TestRefusals() {
	ctx := context.Background()
	for name, filter := range map[string]queries.ListHostsFilter{
		"a short search":       {Search: "ns"},
		"not an address":       {Address: "example.com"},
		"linked as a status":   {Statuses: []string{"linked"}},
		"an unknown usage":     {Usage: "sometimes"},
		"an unknown direction": {SortOrder: "sideways"},
	} {
		_, _, err := s.repo.ListHosts(ctx, queries.ListItemsQuery{PageSize: 5, Filter: filter})
		s.ErrorIs(err, entities.ErrInvalidHostFilter, name)
		_, err = s.repo.CountMatching(ctx, filter)
		s.ErrorIs(err, entities.ErrInvalidHostFilter, name)
	}
	_, _, err := s.repo.ListHosts(ctx, queries.ListItemsQuery{PageSize: 5, PageCursor: "123_CONT-APEX"})
	s.ErrorIs(err, entities.ErrInvalidRoid)
	_, _, err = s.repo.ListHosts(ctx, queries.ListItemsQuery{PageSize: 5, Filter: queries.ListContactsFilter{}})
	s.ErrorIs(err, ErrInvalidFilterType)
}

func (s *HostSearchSuite) TestCount() {
	ctx := context.Background()
	count, err := s.repo.CountMatching(ctx, queries.ListHostsFilter{ClidEquals: hsRarB})
	s.Require().NoError(err)
	s.Equal(queries.HostCount{Count: 4}, count)

	count, err = s.repo.CountMatching(ctx, queries.ListHostsFilter{Search: "hsx.example", Usage: entities.HostUsageUnused})
	s.Require().NoError(err)
	s.Equal(queries.HostCount{Count: 3}, count)

	// Past the cap the count stops reading. With no estimate asked for it
	// says only that there are more.
	count, err = s.repo.countMatching(ctx, queries.ListHostsFilter{Search: "hsx.example"}, 4, false)
	s.Require().NoError(err)
	s.Equal(queries.HostCount{Count: 4, Capped: true}, count)
	// With one, the answer is the estimate or the cap, never an error.
	count, err = s.repo.countMatching(ctx, queries.ListHostsFilter{Search: "hsx.example"}, 4, true)
	s.Require().NoError(err)
	s.True(count.Capped != count.Estimated, "past the cap a count is capped or estimated: %+v", count)

	// The whole table: exact while it is small.
	count, err = s.repo.CountMatching(ctx, queries.ListHostsFilter{})
	s.Require().NoError(err)
	s.GreaterOrEqual(count.Count, int64(6))
}

func (s *HostSearchSuite) TestUsage() {
	ctx := context.Background()
	usage, err := s.repo.HostUsage(ctx, hsRoid+1)
	s.Require().NoError(err)
	s.Equal(&entities.HostUsage{
		RoID: "9300000001_HOST-APEX", Name: hsShared1, ClID: hsRarA,
		Domains: 3, OtherRegistrarDomains: 1, SameName: 2,
	}, usage)
	s.True(usage.Used())

	usage, err = s.repo.HostUsage(ctx, hsRoid+4)
	s.Require().NoError(err)
	s.Equal(int64(0), usage.Domains)
	s.Equal(int64(1), usage.OpenApplications)
	s.Equal(int64(1), usage.SameName)
	s.True(usage.Used())

	// An application that is final does not count.
	usage, err = s.repo.HostUsage(ctx, hsRoid+5)
	s.Require().NoError(err)
	s.False(usage.Used())

	// Past the cap the figures describe the domains read.
	usage, err = s.repo.hostUsage(ctx, hsRoid+1, 2)
	s.Require().NoError(err)
	s.Equal(int64(2), usage.Domains)
	s.True(usage.Capped)

	_, err = s.repo.HostUsage(ctx, hsRoid+99)
	s.ErrorIs(err, entities.ErrHostNotFound)
}

// countAll runs one pass of the count of host names over the whole table,
// size names at a time.
func (s *HostSearchSuite) countAll(size int) queries.HostNameBatch {
	total := queries.HostNameBatch{}
	after := ""
	for range 100_000 {
		batch, err := s.names.CountHostNames(context.Background(), after, size, time.Now().UTC())
		s.Require().NoError(err)
		total.Names += batch.Names
		total.Changed += batch.Changed
		total.Removed += batch.Removed
		if batch.Done {
			return total
		}
		s.Require().NotEmpty(batch.Next, "a range that is not the last names where it ended")
		s.Require().Greater(batch.Next, after, "the count moves forward")
		after = batch.Next
	}
	s.FailNow("the count did not end")
	return total
}

// hostNames lists the suite's host names a filter matches, in list order,
// reading every page at the size given.
func (s *HostSearchSuite) hostNames(filter queries.ListHostNamesFilter, pageSize int) []string {
	if filter.Search == "" {
		filter.Search = ".hsx.example"
	}
	out := []string{}
	cursor := ""
	for page := 0; page < 20; page++ {
		names, next, err := s.names.ListHostNames(context.Background(), filter, pageSize, cursor)
		s.Require().NoError(err)
		for _, n := range names {
			out = append(out, n.Name.String())
		}
		if next == "" {
			return out
		}
		s.Require().NotEmpty(names, "a cursor came with an empty page")
		cursor = next
	}
	s.FailNow("the list did not end")
	return nil
}

func (s *HostSearchSuite) TestHostNames() {
	ctx := context.Background()
	// A pass in small ranges and one in a single range count the same.
	first := s.countAll(2)
	s.GreaterOrEqual(first.Names, int64(5))

	shared, err := s.names.GetHostName(ctx, " NS1.Shared.hsx.EXAMPLE. ")
	s.Require().NoError(err)
	s.Equal(entities.DomainName(hsShared1), shared.Name)
	s.Equal(int64(2), shared.Hosts, "one host object per registrar")
	s.Equal(int64(4), shared.Domains, "the links of both")

	unused, err := s.names.GetHostName(ctx, hsShared2)
	s.Require().NoError(err)
	s.Equal(int64(1), unused.Hosts)
	s.Equal(int64(0), unused.Domains)

	// The orders, each paged at every size.
	byDomains := []string{hsShared1, hsApplied, hsFinal, hsOdd, hsShared2}
	for _, size := range []int{1, 2, 3, 25} {
		s.Equal(byDomains, s.hostNames(queries.ListHostNamesFilter{}, size), "by domains, page size %d", size)
		s.Equal(byDomains, s.hostNames(queries.ListHostNamesFilter{SortBy: entities.HostNameSortHosts}, size), "by hosts, page size %d", size)
	}
	s.Equal([]string{hsShared1}, s.hostNames(queries.ListHostNamesFilter{Shared: true}, 25))
	s.Equal([]string{hsShared1}, s.hostNames(queries.ListHostNamesFilter{Usage: entities.HostUsageUsed}, 25))
	s.Equal([]string{hsApplied, hsFinal, hsOdd, hsShared2}, s.hostNames(queries.ListHostNamesFilter{Usage: entities.HostUsageUnused}, 3))
	s.Equal([]string{hsShared1, hsShared2}, s.hostNames(queries.ListHostNamesFilter{Search: "SHARED.hsx"}, 25))
	s.Equal([]string{}, s.hostNames(queries.ListHostNamesFilter{Search: "odd%name"}, 25))

	// A second pass over figures that did not change writes none of the
	// suite's names again.
	s.countAll(1000)
	again, err := s.names.GetHostName(ctx, hsShared1)
	s.Require().NoError(err)
	s.Equal(shared.CountedAt, again.CountedAt)

	// A link more and a host less are seen by the next pass.
	gone := Host{RoID: hsRoid + 7, Name: "ns1.gone.hsx.example", ClID: hsRarA, CreatedAt: s.now, UpdatedAt: s.now, HostStatus: entities.HostStatus{OK: true}}
	s.Require().NoError(s.db.Create(&gone).Error)
	s.countAll(3)
	_, err = s.names.GetHostName(ctx, gone.Name)
	s.Require().NoError(err)
	s.Require().NoError(s.db.Delete(&Host{}, gone.RoID).Error)
	s.Require().NoError(s.db.Exec("INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (?, ?)", hsRoid+11, hsRoid+3).Error)
	defer s.db.Exec("DELETE FROM domain_hosts WHERE domain_ro_id = ? AND host_ro_id = ?", hsRoid+11, hsRoid+3)
	pass := s.countAll(2)
	s.GreaterOrEqual(pass.Removed, int64(1))
	s.GreaterOrEqual(pass.Changed, int64(1))
	_, err = s.names.GetHostName(ctx, gone.Name)
	s.ErrorIs(err, entities.ErrHostNameNotCounted)
	linked, err := s.names.GetHostName(ctx, hsShared2)
	s.Require().NoError(err)
	s.Equal(int64(1), linked.Domains)
	s.True(linked.CountedAt.After(unused.CountedAt))
	s.Equal([]string{hsShared1, hsShared2, hsApplied, hsFinal, hsOdd}, s.hostNames(queries.ListHostNamesFilter{}, 2))
}

func (s *HostSearchSuite) TestHostNameRefusals() {
	ctx := context.Background()
	_, _, err := s.names.ListHostNames(ctx, queries.ListHostNamesFilter{Search: "ab"}, 5, "")
	s.ErrorIs(err, entities.ErrInvalidHostFilter)
	_, _, err = s.names.ListHostNames(ctx, queries.ListHostNamesFilter{SortBy: "name"}, 5, "")
	s.ErrorIs(err, entities.ErrInvalidHostFilter)
	for _, cursor := range []string{"nonsense", "12", "x ns1.example.com", "12 "} {
		_, _, err = s.names.ListHostNames(ctx, queries.ListHostNamesFilter{}, 5, cursor)
		s.ErrorIs(err, entities.ErrInvalidHostFilter, "cursor %q", cursor)
	}
	_, err = s.names.GetHostName(ctx, "ns1.never-made.hsx.example")
	s.ErrorIs(err, entities.ErrHostNameNotCounted)
}

func (s *HostSearchSuite) TestHostNameCountIsRecorded() {
	ctx := context.Background()
	var before []HostNameCountRun
	s.Require().NoError(s.db.Find(&before).Error)
	defer func() {
		s.db.Exec("DELETE FROM host_name_count_runs")
		for i := range before {
			s.db.Create(&before[i])
		}
	}()
	s.Require().NoError(s.db.Exec("DELETE FROM host_name_count_runs").Error)

	last, err := s.names.LastHostNameCount(ctx)
	s.Require().NoError(err)
	s.Nil(last, "no pass has finished")

	run := entities.HostNameCount{StartedAt: s.now.Add(-time.Minute), CompletedAt: s.now, Names: 10, Changed: 3, Removed: 1}
	s.Require().NoError(s.names.RecordHostNameCount(ctx, run))
	run.Names, run.CompletedAt = 11, s.now.Add(time.Second)
	s.Require().NoError(s.names.RecordHostNameCount(ctx, run), "a later pass replaces the record")
	last, err = s.names.LastHostNameCount(ctx)
	s.Require().NoError(err)
	s.Require().NotNil(last)
	s.Equal(int64(11), last.Names)
	s.True(last.CompletedAt.Equal(run.CompletedAt))
}
