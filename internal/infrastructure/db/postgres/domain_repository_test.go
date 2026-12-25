package postgres

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type DomainSuite struct {
	suite.Suite
	db        *gorm.DB
	rarClid   string
	tld       string
	contactID string
	hosts     []*entities.Host
	ry        *entities.RegistryOperator
}

func TestDomainSuite(t *testing.T) {
	suite.Run(t, new(DomainSuite))
}

func (s *DomainSuite) SetupSuite() {
	s.db = setupTestDB()

	s.db.Exec("DELETE FROM domains")
	s.db.Exec("DELETE FROM hosts")
	s.db.Exec("DELETE FROM contacts")
	s.db.Exec("DELETE FROM tlds WHERE ry_id = ?", "DomainSuiteRy")

	repo := NewGormRegistrarRepository(s.db)
	_ = repo.Delete(context.Background(), "domaintestRar")

	roRepo := NewGORMRegistryOperatorRepository(s.db)
	_ = roRepo.DeleteByRyID(context.Background(), "DomainSuiteRy")

	// Create a registrar
	rar, _ := entities.NewRegistrar("domaintestRar", "domainRarName", "email@gobro.com", 199, getValidRegistrarPostalInfoArr())
	createdRar, err := repo.Create(context.Background(), rar)
	s.Require().NoError(err)
	s.Require().NotNil(createdRar)
	s.rarClid = createdRar.ClID.String()

	// Create a Registry Operator
	ro, _ := entities.NewRegistryOperator("DomainSuiteRy", "DomainSuiteRy", "me@my.email")
	roRepo = NewGORMRegistryOperatorRepository(s.db)
	_, err = roRepo.Create(context.Background(), ro)
	s.Require().NoError(err)
	createdRo, err := roRepo.GetByRyID(context.Background(), ro.RyID.String())
	s.Require().NoError(err)
	s.ry = createdRo

	// Create a TLD
	tld, _ := entities.NewTLD("domaintesttld", "DomainSuiteRy")
	tldRepo := NewGormTLDRepo(s.db)
	err = tldRepo.Create(context.Background(), tld)
	s.Require().NoError(err)
	s.tld = tld.Name.String()

	// Create an active GA phase for the TLD so activeGAPhaseFilter passes
	phaseRepo := NewGormPhaseRepository(s.db)
	gaPhase, err := entities.NewPhase("GA1", "GA", time.Now().AddDate(0, 0, -1).UTC())
	s.Require().NoError(err)
	gaPhase.TLDName = entities.DomainName(s.tld)
	_, err = phaseRepo.CreatePhase(context.Background(), gaPhase)
	s.Require().NoError(err)

	// Create a 5 more TLDs
	for i := 0; i < 5; i++ {
		tld, _ := entities.NewTLD(fmt.Sprintf("domaintesttld%d", i), "DomainSuiteRy")
		err = tldRepo.Create(context.Background(), tld)
		s.Require().NoError(err)

		// Each TLD needs an active GA phase
		gaPhase, err := entities.NewPhase("GA1", "GA", time.Now().AddDate(0, 0, -1).UTC())
		s.Require().NoError(err)
		gaPhase.TLDName = entities.DomainName(fmt.Sprintf("domaintesttld%d", i))
		_, err = phaseRepo.CreatePhase(context.Background(), gaPhase)
		s.Require().NoError(err)
	}

	// Create a contact
	contact, err := entities.NewContact("myTestContact007", "1234567899_CONT-APEX", "my@email.me", "st0NGp@ZZ", string(rar.ClID))
	s.Require().NoError(err)
	contactRepo := NewContactRepository(s.db, "APEX")
	createdContact, err := contactRepo.CreateContact(context.Background(), contact)
	s.Require().NoError(err)
	s.Require().NotNil(createdContact)
	s.contactID = createdContact.ClID.String()

	// Create some hosts
	hostRepo := NewGormHostRepository(s.db, "APEX")
	for i := 0; i < 3; i++ {
		host, err := entities.NewHost("ns"+fmt.Sprint(i)+".apex.domains", fmt.Sprint(i)+"1234_HOST-APEX", "domaintestRar")
		s.Require().NoError(err)
		s.Require().NotNil(host)

		// set as in-bailiwick for testing GLUE records in real life the domain layer will take care of this
		host.InBailiwick = true

		createdHost, err := hostRepo.CreateHost(context.Background(), host)
		s.Require().NoError(err)
		s.Require().NotNil(createdHost)

		s.hosts = append(s.hosts, createdHost)
	}

	// Add IPs to the hosts
	hostAddressRepo := NewGormHostAddressRepository(s.db)
	for i, host := range s.hosts {
		// create a netip.Addr
		a, err := netip.ParseAddr(fmt.Sprintf("192.168.1.%d", i))
		s.Require().NoError(err)

		// add one ip to each host
		ho_roid_int, err := host.RoID.Int64()
		s.Require().NoError(err)
		_, err = hostAddressRepo.CreateHostAddress(context.Background(), ho_roid_int, &a)
		s.Require().NoError(err)
	}

}

func (s *DomainSuite) TearDownSuite() {
	if s.tld != "" {
		repo := NewGormTLDRepo(s.db)
		_ = repo.DeleteByName(context.Background(), testPlatformScope, s.tld)
	}
	if s.rarClid != "" {
		repo := NewGormRegistrarRepository(s.db)
		_ = repo.Delete(context.Background(), s.rarClid)
	}
	if s.hosts != nil {
		repo := NewGormHostRepository(s.db, "APEX")
		for _, host := range s.hosts {
			hoRoID, _ := host.RoID.Int64()
			_ = repo.DeleteHostByRoid(context.Background(), hoRoID)
		}
	}
	if s.ry != nil {
		repo := NewGORMRegistryOperatorRepository(s.db)
		_ = repo.DeleteByRyID(context.Background(), s.ry.RyID.String())
	}

}

func (s *DomainSuite) TestDomainRepository_CreateDomain() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)
	s.Require().Equal(domain.Name, createdDomain.Name)
	s.Require().Equal(domain.ClID, createdDomain.ClID)
	s.Require().Equal(domain.AuthInfo, createdDomain.AuthInfo)
	s.Require().NotNil(createdDomain.RoID)

	// Create the same domains again should result in an error
	_, err = repo.Create(context.Background(), createdDomain)
	s.Require().Error(err)

}

func (s *DomainSuite) TestDomainRepository_CreateDomainWithHosts() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	// Add some hosts
	domain.Hosts = s.hosts
	// Set active
	domain.Status.Inactive = false

	// Create the domain in the db
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)
	s.Require().Equal(domain.Name, createdDomain.Name)
	s.Require().Equal(domain.ClID, createdDomain.ClID)
	s.Require().Equal(domain.AuthInfo, createdDomain.AuthInfo)
	s.Require().NotNil(createdDomain.RoID)

	// Retrieve the domain and check if the hosts are there
	retrievedDomain, err := repo.GetDomainByName(context.Background(), createdDomain.Name.String(), true)
	s.Require().NoError(err)
	s.Require().NotNil(retrievedDomain)
	s.Require().Equal(domain.Name, retrievedDomain.Name)
	s.Require().Equal(len(domain.Hosts), len(retrievedDomain.Hosts))

	// Retrieve the NS records that result from the domain having hosts
	rr, err := repo.GetActiveDomainsWithHosts(context.Background(), queries.ActiveDomainsWithHostsQuery{TldName: s.tld})
	s.Require().NoError(err)
	s.Require().Equal(len(domain.Hosts), len(rr))

	// Count the domains
	count, err := repo.Count(context.Background(), queries.ListDomainsFilter{})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

	// try and delete the domain with hosts associated, should fail
	err = repo.DeleteDomainByName(context.Background(), testPlatformScope, createdDomain.Name.String())
	s.Require().Error(err)
}

func (s *DomainSuite) TestDomainRepository_GetGlue() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// add IPs to the hosts
	for i, host := range s.hosts {
		// create a net.IP
		a, err := netip.ParseAddr(fmt.Sprintf("192.168.1.%d", i))
		s.Require().NoError(err)

		// append it to the host
		host.Addresses = append(host.Addresses, a)
	}

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	// Add some hosts
	domain.Hosts = s.hosts
	// Set active
	domain.Status.Inactive = false

	// Create the domain
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)
	s.Require().Equal(domain.Name, createdDomain.Name)
	s.Require().Equal(domain.ClID, createdDomain.ClID)
	s.Require().Equal(domain.AuthInfo, createdDomain.AuthInfo)
	s.Require().NotNil(createdDomain.RoID)

	// Retrieve the domain and check if the hosts are there
	retrievedDomain, err := repo.GetDomainByName(context.Background(), createdDomain.Name.String(), true)
	s.Require().NoError(err)
	s.Require().NotNil(retrievedDomain)
	s.Require().Equal(domain.Name, retrievedDomain.Name)
	s.Require().Equal(len(domain.Hosts), len(retrievedDomain.Hosts))

	// Retrieve the NS records that result from the domain having hosts
	rr, err := repo.GetActiveDomainsWithHosts(context.Background(), queries.ActiveDomainsWithHostsQuery{TldName: s.tld})
	s.Require().NoError(err)
	s.Require().Equal(len(domain.Hosts), len(rr))

	// The hosts are in apex.domains, out of the TLD's bailiwick: they get
	// no glue, though they carry addresses and the in-bailiwick flag. The
	// cases that do publish glue are in domain_glue_test.go.
	glue, err := repo.GetActiveDomainGlue(context.Background(), s.tld)
	s.Require().NoError(err)
	s.Require().Empty(glue)

	// try and delete the domain with hosts associated, should fail
	err = repo.DeleteDomainByName(context.Background(), testPlatformScope, createdDomain.Name.String())
	s.Require().Error(err)
}

func (s *DomainSuite) TestDomainRepository_AddAndRemoveHosts() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	domain.Status.Inactive = false // in real life the domain layer will take care of this

	// Create the domain
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)
	s.Require().Equal(domain.Name, createdDomain.Name)
	s.Require().Equal(domain.ClID, createdDomain.ClID)
	s.Require().Equal(domain.AuthInfo, createdDomain.AuthInfo)
	s.Require().NotNil(createdDomain.RoID)

	// Add some hosts
	for _, host := range s.hosts {
		hoRoID, _ := host.RoID.Int64()
		domRoID, _ := createdDomain.RoID.Int64()
		err = repo.AddHostToDomain(context.Background(), domRoID, hoRoID)
		s.Require().NoError(err)
	}

	// Retrieve the domain and check if the hosts are there
	retrievedDomain, err := repo.GetDomainByName(context.Background(), createdDomain.Name.String(), true)
	s.Require().NoError(err)
	s.Require().NotNil(retrievedDomain)
	s.Require().Equal(domain.Name, retrievedDomain.Name)
	s.Require().Equal(len(s.hosts), len(retrievedDomain.Hosts))
	s.Require().Equal(domain.Status.Inactive, retrievedDomain.Status.Inactive)
	// The hosts come with their addresses: the glue RDAP shows.
	for _, h := range retrievedDomain.Hosts {
		s.Require().Len(h.Addresses, 1, "%s's address is loaded with the domain", h.Name)
	}

	// Remove the hosts
	for _, host := range s.hosts {
		hoRoID, _ := host.RoID.Int64()
		domRoID, _ := createdDomain.RoID.Int64()
		err = repo.RemoveHostFromDomain(context.Background(), domRoID, hoRoID)
		s.Require().NoError(err)
	}

	// Retrieve the domain and check if the hosts are there
	retrievedDomain, err = repo.GetDomainByName(context.Background(), createdDomain.Name.String(), true)
	s.Require().NoError(err)
	s.Require().NotNil(retrievedDomain)
	s.Require().Equal(domain.Name, retrievedDomain.Name)
	s.Require().Equal(0, len(retrievedDomain.Hosts))

	// Check if the hosts still exist
	for _, host := range s.hosts {
		hoRoID, _ := host.RoID.Int64()
		_, err = NewGormHostRepository(tx, "APEX").GetHostByRoid(context.Background(), hoRoID)
		s.Require().NoError(err)
	}
}
func (s *DomainSuite) TestDomainRepository_GetDomainByName() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)

	// Get the domain
	foundDomain, err := repo.GetDomainByName(context.Background(), domain.Name.String(), false)
	s.Require().NoError(err)
	s.Require().NotNil(foundDomain)
	s.Require().Equal(createdDomain.Name, foundDomain.Name)
	s.Require().Equal(createdDomain.ClID, foundDomain.ClID)
	s.Require().Equal(createdDomain.AuthInfo, foundDomain.AuthInfo)
	s.Require().Equal(createdDomain.RoID, foundDomain.RoID)

	// Try get a domain that doesn't exist
	_, err = repo.GetDomainByName(context.Background(), "nonexistent.domaintesttld", false)
	s.Require().Error(err)

}

func (s *DomainSuite) TestDomainRepository_GetDomainByRoID() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)

	// Get the domain
	roid, _ := createdDomain.RoID.Int64()
	foundDomain, err := repo.GetDomainByID(context.Background(), roid, false)
	s.Require().NoError(err)
	s.Require().NotNil(foundDomain)
	s.Require().Equal(createdDomain.Name, foundDomain.Name)
	s.Require().Equal(createdDomain.ClID, foundDomain.ClID)
	s.Require().Equal(createdDomain.AuthInfo, foundDomain.AuthInfo)
	s.Require().Equal(createdDomain.RoID, foundDomain.RoID)
}

func (s *DomainSuite) TestDomainRepository_CreateWithHostAndRetrieve() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	domain.Hosts = s.hosts
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)

	// Get the domain
	roid, _ := createdDomain.RoID.Int64()
	foundDomain, err := repo.GetDomainByID(context.Background(), roid, true) // preaload hosts to ensure that if they were accidentally created, the test will fail
	s.Require().NoError(err)
	s.Require().NotNil(foundDomain)
	s.Require().Equal(createdDomain.Name, foundDomain.Name)
	s.Require().Equal(createdDomain.ClID, foundDomain.ClID)
	s.Require().Equal(createdDomain.AuthInfo, foundDomain.AuthInfo)
	s.Require().Equal(createdDomain.RoID, foundDomain.RoID)
	s.Require().Equal(len(s.hosts), len(foundDomain.Hosts)) // it should fail here if the hosts were created
}

func (s *DomainSuite) TestDomainRepository_UpdateDomain() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)

	// Update the domain
	createdDomain.AuthInfo = "newAuthInfo"
	updatedDomain, err := repo.UpdateDomain(context.Background(), createdDomain)
	s.Require().NoError(err)
	s.Require().NotNil(updatedDomain)
	s.Require().Equal(createdDomain.Name, updatedDomain.Name)
	s.Require().Equal(createdDomain.ClID, updatedDomain.ClID)
	s.Require().Equal(createdDomain.AuthInfo, updatedDomain.AuthInfo)
	s.Require().Equal(createdDomain.RoID, updatedDomain.RoID)
}

func (s *DomainSuite) TestDomainRepository_DeleteDomain() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)

	// Delete the domain
	roid, _ := createdDomain.RoID.Int64()
	err = repo.DeleteDomainByID(context.Background(), testPlatformScope, roid)
	s.Require().NoError(err)

	// Ensure the domain was deleted
	_, err = repo.GetDomainByID(context.Background(), roid, false)
	s.Require().Error(err)

	// A second delete matches nothing. The repository says so rather than
	// reporting success: a scoped delete of another operator's domain also
	// matches nothing, and must not look like it worked. Idempotency for a
	// domain that genuinely is not there is the service's call.
	err = repo.DeleteDomainByID(context.Background(), testPlatformScope, roid)
	s.Require().ErrorIs(err, entities.ErrDomainNotFound)
}

func (s *DomainSuite) TestDomainRepository_ListDomains() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	NOW := time.Now().UTC()

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	domain.ExpiryDate = NOW.AddDate(0, 0, 100)
	domain.CreatedAt = NOW.AddDate(0, 0, -100)
	_, err = repo.Create(context.Background(), domain)
	s.Require().NoError(err)

	// Create a second domain
	domain, err = entities.NewDomain("12345_DOM-APEX", "de.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	domain.ExpiryDate = NOW.AddDate(0, 0, 200)
	domain.CreatedAt = NOW.AddDate(0, 0, -200)
	createdDomain2, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)

	// Create a third domain
	domain, err = entities.NewDomain("123456_DOM-APEX", "prins.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	domain.ExpiryDate = NOW.AddDate(0, 0, 300)
	domain.CreatedAt = NOW.AddDate(0, 0, -300)
	createdDomain3, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)

	// List all three
	domains, _, err := repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25})
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// List 2
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 2})
	s.Require().NoError(err)
	s.Require().Equal(2, len(domains))

	// list the last one
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 2, PageCursor: createdDomain2.RoID.String()})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))
	s.Require().Equal(createdDomain3.RoID, domains[0].RoID)

	// Use a bad roid objectidentifier
	_, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, PageCursor: "1234_CONT-APEX"})
	s.Require().ErrorIs(err, entities.ErrInvalidRoid)

	// Use a bad roid int64
	_, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, PageCursor: "ABCD_DOM-APEX"})
	s.Require().Error(err)

	// Filter by RoidGreaterThan
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{RoidGreaterThan: createdDomain2.RoID.String()}})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Count with same filters
	count, err := repo.Count(context.Background(), queries.ListDomainsFilter{RoidGreaterThan: createdDomain2.RoID.String()})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

	// Filter by RoidGreaterThan with a bad roid
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{RoidGreaterThan: "1234_CONT-APEX"}})
	s.Require().Error(err)
	s.Require().Equal(0, len(domains))

	// Count with RoidGreaterThan with a bad roid
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{RoidGreaterThan: "1234_CONT-APEX"})
	s.Require().Error(err)
	s.Require().Equal(int64(0), count)

	// Filter by RoidLessThan
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{RoidLessThan: createdDomain2.RoID.String()}})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{RoidLessThan: createdDomain2.RoID.String()})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

	// Filter by RoidLessThan with a bad roid
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{RoidLessThan: "1234_CONT-APEX"}})
	s.Require().Error(err)
	s.Require().Equal(0, len(domains))

	// Filter by ClID Equals
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{ClidEquals: "domaintestRar"}})
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{ClidEquals: "domaintestRar"})
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	// Filter by TldEquals
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{TldEquals: "domaintesttld"}})
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{TldEquals: "domaintesttld"})
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	// Filter by NameLike
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{NameLike: "geoff"}})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{NameLike: "geoff"})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

	// Filter by NameEquals
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{NameEquals: "geoff.domaintesttld"}})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{NameEquals: "geoff.domaintesttld"})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

	// Filter by NameEquals Zero results
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{NameEquals: "idontexist.domaintesttld"}})
	s.Require().NoError(err)
	s.Require().Equal(0, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{NameEquals: "idontexist.domaintesttld"})
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	// Filter by ExpiryDateBefore
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{ExpiresBefore: NOW.AddDate(0, 0, 201)}})
	s.Require().NoError(err)
	s.Require().Equal(2, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{ExpiresBefore: NOW.AddDate(0, 0, 201)})
	s.Require().NoError(err)
	s.Require().Equal(int64(2), count)

	// Filter by ExpiryDateAfter
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{ExpiresAfter: NOW.AddDate(0, 0, 100), ExpiresBefore: NOW.AddDate(0, 0, 201)}})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{ExpiresAfter: NOW.AddDate(0, 0, 100), ExpiresBefore: NOW.AddDate(0, 0, 201)})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

	// Filter by CreatedBefore
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{CreatedBefore: NOW.AddDate(0, 0, -101)}})
	s.Require().NoError(err)
	s.Require().Equal(2, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{CreatedBefore: NOW.AddDate(0, 0, -101)})
	s.Require().NoError(err)
	s.Require().Equal(int64(2), count)

	// Filter by CreatedAfter
	domains, _, err = repo.ListDomains(context.Background(), queries.ListItemsQuery{PageSize: 25, Filter: queries.ListDomainsFilter{CreatedAfter: NOW.AddDate(0, 0, -201), CreatedBefore: NOW.AddDate(0, 0, -101)}})
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Count with same filters
	count, err = repo.Count(context.Background(), queries.ListDomainsFilter{CreatedAfter: NOW.AddDate(0, 0, -201), CreatedBefore: NOW.AddDate(0, 0, -101)})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), count)

}

// UpdateDomainWith hosts checks if a domain that has host associations is updated doesn't lose the hosts.
func (s *DomainSuite) TestDomainRepository_UpdateDomainWithHosts() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a domain
	domain, err := entities.NewDomain("1234_DOM-APEX", "geoff.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	domain.RegistrantID = "myTestContact007"
	domain.AdminID = "myTestContact007"
	domain.TechID = "myTestContact007"
	domain.BillingID = "myTestContact007"
	domain.Hosts = s.hosts
	createdDomain, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)
	s.Require().NotNil(createdDomain)
	s.Require().Equal(len(s.hosts), len(createdDomain.Hosts))

	// Retrieve the domains without hosts
	retrievedDomain, err := repo.GetDomainByName(context.Background(), createdDomain.Name.String(), false)
	s.Require().NoError(err)
	s.Require().NotNil(retrievedDomain)
	s.Require().Equal(0, len(retrievedDomain.Hosts))

	// Update the domain
	newCode, err := entities.HashAuthInfo("newAu123$th")
	s.Require().NoError(err)
	createdDomain.AuthInfo = newCode
	updatedDomain, err := repo.UpdateDomain(context.Background(), createdDomain)
	s.Require().NoError(err)
	s.Require().NotNil(updatedDomain)
	s.Require().Equal(createdDomain.Name, updatedDomain.Name)
	s.Require().Equal(createdDomain.ClID, updatedDomain.ClID)
	s.Require().Equal(createdDomain.AuthInfo, updatedDomain.AuthInfo)
	s.Require().Equal(createdDomain.RoID, updatedDomain.RoID)

	// Retrieve the domain with hosts
	retrievedDomain, err = repo.GetDomainByName(context.Background(), createdDomain.Name.String(), true)
	s.Require().NoError(err)
	s.Require().NotNil(retrievedDomain)
	s.Require().Equal(len(s.hosts), len(retrievedDomain.Hosts))
	s.Require().True(retrievedDomain.AuthInfo.Matches("newAu123$th"), "the code is stored as a hash that matches it")
}

func (s *DomainSuite) TestDomainRepository_ListExpiringDomains() {
	// Create a couple of domains with different expiry dates
	tx := s.db.Begin()
	defer tx.Rollback()

	repo := NewDomainRepository(tx, "APEX")

	// Create 3 domains
	expecteddomains := make([]*entities.Domain, 3)
	for i := 0; i < 3; i++ {
		// Create a domain
		roid := fmt.Sprintf("1234%d_DOM-APEX", i)
		name := fmt.Sprintf("geoff-%d.domaintesttld%d", i, i)
		domain, err := entities.NewDomain(roid, name, "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
		s.Require().NoError(err)
		domain.ClID = "domaintestRar"
		domain.TLDName = entities.DomainName(fmt.Sprintf("domaintesttld%d", i))
		domain.RegistrantID = "myTestContact007"
		domain.AdminID = "myTestContact007"
		domain.TechID = "myTestContact007"
		domain.BillingID = "myTestContact007"
		// Set the expiry date to be in 1, 2, 3 days
		domain.ExpiryDate = time.Now().AddDate(0, 0, i+1).UTC()

		createdDomain, err := repo.Create(context.Background(), domain)
		s.Require().NoError(err)
		s.Require().NotNil(createdDomain)

		expecteddomains[i] = createdDomain
	}

	// List domains that are expiring in 2 days
	domains, err := repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 2), 25, "domaintestRar", "", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(2, len(domains))

	// List domains that are expiring in 3 days
	domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// List the domains for a specific registrar
	domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// List the domains for a specific registrar and tld
	domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "domaintesttld1", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Test the count endpoint while we are here
	count, err := repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "idontexist", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	// A registrar that is not connected and whose expiry processing is
	// held (ADR 0028) is left out of the listing and the count; once it is
	// connected the hold no longer counts.
	unconnected := NewUnconnectedRegistrarRepository(tx)
	s.Require().NoError(tx.Exec("UPDATE registrars SET connection = 'provisioned' WHERE cl_id = 'domaintestRar'").Error)
	domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains), "not connected but not held: still listed")
	_, err = unconnected.Hold(context.Background(), "domaintestRar", "past a bound", time.Now().UTC())
	s.Require().NoError(err)
	domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Empty(domains)
	count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)
	// Asked for everything, or for the held ones alone, they are listed.
	for _, held := range []entities.HeldFilter{entities.HeldInclude, entities.HeldOnly} {
		domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "", held)
		s.Require().NoError(err)
		s.Require().Equal(3, len(domains), "held filter %q", held)
		count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "", held)
		s.Require().NoError(err)
		s.Require().Equal(int64(3), count, "held filter %q", held)
	}
	s.Require().NoError(tx.Exec("UPDATE registrars SET connection = 'connected' WHERE cl_id = 'domaintestRar'").Error)
	count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "", entities.HeldOnly)
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count, "connected: no longer held")
	count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "domaintestRar", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), "idontexist", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	// Now add a cursor and list the last domain
	domains, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", expecteddomains[1].RoID.String(), entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Cause an error due to invalid roid
	_, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "1234_CONT-APEX", entities.HeldExclude)
	s.Require().ErrorIs(err, entities.ErrInvalidRoid)

	// Cause an error due to invalid roid int64
	_, err = repo.ListExpiringDomains(context.Background(), time.Now().AddDate(0, 0, 3), 25, "domaintestRar", "", "ABCD_DOM-APEX", entities.HeldExclude)
	s.Require().Error(err)

}

// TestDomainRepository_NullBooleanHandling verifies that lifecycle queries correctly
// handle NULL boolean columns. In PostgreSQL, NULL != false, so queries using
// "column = false" silently exclude rows where the column is NULL. This is the
// real-world state for escrow-imported data where pending flags are never explicitly
// set. The fix uses COALESCE(column, false) to treat NULL as false.
func (s *DomainSuite) TestDomainRepository_NullBooleanHandling() {
	tx := s.db.Begin()
	defer tx.Rollback()

	repo := NewDomainRepository(tx, "APEX")

	// --- Setup: create 3 domains with explicit false values (GORM default) ---
	for i := 0; i < 3; i++ {
		roid := fmt.Sprintf("99%d_DOM-APEX", i)
		name := fmt.Sprintf("null-test-%d.domaintesttld", i)
		domain, err := entities.NewDomain(roid, name, "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
		s.Require().NoError(err)
		domain.ClID = "domaintestRar"
		domain.TLDName = "domaintesttld"
		domain.RegistrantID = "myTestContact007"
		domain.AdminID = "myTestContact007"
		domain.TechID = "myTestContact007"
		domain.BillingID = "myTestContact007"
		// Expired yesterday
		domain.ExpiryDate = time.Now().AddDate(0, 0, -1).UTC()

		_, err = repo.Create(context.Background(), domain)
		s.Require().NoError(err)
	}

	// --- Baseline: with explicit false, queries work fine ---
	before := time.Now().AddDate(0, 0, 1).UTC()
	count, err := repo.CountExpiringDomains(context.Background(), before, "domaintestRar", "domaintesttld", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count, "baseline: should find 3 domains with explicit false pending flags")

	domains, err := repo.ListExpiringDomains(context.Background(), before, 25, "domaintestRar", "domaintesttld", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains), "baseline: should list 3 domains with explicit false pending flags")

	// --- Simulate escrow-imported data: set pending columns to NULL via raw SQL ---
	err = tx.Exec(`
		UPDATE domains
		SET pending_delete = NULL, pending_renew = NULL, pending_restore = NULL
		WHERE name LIKE 'null-test-%'
	`).Error
	s.Require().NoError(err)

	// Verify the columns are actually NULL
	var nullCount int64
	err = tx.Table("domains").
		Where("name LIKE 'null-test-%'").
		Where("pending_delete IS NULL").
		Where("pending_renew IS NULL").
		Where("pending_restore IS NULL").
		Count(&nullCount).Error
	s.Require().NoError(err)
	s.Require().Equal(int64(3), nullCount, "sanity check: all 3 domains should have NULL pending flags")

	// --- Core assertion: queries must still find domains with NULL pending flags ---
	count, err = repo.CountExpiringDomains(context.Background(), before, "domaintestRar", "domaintesttld", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count, "COALESCE: CountExpiringDomains must find domains with NULL pending flags")

	domains, err = repo.ListExpiringDomains(context.Background(), before, 25, "domaintestRar", "domaintesttld", "", entities.HeldExclude)
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains), "COALESCE: ListExpiringDomains must find domains with NULL pending flags")

	// --- Also test purgeable queries with NULL pending_delete ---
	// Set one domain to have a valid purge date and pending_delete = NULL
	err = tx.Exec(`
		UPDATE domains
		SET purge_date = ?, pending_delete = NULL
		WHERE name = 'null-test-0.domaintesttld'
	`, time.Now().AddDate(0, 0, -1).UTC()).Error
	s.Require().NoError(err)

	// pending_delete is NULL so it should NOT be considered purgeable
	// (COALESCE(NULL, false) = false, and we need pending_delete = true for purgeable)
	purgeCount, err := repo.CountPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 1).UTC(), "domaintestRar", "domaintesttld")
	s.Require().NoError(err)
	s.Require().Equal(int64(0), purgeCount, "COALESCE: domain with NULL pending_delete should NOT be purgeable")

	// Now set pending_delete to true — it SHOULD be purgeable
	err = tx.Exec(`
		UPDATE domains
		SET pending_delete = true
		WHERE name = 'null-test-0.domaintesttld'
	`).Error
	s.Require().NoError(err)

	purgeCount, err = repo.CountPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 1).UTC(), "domaintestRar", "domaintesttld")
	s.Require().NoError(err)
	s.Require().Equal(int64(1), purgeCount, "domain with pending_delete = true should be purgeable")

	purgeList, err := repo.ListPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 1).UTC(), 25, "domaintestRar", "domaintesttld", "")
	s.Require().NoError(err)
	s.Require().Equal(1, len(purgeList), "ListPurgeableDomains must find domain with pending_delete = true")
}

func (s *DomainSuite) TestDomainRepository_ListPurgeableDomains() {
	// Create a couple of domains with different expiry dates
	tx := s.db.Begin()
	defer tx.Rollback()

	repo := NewDomainRepository(tx, "APEX")

	// Create 3 domains
	expecteddomains := make([]*entities.Domain, 3)
	for i := 0; i < 3; i++ {
		// Create a domain
		roid := fmt.Sprintf("1234%d_DOM-APEX", i)
		name := fmt.Sprintf("geoff-%d.domaintesttld", i)
		domain, err := entities.NewDomain(roid, name, "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
		s.Require().NoError(err)
		domain.ClID = "domaintestRar"
		domain.TLDName = "domaintesttld"
		domain.RegistrantID = "myTestContact007"
		domain.AdminID = "myTestContact007"
		domain.TechID = "myTestContact007"
		domain.BillingID = "myTestContact007"
		// Set the expiry date to be in 1, 2, 3 days
		domain.RGPStatus.PurgeDate = time.Now().AddDate(0, 0, i+1).UTC()
		// Set the domain to be pending delete
		domain.Status.PendingDelete = true

		createdDomain, err := repo.Create(context.Background(), domain)
		s.Require().NoError(err)
		s.Require().NotNil(createdDomain)

		expecteddomains[i] = createdDomain
	}

	// List domains that are pending delete (0 as of now)
	domains, err := repo.ListPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 0), 25, "domaintestRar", "domaintesttld", "")
	s.Require().NoError(err)
	s.Require().Equal(0, len(domains))

	// List domains that are pending delete
	domains, err = repo.ListPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 5), 25, "domaintestRar", "", "")
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// Test the count endpoint while we are here
	count, err := repo.CountPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 0), "domaintestRar", "domaintesttld")
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	count, err = repo.CountPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 5), "domaintestRar", "")
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 5), "idontexist", "")
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	// Now add a cursor and list the last domain
	domains, err = repo.ListPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 5), 25, "domaintestRar", "domaintesttld", expecteddomains[1].RoID.String())
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Cause an error due to invalid roid
	_, err = repo.ListPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 0), 25, "domaintestRar", "domaintesttld", "1234_CONT-APEX")
	s.Require().ErrorIs(err, entities.ErrInvalidRoid)

	// Cause an error due to invalid roid int64
	_, err = repo.ListPurgeableDomains(context.Background(), time.Now().AddDate(0, 0, 0), 25, "domaintestRar", "domaintesttld", "ABCD_DOM-APEX")
	s.Require().Error(err)

}

func (s *DomainSuite) TestGetInt64RoidFromDomainRoidString() {
	// Test with a valid DOMAIN_ROID_ID
	roidString := "1234_DOM-APEX"
	expectedRoid := int64(1234)
	roid, err := getInt64RoidFromDomainRoidString(roidString)
	s.Require().NoError(err)
	s.Require().Equal(expectedRoid, roid)

	// Test with an empty string
	roidString = ""
	expectedRoid = int64(0)
	roid, err = getInt64RoidFromDomainRoidString(roidString)
	s.Require().NoError(err)
	s.Require().Equal(expectedRoid, roid)

	// Test with an invalid DOMAIN_ROID_ID
	roidString = "1234_CONT-APEX"
	roid, err = getInt64RoidFromDomainRoidString(roidString)
	s.Require().ErrorIs(err, entities.ErrInvalidRoid)
	s.Require().Equal(int64(0), roid)

	// Test with an invalid roid int64
	roidString = "ABCD_DOM-APEX"
	roid, err = getInt64RoidFromDomainRoidString(roidString)
	s.Require().Error(err)
	s.Require().Equal(int64(0), roid)

	// Test with and invalid roid
	roidString = "geoff.domain.name"
	roid, err = getInt64RoidFromDomainRoidString(roidString)
	s.Require().Error(err)
	s.Require().Equal(int64(0), roid)
}

func (s *DomainSuite) TestDomainRepository_ListRestoredDomains() {
	// Create a couple of domains with different expiry dates
	tx := s.db.Begin()
	defer tx.Rollback()

	repo := NewDomainRepository(tx, "APEX")

	// Create 3 domains
	expecteddomains := make([]*entities.Domain, 3)
	for i := 0; i < 3; i++ {
		// Create a domain
		roid := fmt.Sprintf("1234%d_DOM-APEX", i)
		name := fmt.Sprintf("geoff-%d.domaintesttld", i)
		domain, err := entities.NewDomain(roid, name, "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
		s.Require().NoError(err)
		domain.ClID = "domaintestRar"
		domain.TLDName = "domaintesttld"
		domain.RegistrantID = "myTestContact007"
		domain.AdminID = "myTestContact007"
		domain.TechID = "myTestContact007"
		domain.BillingID = "myTestContact007"
		// Set the domain to be pending restore
		domain.Status.PendingRestore = true

		createdDomain, err := repo.Create(context.Background(), domain)
		s.Require().NoError(err)
		s.Require().NotNil(createdDomain)

		expecteddomains[i] = createdDomain
	}

	// List domains that are pending restore (3)
	domains, err := repo.ListRestoredDomains(context.Background(), 25, "domaintestRar", "domaintesttld", "")
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// List domains that are pending restore without tld
	domains, err = repo.ListRestoredDomains(context.Background(), 25, "domaintestRar", "", "")
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// List domains that are pending restore without registrar
	domains, err = repo.ListRestoredDomains(context.Background(), 25, "", "", "")
	s.Require().NoError(err)
	s.Require().Equal(3, len(domains))

	// Test the count endpoint while we are here
	count, err := repo.CountRestoredDomains(context.Background(), "domaintestRar", "domaintesttld")
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountRestoredDomains(context.Background(), "domaintestRar", "")
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountRestoredDomains(context.Background(), "", "")
	s.Require().NoError(err)
	s.Require().Equal(int64(3), count)

	count, err = repo.CountRestoredDomains(context.Background(), "idontexist", "")
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	count, err = repo.CountRestoredDomains(context.Background(), "", "idontexist")
	s.Require().NoError(err)
	s.Require().Equal(int64(0), count)

	// Now add a cursor and list the last domain
	domains, err = repo.ListRestoredDomains(context.Background(), 25, "domaintestRar", "domaintesttld", expecteddomains[1].RoID.String())
	s.Require().NoError(err)
	s.Require().Equal(1, len(domains))

	// Cause an error due to invalid roid
	_, err = repo.ListRestoredDomains(context.Background(), 25, "domaintestRar", "domaintesttld", "1234_CONT-APEX")
	s.Require().ErrorIs(err, entities.ErrInvalidRoid)

	// Cause an error due to invalid roid int64
	_, err = repo.ListRestoredDomains(context.Background(), 25, "domaintestRar", "domaintesttld", "ABCD_DOM-APEX")
	s.Require().Error(err)

}

func (s *DomainSuite) TestDomainRepository_BulkCreate() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	// Create a slice of domains to bulk-create.
	var domains []*entities.Domain
	for i := 0; i < 3; i++ {
		domain, err := entities.NewDomain(
			fmt.Sprintf("BULK%d_DOM-APEX", i),
			fmt.Sprintf("bulk%d.domaintesttld", i),
			"GoMamma",
			"Tr4nsf3r-C0de-Xq9#Lm2!",
		)
		s.Require().NoError(err)
		domain.ClID = "domaintestRar"
		domain.RegistrantID = "myTestContact007"
		domain.AdminID = "myTestContact007"
		domain.TechID = "myTestContact007"
		domain.BillingID = "myTestContact007"

		// Intentionally add hosts to ensure BulkCreate does NOT persist them.
		domain.Hosts = s.hosts

		domains = append(domains, domain)
	}

	// Bulk-create domains.
	err := repo.BulkCreate(context.Background(), domains)
	s.Require().NoError(err)

	// Verify each domain is created without hosts linked.
	for i, d := range domains {
		retrievedDomain, err := repo.GetDomainByName(context.Background(), d.Name.String(), true)
		s.Require().NoError(err)
		s.Require().NotNil(retrievedDomain)
		s.Require().Equal(d.Name, retrievedDomain.Name)
		s.Require().Equal(d.ClID, retrievedDomain.ClID)
		s.Require().NotEmpty(retrievedDomain.RoID)

		// We expect zero hosts because BulkCreate omits host creation/linking.
		s.Require().Equal(0, len(retrievedDomain.Hosts),
			"domain %d was not supposed to have hosts, but found %d", i, len(retrievedDomain.Hosts))
	}
}

// An entity whose TLDName has been changed must not move the domain between
// TLDs — and therefore between operators (ADR-0006). This is #415 arriving
// through the repository instead of the bulk importer.
func (s *DomainSuite) TestDomainRepository_UpdateDomainCannotChangeTLD() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	domain, err := entities.NewDomain("1234_DOM-APEX", "tldguard.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"
	created, err := repo.Create(context.Background(), domain)
	s.Require().NoError(err)

	created.TLDName = "domaintesttld0" // a real, different TLD of this suite
	created.ClID = "domaintestRar"
	_, err = repo.UpdateDomain(context.Background(), created)
	s.Require().ErrorIs(err, entities.ErrDomainNotFound, "a domain in another TLD is not this one to update")

	unchanged, err := repo.GetDomainByName(context.Background(), "tldguard.domaintesttld", false)
	s.Require().NoError(err)
	s.Require().Equal("domaintesttld", unchanged.TLDName.String(), "the domain must stay in its own TLD")
}

// Save() inserted when no row matched, so an update path could create a domain.
func (s *DomainSuite) TestDomainRepository_UpdateDomainDoesNotInsert() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")

	domain, err := entities.NewDomain("9999_DOM-APEX", "never-created.domaintesttld", "GoMamma", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	domain.ClID = "domaintestRar"

	_, err = repo.UpdateDomain(context.Background(), domain)
	s.Require().ErrorIs(err, entities.ErrDomainNotFound)

	_, err = repo.GetDomainByName(context.Background(), "never-created.domaintesttld", false)
	s.Require().Error(err, "the update must not have created the domain")
}

func (s *DomainSuite) TestDomainRepository_DSRecords() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")
	ctx := context.Background()

	domain, err := entities.NewDomain("98765_DOM-APEX", "signed.domaintesttld", "domaintestRar", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	a, err := entities.NewDSRecord(2371, 13, 2, "49FD46E6C4B45C55D4AC69CBD3CD34AC1AFE51DE3DC8B27C3F72E84BC2E1D3F4")
	s.Require().NoError(err)
	b, err := entities.NewDSRecord(15288, 8, 4, strings.Repeat("AB", 48))
	s.Require().NoError(err)
	s.Require().NoError(domain.SetDSRecords([]entities.DSRecord{a, b}))

	_, err = repo.Create(ctx, domain)
	s.Require().NoError(err)

	got, err := repo.GetDomainByName(ctx, "signed.domaintesttld", false)
	s.Require().NoError(err)
	s.Require().Equal([]entities.DSRecord{a, b}, got.DSRecords, "written with the domain, read back in order")
	got, err = repo.GetDomainByName(ctx, "signed.domaintesttld", true)
	s.Require().NoError(err)
	s.Require().Len(got.DSRecords, 2, "also with hosts preloaded")

	// A column update neither adds nor drops DS records.
	got.DSRecords = nil
	got.DropCatch = true
	_, err = repo.UpdateDomain(ctx, got)
	s.Require().NoError(err)
	got, err = repo.GetDomainByName(ctx, "signed.domaintesttld", false)
	s.Require().NoError(err)
	s.Require().True(got.DropCatch)
	s.Require().Len(got.DSRecords, 2)

	// They go with the domain.
	s.Require().NoError(repo.DeleteDomainByName(ctx, testPlatformScope, "signed.domaintesttld"))
	var left int64
	s.Require().NoError(tx.Table("domain_ds_records").Where("domain_ro_id = ?", 98765).Count(&left).Error)
	s.Require().Zero(left)
}

func (s *DomainSuite) TestDomainRepository_GetActiveDomainDS() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewDomainRepository(tx, "APEX")
	ctx := context.Background()
	digest := "49FD46E6C4B45C55D4AC69CBD3CD34AC1AFE51DE3DC8B27C3F72E84BC2E1D3F4"

	// A delegated domain: active, with hosts, so in the zone.
	delegated, err := entities.NewDomain("5551_DOM-APEX", "delegated.domaintesttld", "domaintestRar", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	delegated.Hosts = s.hosts
	delegated.Status.Inactive = false
	ds, err := entities.NewDSRecord(2371, 13, 2, digest)
	s.Require().NoError(err)
	s.Require().NoError(delegated.SetDSRecords([]entities.DSRecord{ds}))
	_, err = repo.Create(ctx, delegated)
	s.Require().NoError(err)

	// An inactive one with DS records: not in the zone, so neither are they.
	idle, err := entities.NewDomain("5552_DOM-APEX", "idle.domaintesttld", "domaintestRar", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	idle.Status.Inactive = true
	s.Require().NoError(idle.SetDSRecords([]entities.DSRecord{ds}))
	_, err = repo.Create(ctx, idle)
	s.Require().NoError(err)

	// One flagged active but with no nameserver link, as a half-applied
	// host change can leave it: no delegation, so no DS either.
	unlinked, err := entities.NewDomain("5553_DOM-APEX", "unlinked.domaintesttld", "domaintestRar", "Tr4nsf3r-C0de-Xq9#Lm2!")
	s.Require().NoError(err)
	unlinked.Status.Inactive = false
	s.Require().NoError(unlinked.SetDSRecords([]entities.DSRecord{ds}))
	_, err = repo.Create(ctx, unlinked)
	s.Require().NoError(err)

	rrs, err := repo.GetActiveDomainDS(ctx, s.tld)
	s.Require().NoError(err)
	s.Require().Len(rrs, 1, "only the delegated domain's DS record")
	s.Require().Equal("delegated.domaintesttld.\t3600\tIN\tDS\t2371 13 2 "+digest, rrs[0].String())
}
