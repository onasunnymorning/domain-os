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

// ContactSearchSuite reads the contacts list over six contacts of two
// registrars of its own; every query names one of them or the suite's ROID
// range, so other suites' contacts never show.
type ContactSearchSuite struct {
	suite.Suite
	db   *gorm.DB
	repo *ContactRepository
	now  time.Time
}

const (
	csTLD  = "cstld"
	csRarA = "csRarA"
	csRarB = "csRarB"
	csRy   = "csRy"
	csRoid = int64(9_200_000_000)
)

func TestContactSearchSuite(t *testing.T) {
	suite.Run(t, new(ContactSearchSuite))
}

func (s *ContactSearchSuite) cleanup() {
	ctx := context.Background()
	s.db.Exec("DELETE FROM launch_applications WHERE tld_name = ?", csTLD)
	s.db.Exec("DELETE FROM domains WHERE tld_name = ?", csTLD)
	s.db.Exec("DELETE FROM contacts WHERE cl_id IN ?", []string{csRarA, csRarB})
	_ = NewGormTLDRepo(s.db).DeleteByName(ctx, testPlatformScope, csTLD)
	for _, clid := range []string{csRarA, csRarB} {
		_ = NewGormRegistrarRepository(s.db).Delete(ctx, clid)
	}
	_ = NewGORMRegistryOperatorRepository(s.db).DeleteByRyID(ctx, csRy)
}

func (s *ContactSearchSuite) SetupSuite() {
	ctx := context.Background()
	s.db = getTestDB()
	s.repo = NewContactRepository(s.db, "APEX")
	s.now = time.Now().UTC().Truncate(time.Microsecond)
	s.cleanup()

	rarRepo := NewGormRegistrarRepository(s.db)
	for i, clid := range []string{csRarA, csRarB} {
		rar, err := entities.NewRegistrar(clid, clid+" name", "cs@example.com", 9200+i, getValidRegistrarPostalInfoArr())
		s.Require().NoError(err)
		_, err = rarRepo.Create(ctx, rar)
		s.Require().NoError(err)
	}
	ro, err := entities.NewRegistryOperator(csRy, csRy, "cs@example.com")
	s.Require().NoError(err)
	_, err = NewGORMRegistryOperatorRepository(s.db).Create(ctx, ro)
	s.Require().NoError(err)
	tld, err := entities.NewTLD(csTLD, csRy)
	s.Require().NoError(err)
	s.Require().NoError(NewGormTLDRepo(s.db).Create(ctx, tld))

	day := 24 * time.Hour
	contacts := []Contact{
		// Used as a registrant and, by the other registrar's domain, as tech.
		{ID: "cs-anna", RoID: csRoid + 1, ClID: csRarA, Email: "Anna@Example.com", NameInt: "Anna Müller", OrgInt: "Müller GmbH", CCInt: "DE",
			CreatedAt: s.now.Add(-10 * day), ContactStatus: entities.ContactStatus{OK: true}},
		// Used in two roles by one domain.
		{ID: "cs-bob", RoID: csRoid + 2, ClID: csRarA, Email: "bob@example.org", NameInt: "Bob Stone", CCInt: "US",
			CreatedAt: s.now.Add(-9 * day), ContactStatus: entities.ContactStatus{ServerDeleteProhibited: true, ClientUpdateProhibited: true}},
		// Used by nothing. Only a localised form.
		{ID: "cs-chloé", RoID: csRoid + 3, ClID: csRarA, Email: "chloe@example.fr", NameLoc: "Chloé Dupont", OrgLoc: "Dupont SARL", CCLoc: "FR",
			CreatedAt: s.now.Add(-8 * day), ContactStatus: entities.ContactStatus{OK: true}},
		// Used only by an open launch application.
		{ID: "cs-dave", RoID: csRoid + 4, ClID: csRarB, Email: "dave@example.net", NameInt: "Dave 100%_sure", CCInt: "US",
			CreatedAt: s.now.Add(-7 * day), ContactStatus: entities.ContactStatus{OK: true}},
		// Named only by an application that is final: used by nothing.
		{ID: "cs-erin", RoID: csRoid + 5, ClID: csRarB, Email: "erin@example.net", NameInt: "Erin Stone", CCInt: "MX",
			CreatedAt: s.now.Add(-6 * day), ContactStatus: entities.ContactStatus{OK: true}},
		// Used by nothing, created just now.
		{ID: "cs-fred", RoID: csRoid + 6, ClID: csRarB, Email: "fred@example.net", NameInt: "Fred", CCInt: "MX",
			CreatedAt: s.now, ContactStatus: entities.ContactStatus{OK: true}},
	}
	for i := range contacts {
		contacts[i].AuthInfo = "st0NGp@ZZ"
		contacts[i].UpdatedAt = contacts[i].CreatedAt
		s.Require().NoError(s.db.Omit("DomsWhereRegistrant", "DomsWhereAdmin", "DomsWhereTech", "DomsWhereBilling").Create(&contacts[i]).Error, contacts[i].ID)
	}

	anna, bob := "cs-anna", "cs-bob"
	domains := []Domain{
		{RoID: csRoid + 11, Name: "one." + csTLD, ClID: csRarA, RegistrantID: &anna},
		{RoID: csRoid + 12, Name: "two." + csTLD, ClID: csRarA, RegistrantID: &anna, AdminID: &bob, BillingID: &bob},
		{RoID: csRoid + 13, Name: "three." + csTLD, ClID: csRarB, TechID: &anna},
	}
	for i := range domains {
		domains[i].TLDName = csTLD
		domains[i].CreatedAt, domains[i].ExpiryDate = s.now, s.now.Add(365*day)
		s.Require().NoError(s.db.Omit("TLD", "Hosts").Create(&domains[i]).Error, domains[i].Name)
	}

	dave, erin := "cs-dave", "cs-erin"
	applications := []LaunchApplicationRecord{
		{Name: "four." + csTLD, Status: string(entities.ApplicationStatusPendingAllocation), RegistrantID: &dave},
		{Name: "five." + csTLD, Status: "rejected", RegistrantID: &erin},
	}
	for i := range applications {
		a := &applications[i]
		a.TLDName, a.PhaseName, a.PhaseMode, a.ClID, a.Years, a.QuoteCurrency = csTLD, "sunrise", "sunrise", csRarB, 1, "USD"
		s.Require().NoError(s.db.Create(a).Error, a.Name)
	}
}

func (s *ContactSearchSuite) TearDownSuite() { s.cleanup() }

// ids lists the contacts a filter matches among the suite's own, in list
// order, reading every page at the size given.
func (s *ContactSearchSuite) ids(filter queries.ListContactsFilter, pageSize int) []string {
	out := []string{}
	for _, item := range s.items(filter, pageSize) {
		out = append(out, item.ID.String())
	}
	return out
}

func (s *ContactSearchSuite) items(filter queries.ListContactsFilter, pageSize int) []*entities.ContactListItem {
	filter = s.own(filter)
	var out []*entities.ContactListItem
	cursor := ""
	for page := 0; page < 20; page++ {
		items, next, err := s.repo.ListContacts(context.Background(), queries.ListItemsQuery{PageSize: pageSize, PageCursor: cursor, Filter: filter})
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

// own keeps a filter to the suite's contacts.
func (s *ContactSearchSuite) own(filter queries.ListContactsFilter) queries.ListContactsFilter {
	if filter.RoidGreaterThan == "" {
		filter.RoidGreaterThan = "9200000000_CONT-APEX"
	}
	if filter.RoidLessThan == "" {
		filter.RoidLessThan = "9200000100_CONT-APEX"
	}
	return filter
}

func (s *ContactSearchSuite) TestPagesByRoidInBothDirections() {
	all := []string{"cs-anna", "cs-bob", "cs-chloé", "cs-dave", "cs-erin", "cs-fred"}
	for _, size := range []int{1, 2, 5, 6, 25} {
		s.Equal(all, s.ids(queries.ListContactsFilter{}, size), "page size %d", size)
	}
	s.Equal([]string{"cs-fred", "cs-erin", "cs-dave", "cs-chloé", "cs-bob", "cs-anna"}, s.ids(queries.ListContactsFilter{SortOrder: "desc"}, 4))
}

func (s *ContactSearchSuite) TestSearch() {
	for search, want := range map[string][]string{
		"cs-bo":       {"cs-bob"},                        // the ID
		"EXAMPLE.NET": {"cs-dave", "cs-erin", "cs-fred"}, // the email, whatever the case
		"anna@exam":   {"cs-anna"},
		"müller":      {"cs-anna"},           // the name and the organisation
		"stone":       {"cs-bob", "cs-erin"}, // the name
		"dupont sarl": {"cs-chloé"},          // the localised organisation
		" Chloé ":     {"cs-chloé"},          // the localised name, trimmed
		"100%_s":      {"cs-dave"},           // wildcards are text
		"1__%":        {},                    // and match nothing as wildcards
		"nobody here": {},
	} {
		s.Equal(want, s.ids(queries.ListContactsFilter{Search: search}, 25), "search %q", search)
	}
}

func (s *ContactSearchSuite) TestFilters() {
	day := 24 * time.Hour
	for name, tc := range map[string]struct {
		filter queries.ListContactsFilter
		want   []string
	}{
		"an ID":                   {queries.ListContactsFilter{IDEquals: "cs-erin"}, []string{"cs-erin"}},
		"a registrar":             {queries.ListContactsFilter{ClidEquals: csRarB}, []string{"cs-dave", "cs-erin", "cs-fred"}},
		"a country":               {queries.ListContactsFilter{CountryEquals: "us"}, []string{"cs-bob", "cs-dave"}},
		"a localised country":     {queries.ListContactsFilter{CountryEquals: "FR"}, []string{"cs-chloé"}},
		"a status":                {queries.ListContactsFilter{Statuses: []string{"serverDeleteProhibited"}}, []string{"cs-bob"}},
		"every status listed":     {queries.ListContactsFilter{Statuses: []string{"serverDeleteProhibited", "ok"}}, []string{}},
		"created before":          {queries.ListContactsFilter{CreatedBefore: s.now.Add(-8*day - time.Hour)}, []string{"cs-anna", "cs-bob"}},
		"created after":           {queries.ListContactsFilter{CreatedAfter: s.now.Add(-6*day - time.Hour)}, []string{"cs-erin", "cs-fred"}},
		"used":                    {queries.ListContactsFilter{Usage: entities.ContactUsageUsed}, []string{"cs-anna", "cs-bob", "cs-dave"}},
		"unused":                  {queries.ListContactsFilter{Usage: entities.ContactUsageUnused}, []string{"cs-chloé", "cs-erin", "cs-fred"}},
		"unused and not just now": {queries.ListContactsFilter{Usage: entities.ContactUsageUnused, CreatedBefore: s.now.Add(-day)}, []string{"cs-chloé", "cs-erin"}},
		"filters together":        {queries.ListContactsFilter{Usage: entities.ContactUsageUnused, ClidEquals: csRarB, Search: "stone"}, []string{"cs-erin"}},
	} {
		s.Equal(tc.want, s.ids(tc.filter, 2), name)
	}
}

// Used and unused are each other's complement: together they are every
// contact, whatever else the filter says.
func (s *ContactSearchSuite) TestUsedAndUnusedAreEveryContact() {
	used := s.ids(queries.ListContactsFilter{Usage: entities.ContactUsageUsed}, 25)
	unused := s.ids(queries.ListContactsFilter{Usage: entities.ContactUsageUnused}, 25)
	s.ElementsMatch(s.ids(queries.ListContactsFilter{}, 25), append(used, unused...))
}

func (s *ContactSearchSuite) TestARowSaysWhoseItIsAndWhetherItIsUsed() {
	items := s.items(queries.ListContactsFilter{}, 25)
	s.Require().Len(items, 6)

	anna := items[0]
	s.Equal("9200000001_CONT-APEX", anna.RoID.String())
	s.Equal("Anna Müller", anna.Name)
	s.Equal("Müller GmbH", anna.Org)
	s.Equal("DE", anna.CC)
	s.Equal("Anna@Example.com", anna.Email)
	s.Equal(csRarA, anna.ClID.String())
	s.True(anna.CreatedAt.Equal(s.now.Add(-10 * 24 * time.Hour)))

	// A contact with only a localised form is shown by it.
	chloe := items[2]
	s.Equal("Chloé Dupont", chloe.Name)
	s.Equal("Dupont SARL", chloe.Org)
	s.Equal("FR", chloe.CC)

	used := map[string]bool{}
	for _, item := range items {
		used[item.ID.String()] = item.Used
	}
	s.Equal(map[string]bool{"cs-anna": true, "cs-bob": true, "cs-chloé": false, "cs-dave": true, "cs-erin": false, "cs-fred": false}, used)
}

func (s *ContactSearchSuite) TestWhatTheListRefuses() {
	ctx := context.Background()
	for name, filter := range map[string]queries.ListContactsFilter{
		"a short search":    {Search: "ab"},
		"an unknown status": {Statuses: []string{"linked"}},
		"an unknown usage":  {Usage: "sometimes"},
	} {
		_, _, err := s.repo.ListContacts(ctx, queries.ListItemsQuery{PageSize: 5, Filter: filter})
		s.ErrorIs(err, entities.ErrInvalidContactFilter, name)
		_, err = s.repo.CountMatching(ctx, filter)
		s.ErrorIs(err, entities.ErrInvalidContactFilter, name)
	}
	_, _, err := s.repo.ListContacts(ctx, queries.ListItemsQuery{PageSize: 5, PageCursor: "9200000001_DOM-APEX"})
	s.ErrorIs(err, entities.ErrInvalidRoid)
	_, _, err = s.repo.ListContacts(ctx, queries.ListItemsQuery{PageSize: 5, Filter: queries.ListDomainsFilter{}})
	s.ErrorIs(err, ErrInvalidFilterType)
}

func (s *ContactSearchSuite) TestCount() {
	ctx := context.Background()
	count, err := s.repo.CountMatching(ctx, s.own(queries.ListContactsFilter{}))
	s.Require().NoError(err)
	s.Equal(queries.ContactCount{Count: 6}, count)

	count, err = s.repo.CountMatching(ctx, s.own(queries.ListContactsFilter{Usage: entities.ContactUsageUnused, ClidEquals: csRarB}))
	s.Require().NoError(err)
	s.Equal(queries.ContactCount{Count: 2}, count)
}

// Past the cap the count is the planner's estimate when that agrees there
// are more, and otherwise the cap.
func (s *ContactSearchSuite) TestCountPastTheCap() {
	ctx := context.Background()
	filter := s.own(queries.ListContactsFilter{})

	// The planner knows how many contacts a registrar has once the table
	// is analysed, so an estimate past a cap of 1 is believed.
	s.Require().NoError(s.db.Exec("ANALYZE contacts").Error)
	count, err := s.repo.countMatching(ctx, queries.ListContactsFilter{ClidEquals: csRarB}, 1, true)
	s.Require().NoError(err)
	s.True(count.Estimated)
	s.False(count.Capped)
	s.Greater(count.Count, int64(1))

	// Asked not to estimate, it stops at the cap and says so.
	count, err = s.repo.countMatching(ctx, filter, 4, false)
	s.Require().NoError(err)
	s.Equal(queries.ContactCount{Count: 4, Capped: true}, count)

	// At the cap exactly, nothing was left uncounted.
	count, err = s.repo.countMatching(ctx, filter, 6, true)
	s.Require().NoError(err)
	s.Equal(queries.ContactCount{Count: 6}, count)
}

// An estimate that fails is undone alone: the transaction it ran in goes on.
func (s *ContactSearchSuite) TestAFailedEstimateLeavesItsTransactionUsable() {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		failed := tx.Transaction(func(sp *gorm.DB) error {
			_, err := plannedRows(sp, sp.Table("no_such_table").Select("1"))
			return err
		})
		s.Require().Error(failed)
		var n int64
		return tx.Model(&Contact{}).Where("cl_id = ?", csRarA).Count(&n).Error
	})
	s.Require().NoError(err)
}

func (s *ContactSearchSuite) TestPlannedRows() {
	rows, err := plannedRows(s.db, s.db.Model(&Contact{}).Select("1").Where("cl_id = ? AND created_at < ?", csRarA, s.now.Add(time.Hour)))
	s.Require().NoError(err)
	s.Positive(rows)
}

func (s *ContactSearchSuite) TestUsage() {
	ctx := context.Background()
	for id, want := range map[string]entities.ContactUsage{
		"cs-anna":  {ClID: csRarA, Domains: 3, Registrant: 2, Tech: 1, OtherRegistrarDomains: 1},
		"cs-bob":   {ClID: csRarA, Domains: 1, Admin: 1, Billing: 1},
		"cs-chloé": {ClID: csRarA},
		"cs-dave":  {ClID: csRarB, OpenApplications: 1},
		"cs-erin":  {ClID: csRarB},
	} {
		want.ContactID = entities.ClIDType(id)
		usage, err := s.repo.ContactUsage(ctx, id)
		s.Require().NoError(err, id)
		s.Equal(want, *usage, id)
		// What the list says of a contact is what its usage says.
		items := s.items(queries.ListContactsFilter{IDEquals: id}, 5)
		s.Require().Len(items, 1, id)
		s.Equal(usage.Used(), items[0].Used, id)
	}

	_, err := s.repo.ContactUsage(ctx, "cs-nobody")
	s.ErrorIs(err, entities.ErrContactNotFound)
}

// The usage agrees with what an EPP delete goes by.
func (s *ContactSearchSuite) TestUsageAgreesWithContactLinks() {
	ctx := context.Background()
	for _, id := range s.ids(queries.ListContactsFilter{}, 25) {
		links, err := s.repo.CountContactLinks(ctx, id)
		s.Require().NoError(err)
		usage, err := s.repo.ContactUsage(ctx, id)
		s.Require().NoError(err)
		s.Equal(links > 0, usage.Used(), id)
	}
}

func (s *ContactSearchSuite) TestIndexesAreBuiltAndValid() {
	for _, idx := range contactSearchIndexes {
		var valid bool
		err := s.db.Raw(`SELECT i.indisvalid FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid WHERE c.relname = ?`, idx.name).Scan(&valid).Error
		s.Require().NoError(err)
		s.True(valid, "%s is missing or invalid", idx.name)
	}
}

// The search is written so that the planner can answer it from the trigram
// index: with sequential scans off it must find that index usable.
func (s *ContactSearchSuite) TestTheSearchCanUseItsIndex() {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		s.Require().NoError(tx.Exec("SET LOCAL enable_seqscan = off").Error)
		q, err := setContactFilters(tx.Session(&gorm.Session{NewDB: true}).Model(&Contact{}).Select("1"), queries.ListContactsFilter{Search: "müller"})
		s.Require().NoError(err)
		var plan string
		s.Require().NoError(tx.Raw("EXPLAIN (FORMAT JSON) SELECT * FROM (?) AS matching", q).Row().Scan(&plan))
		s.Contains(plan, "idx_contacts_search_trgm")
		return nil
	})
	s.Require().NoError(err)
}

// A search stopped by its time limit is told apart from a failure.
func (s *ContactSearchSuite) TestASearchStoppedByItsTimeLimit() {
	err := withSearchTimeout(context.Background(), s.db, 50*time.Millisecond, entities.ErrContactSearchTimeout, func(tx *gorm.DB) error {
		return tx.Exec("SELECT pg_sleep(2)").Error
	})
	s.ErrorIs(err, entities.ErrContactSearchTimeout)
}
