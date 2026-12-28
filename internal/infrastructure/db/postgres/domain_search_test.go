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

// DomainSearchSuite reads the domains list over six domains in a TLD of
// its own; every query names that TLD, so other suites' domains never show.
type DomainSearchSuite struct {
	suite.Suite
	db   *gorm.DB
	repo *DomainRepository
	now  time.Time
}

const (
	searchTLD    = "searchtld"
	searchRarA   = "searchRarA"
	searchRarB   = "searchRarB"
	searchFamily = "searchfam"
	searchRy     = "DomainSearchRy"
	searchRoid   = int64(9_100_000_000)
)

func TestDomainSearchSuite(t *testing.T) {
	suite.Run(t, new(DomainSearchSuite))
}

func (s *DomainSearchSuite) cleanup() {
	ctx := context.Background()
	s.db.Exec("DELETE FROM domain_hosts WHERE domain_ro_id > ? AND domain_ro_id < ?", searchRoid, searchRoid+100)
	s.db.Exec("DELETE FROM domains WHERE tld_name = ?", searchTLD)
	s.db.Exec("DELETE FROM hosts WHERE cl_id IN ?", []string{searchRarA, searchRarB})
	s.db.Exec("DELETE FROM contacts WHERE cl_id IN ?", []string{searchRarA, searchRarB})
	s.db.Exec("DELETE FROM registrar_family_members WHERE family = ?", searchFamily)
	s.db.Exec("DELETE FROM registrar_families WHERE name = ?", searchFamily)
	_ = NewGormTLDRepo(s.db).DeleteByName(ctx, testPlatformScope, searchTLD)
	for _, clid := range []string{searchRarA, searchRarB} {
		_ = NewGormRegistrarRepository(s.db).Delete(ctx, clid)
	}
	_ = NewGORMRegistryOperatorRepository(s.db).DeleteByRyID(ctx, searchRy)
}

func (s *DomainSearchSuite) SetupSuite() {
	ctx := context.Background()
	s.db = getTestDB()
	s.repo = NewDomainRepository(s.db, "APEX")
	s.now = time.Now().UTC().Truncate(time.Microsecond)
	s.cleanup()

	rarRepo := NewGormRegistrarRepository(s.db)
	for i, clid := range []string{searchRarA, searchRarB} {
		rar, err := entities.NewRegistrar(clid, clid+" name", "search@example.com", 9100+i, getValidRegistrarPostalInfoArr())
		s.Require().NoError(err)
		_, err = rarRepo.Create(ctx, rar)
		s.Require().NoError(err)
	}
	ro, err := entities.NewRegistryOperator(searchRy, searchRy, "search@example.com")
	s.Require().NoError(err)
	_, err = NewGORMRegistryOperatorRepository(s.db).Create(ctx, ro)
	s.Require().NoError(err)
	tld, err := entities.NewTLD(searchTLD, searchRy)
	s.Require().NoError(err)
	s.Require().NoError(NewGormTLDRepo(s.db).Create(ctx, tld))

	contact, err := entities.NewContact("searchContact1", "9100000001_CONT-APEX", "search@example.com", "st0NGp@ZZ", searchRarA)
	s.Require().NoError(err)
	_, err = NewContactRepository(s.db, "APEX").CreateContact(ctx, contact)
	s.Require().NoError(err)

	host, err := entities.NewHost("ns1.search.example", "9100000002_HOST-APEX", searchRarA)
	s.Require().NoError(err)
	createdHost, err := NewGormHostRepository(s.db, "APEX").CreateHost(ctx, host)
	s.Require().NoError(err)
	hostRoid, err := createdHost.RoID.Int64()
	s.Require().NoError(err)

	s.Require().NoError(s.db.Create(&RegistrarFamilyRecord{Name: searchFamily, UpdatedAt: s.now}).Error)
	s.Require().NoError(s.db.Create(&RegistrarFamilyMemberRecord{ClID: searchRarA, Family: searchFamily, Source: familyMemberManual}).Error)

	day := 24 * time.Hour
	contactID, phase := "searchContact1", "GA1"
	moved := s.now.Add(-2 * day)
	domains := []Domain{
		{RoID: searchRoid + 1, Name: "alpha." + searchTLD, ClID: searchRarA, CreatedAt: s.now.Add(-10 * day), ExpiryDate: s.now.Add(100 * day),
			DomainStatus: entities.DomainStatus{OK: true}, RegistrantID: &contactID, RegistrationPhaseName: &phase,
			DSRecords: []DomainDSRecord{{KeyTag: 1, Algorithm: 13, DigestType: 2, Digest: "ABCD"}}},
		{RoID: searchRoid + 2, Name: "bravo." + searchTLD, ClID: searchRarA, CreatedAt: s.now.Add(-9 * day), ExpiryDate: s.now.Add(50 * day),
			DomainStatus:    entities.DomainStatus{ClientHold: true, ServerHold: true, Inactive: true},
			DomainRGPStatus: entities.DomainRGPStatus{AddPeriodEnd: s.now.Add(day)}, TechID: &contactID},
		{RoID: searchRoid + 3, Name: "charlie." + searchTLD, ClID: searchRarB, CreatedAt: s.now.Add(-8 * day), ExpiryDate: s.now.Add(-5 * day),
			DomainStatus: entities.DomainStatus{ClientHold: true, Inactive: true}},
		// The same expiry as alpha, to the microsecond: an order by expiry
		// has to tell them apart by ROID.
		{RoID: searchRoid + 4, Name: "delta." + searchTLD, ClID: searchRarB, CreatedAt: s.now.Add(-7 * day), ExpiryDate: s.now.Add(100 * day),
			DomainStatus:    entities.DomainStatus{PendingDelete: true, Inactive: true},
			DomainRGPStatus: entities.DomainRGPStatus{RedemptionPeriodEnd: s.now.Add(10 * day), PurgeDate: s.now.Add(15 * day)}},
		{RoID: searchRoid + 5, Name: "echo." + searchTLD, ClID: searchRarB, CreatedAt: s.now.Add(-6 * day), ExpiryDate: s.now.Add(200 * day),
			DomainStatus:    entities.DomainStatus{PendingDelete: true, Inactive: true},
			DomainRGPStatus: entities.DomainRGPStatus{RedemptionPeriodEnd: s.now.Add(-day), PurgeDate: s.now.Add(4 * day)}, TransferredAt: &moved},
		{RoID: searchRoid + 6, Name: "xn--bcher-kva." + searchTLD, UName: "bücher." + searchTLD, ClID: searchRarA, CreatedAt: s.now.Add(-5 * day), ExpiryDate: s.now.Add(300 * day),
			DomainStatus:    entities.DomainStatus{PendingDelete: true, PendingRestore: true, Inactive: true},
			DomainRGPStatus: entities.DomainRGPStatus{RedemptionPeriodEnd: s.now.Add(5 * day), PendingRestoreEnd: s.now.Add(2 * day)}},
	}
	for i := range domains {
		domains[i].TLDName = searchTLD
		s.Require().NoError(s.db.Omit("TLD", "Hosts").Create(&domains[i]).Error, domains[i].Name)
	}
	s.Require().NoError(s.db.Exec("INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (?, ?)", searchRoid+1, hostRoid).Error)
}

func (s *DomainSearchSuite) TearDownSuite() { s.cleanup() }

// names lists the labels of the domains a filter matches, in list order,
// reading every page at the size given.
func (s *DomainSearchSuite) names(filter queries.ListDomainsFilter, pageSize int) []string {
	filter.TldEquals = searchTLD
	var out []string
	cursor := ""
	for page := 0; page < 20; page++ {
		domains, next, err := s.repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: pageSize, PageCursor: cursor, Filter: filter})
		s.Require().NoError(err)
		for _, d := range domains {
			out = append(out, d.Name.Label())
		}
		if next == "" {
			return out
		}
		s.Require().NotEmpty(domains, "a cursor came with an empty page")
		cursor = next
	}
	s.FailNow("the list did not end")
	return nil
}

func (s *DomainSearchSuite) TestOrders() {
	idn := "xn--bcher-kva"
	cases := []struct {
		name   string
		filter queries.ListDomainsFilter
		want   []string
	}{
		{"by ROID, the default", queries.ListDomainsFilter{}, []string{"alpha", "bravo", "charlie", "delta", "echo", idn}},
		{"by ROID, descending", queries.ListDomainsFilter{SortOrder: "desc"}, []string{idn, "echo", "delta", "charlie", "bravo", "alpha"}},
		{"by expiry: alpha and delta tie and go by ROID", queries.ListDomainsFilter{SortBy: entities.DomainSortExpiry}, []string{"charlie", "bravo", "alpha", "delta", "echo", idn}},
		{"by expiry, descending", queries.ListDomainsFilter{SortBy: entities.DomainSortExpiry, SortOrder: "desc"}, []string{idn, "echo", "delta", "alpha", "bravo", "charlie"}},
		{"by creation, newest first", queries.ListDomainsFilter{SortBy: entities.DomainSortCreated, SortOrder: "desc"}, []string{idn, "echo", "delta", "charlie", "bravo", "alpha"}},
		{"by name", queries.ListDomainsFilter{SortBy: entities.DomainSortName}, []string{"alpha", "bravo", "charlie", "delta", "echo", idn}},
		{"by name, descending", queries.ListDomainsFilter{SortBy: entities.DomainSortName, SortOrder: "desc"}, []string{idn, "echo", "delta", "charlie", "bravo", "alpha"}},
	}
	for _, tc := range cases {
		// Every page size gives the same list: nothing repeated or skipped
		// where a page ends, also between two rows with the same value.
		for _, pageSize := range []int{1, 2, 3, 4, 25} {
			s.Equal(tc.want, s.names(tc.filter, pageSize), "%s, %d a page", tc.name, pageSize)
		}
	}
}

func (s *DomainSearchSuite) TestFilters() {
	idn := "xn--bcher-kva"
	cases := []struct {
		name   string
		filter queries.ListDomainsFilter
		want   []string
	}{
		{"one status", queries.ListDomainsFilter{Statuses: []string{entities.DomainStatusClientHold}}, []string{"bravo", "charlie"}},
		{"two statuses: both must hold", queries.ListDomainsFilter{Statuses: []string{entities.DomainStatusClientHold, entities.DomainStatusServerHold}}, []string{"bravo"}},
		{"expired, and not being deleted", queries.ListDomainsFilter{Lifecycle: entities.DomainLifecycleExpired}, []string{"charlie"}},
		{"in the add grace period", queries.ListDomainsFilter{Lifecycle: entities.DomainLifecycleAddGrace}, []string{"bravo"}},
		{"in redemption: deleted and restorable", queries.ListDomainsFilter{Lifecycle: entities.DomainLifecycleRedemption}, []string{"delta", idn}},
		{"pending purge: deleted and past redemption", queries.ListDomainsFilter{Lifecycle: entities.DomainLifecyclePendingPurge}, []string{"echo"}},
		{"pending restore", queries.ListDomainsFilter{Lifecycle: entities.DomainLifecyclePendingRestore}, []string{idn}},
		{"a contact in any role", queries.ListDomainsFilter{ContactID: "searchContact1"}, []string{"alpha", "bravo"}},
		{"a nameserver, however it is written", queries.ListDomainsFilter{Nameserver: "NS1.Search.Example."}, []string{"alpha"}},
		{"a nameserver by its host ROID, whoever sponsors the domain", queries.ListDomainsFilter{Nameserver: "9100000002_HOST-APEX"}, []string{"alpha"}},
		{"a host ROID no domain uses", queries.ListDomainsFilter{Nameserver: "9100000099_HOST-APEX"}, nil},
		{"no nameservers", queries.ListDomainsFilter{NoNameservers: true}, []string{"bravo", "charlie", "delta", "echo", idn}},
		{"signed", queries.ListDomainsFilter{DNSSEC: entities.DomainDNSSECSigned}, []string{"alpha"}},
		{"unsigned", queries.ListDomainsFilter{DNSSEC: entities.DomainDNSSECUnsigned}, []string{"bravo", "charlie", "delta", "echo", idn}},
		{"registration phase", queries.ListDomainsFilter{RegistrationPhase: "GA1"}, []string{"alpha"}},
		{"transferred lately", queries.ListDomainsFilter{TransferredAfter: s.now.Add(-72 * time.Hour)}, []string{"echo"}},
		{"transferred, but longer ago than asked", queries.ListDomainsFilter{TransferredAfter: s.now.Add(-24 * time.Hour)}, nil},
		{"a registrar family", queries.ListDomainsFilter{FamilyEquals: searchFamily}, []string{"alpha", "bravo", idn}},
		{"a family with no members", queries.ListDomainsFilter{FamilyEquals: "nobody"}, nil},
		{"internationalised names", queries.ListDomainsFilter{IDN: true}, []string{idn}},
		{"part of a name, whatever the case", queries.ListDomainsFilter{NameLike: "RAV"}, []string{"bravo"}},
		{"a ROID bound as a number", queries.ListDomainsFilter{RoidGreaterThan: "9100000004"}, []string{"echo", idn}},
		{"a ROID bound as a ROID", queries.ListDomainsFilter{RoidLessThan: "9100000003_DOM-APEX"}, []string{"alpha", "bravo"}},
		{"filters together, in an order", queries.ListDomainsFilter{Statuses: []string{entities.DomainStatusPendingDelete}, ClidEquals: searchRarB, SortBy: entities.DomainSortExpiry, SortOrder: "desc"}, []string{"echo", "delta"}},
	}
	for _, tc := range cases {
		s.Equal(tc.want, s.names(tc.filter, 2), tc.name)

		// The count reads the same filter.
		tc.filter.TldEquals = searchTLD
		count, err := s.repo.CountMatching(context.Background(), tc.filter)
		s.Require().NoError(err, tc.name)
		s.Equal(queries.DomainCount{Count: int64(len(tc.want))}, count, tc.name)
	}
}

func (s *DomainSearchSuite) TestRefusals() {
	ctx := context.Background()
	list := func(filter queries.ListDomainsFilter, cursor string) error {
		_, _, err := s.repo.ListDomains(ctx, queries.ListItemsQuery{PageSize: 5, PageCursor: cursor, Filter: filter})
		return err
	}
	s.Require().ErrorIs(list(queries.ListDomainsFilter{Statuses: []string{"ok; DROP TABLE domains"}}, ""), entities.ErrInvalidDomainFilter)
	s.Require().ErrorIs(list(queries.ListDomainsFilter{Lifecycle: "retired"}, ""), entities.ErrInvalidDomainFilter)
	s.Require().ErrorIs(list(queries.ListDomainsFilter{SortBy: "price"}, ""), entities.ErrInvalidDomainFilter)
	s.Require().ErrorIs(list(queries.ListDomainsFilter{RoidGreaterThan: "abc"}, ""), entities.ErrInvalidDomainFilter)
	// A cursor of one order is not one of another.
	s.Require().ErrorIs(list(queries.ListDomainsFilter{SortBy: entities.DomainSortExpiry}, "9100000001_DOM-APEX"), entities.ErrInvalidDomainFilter)
	s.Require().ErrorIs(list(queries.ListDomainsFilter{SortBy: entities.DomainSortExpiry}, "not-a-time|12"), entities.ErrInvalidDomainFilter)
	s.Require().ErrorIs(list(queries.ListDomainsFilter{}, "2026-01-01T00:00:00Z|12"), entities.ErrInvalidRoid)

	_, err := s.repo.CountMatching(ctx, queries.ListDomainsFilter{DNSSEC: "maybe"})
	s.Require().ErrorIs(err, entities.ErrInvalidDomainFilter)
}

func (s *DomainSearchSuite) TestCountStopsAtItsCap() {
	ctx := context.Background()
	filter := queries.ListDomainsFilter{TldEquals: searchTLD}

	count, err := s.repo.countMatching(ctx, filter, 4)
	s.Require().NoError(err)
	s.Equal(queries.DomainCount{Count: 4, Capped: true}, count, "six match: more than four")

	count, err = s.repo.countMatching(ctx, filter, 6)
	s.Require().NoError(err)
	s.Equal(queries.DomainCount{Count: 6}, count, "exactly the cap is still a count")

	// With no filter and a table too small to trust an estimate of, the
	// count is exact.
	count, err = s.repo.CountMatching(ctx, queries.ListDomainsFilter{})
	s.Require().NoError(err)
	s.False(count.Estimated)
	s.GreaterOrEqual(count.Count, int64(6))
}

func (s *DomainSearchSuite) TestASearchThatRunsTooLongIsStopped() {
	err := withDomainSearchTimeout(context.Background(), s.db, 50*time.Millisecond, func(tx *gorm.DB) error {
		return tx.Exec("SELECT pg_sleep(2)").Error
	})
	s.Require().ErrorIs(err, entities.ErrDomainSearchTimeout)

	// The timeout was the transaction's: the next statement has none.
	var timeout string
	s.Require().NoError(s.db.Raw("SHOW statement_timeout").Scan(&timeout).Error)
	s.Equal("0", timeout)
}

func (s *DomainSearchSuite) TestIndexesAreBuiltAndValid() {
	for _, idx := range domainSearchIndexes {
		var valid bool
		err := s.db.Raw(`SELECT i.indisvalid FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid WHERE c.relname = ?`, idx.name).Scan(&valid).Error
		s.Require().NoError(err)
		s.True(valid, "%s is missing or invalid", idx.name)
	}
	// Running it again changes nothing and fails nothing.
	ensureDomainSearchIndexes(s.db)
}

// A node that finds another building the indexes leaves them alone: an
// index still being built looks invalid, and dropping it would undo the
// other node's work.
func (s *DomainSearchSuite) TestIndexesAreLeftToTheNodeBuildingThem() {
	s.Require().NoError(s.db.Exec("DROP INDEX IF EXISTS idx_domains_idn").Error)
	defer ensureDomainSearchIndexes(s.db)

	err := s.db.Connection(func(other *gorm.DB) error {
		s.Require().NoError(other.Exec("SELECT pg_advisory_lock(?)", int64(domainSearchIndexLock)).Error)
		defer other.Exec("SELECT pg_advisory_unlock(?)", int64(domainSearchIndexLock))

		ensureDomainSearchIndexes(s.db)

		var built int64
		s.Require().NoError(s.db.Raw("SELECT count(*) FROM pg_class WHERE relname = 'idx_domains_idn'").Scan(&built).Error)
		s.Zero(built, "the index was built while another node held the lock")
		return nil
	})
	s.Require().NoError(err)

	// With the lock free it is built.
	ensureDomainSearchIndexes(s.db)
	var built int64
	s.Require().NoError(s.db.Raw("SELECT count(*) FROM pg_class WHERE relname = 'idx_domains_idn'").Scan(&built).Error)
	s.EqualValues(1, built)
}

// A caller who goes away is not told the search took too long.
func (s *DomainSearchSuite) TestACancelledSearchIsNotATimeout() {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	err := withDomainSearchTimeout(ctx, s.db, time.Minute, func(tx *gorm.DB) error {
		return tx.Exec("SELECT pg_sleep(5)").Error
	})
	s.Require().Error(err)
	s.NotErrorIs(err, entities.ErrDomainSearchTimeout)
}
