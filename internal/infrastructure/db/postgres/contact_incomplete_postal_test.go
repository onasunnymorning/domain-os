package postgres

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// storeDepositContact stores a contact the way the escrow import does: the
// deposit's int form with its country code left blank, written through
// ToDBContact.
func (s *ContactSuite) storeDepositContact(repo *ContactRepository, id, roid string) {
	c, err := entities.NewContact(id, roid, "before@example.test", "Tr4nsf3r-C0de-Xq9#Lm2!", s.rarClid)
	s.Require().NoError(err)
	staged := entities.RDEContactPostalInfo{
		Type: "int", Name: "Example Person", Org: "Example Org",
		Address: entities.RDEAddress{Street: []string{"1 Example Street", "", ""}, City: "Example City", PostalCode: "1000"},
	}
	pi, missing, err := staged.ToDepositEntity()
	s.Require().NoError(err)
	s.Require().Equal([]string{entities.PostalInfoFieldCountryCode}, missing)
	c.PostalInfo[0] = pi
	s.Require().NoError(repo.db.Create(ToDBContact(c)).Error)
}

func (s *ContactSuite) storedRow(repo *ContactRepository, id string) *Contact {
	row := &Contact{}
	s.Require().NoError(repo.db.First(row, "id = ?", id).Error)
	return row
}

func (s *ContactSuite) TestIncompletePostalInfo_KeptByUpdateThatDoesNotTouchIt() {
	for name, update := range map[string]func(*ContactRepository, *entities.Contact) (*entities.Contact, error){
		"UpdateContact": func(r *ContactRepository, c *entities.Contact) (*entities.Contact, error) {
			return r.UpdateContact(context.Background(), c)
		},
		"UpdateContactIfUnchanged": func(r *ContactRepository, c *entities.Contact) (*entities.Contact, error) {
			return r.UpdateContactIfUnchanged(context.Background(), c)
		},
	} {
		s.Run(name, func() {
			tx := s.db.Begin()
			defer tx.Rollback()
			repo := NewContactRepository(tx, "APEX")
			s.storeDepositContact(repo, "incomplete-1", "7711_CONT-APEX")

			read, err := repo.GetContactByID(context.Background(), "incomplete-1")
			s.Require().NoError(err)
			read.Email = "after@example.test"
			_, err = update(repo, read)
			s.Require().NoError(err)

			row := s.storedRow(repo, "incomplete-1")
			s.Equal("after@example.test", row.Email)
			s.Equal("Example Person", row.NameInt)
			s.Equal("Example Org", row.OrgInt)
			s.Equal("1 Example Street", row.Street1Int)
			s.Equal("Example City", row.CityInt)
			s.Equal("1000", row.PCInt)
			s.Equal("", row.CCInt)
		})
	}
}

func (s *ContactSuite) TestIncompletePostalInfo_IsReadAsIncomplete() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewContactRepository(tx, "APEX")
	s.storeDepositContact(repo, "incomplete-2", "7712_CONT-APEX")

	read, err := repo.GetContactByID(context.Background(), "incomplete-2")
	s.Require().NoError(err)
	s.Nil(read.PostalInfo[0], "it is not postal info")
	s.Nil(read.PostalInfo[1])
	s.Nil(read.IncompletePostalInfo[1], "a type with nothing stored has nothing")
	s.Require().NotNil(read.IncompletePostalInfo[0])
	got := read.IncompletePostalInfo[0]
	s.Equal(entities.PostalInfoEnumType("int"), got.Type)
	s.Equal("Example Person", got.Name.String())
	s.Equal("Example Org", got.Org.String())
	s.Equal("1 Example Street", got.Address.Street1.String())
	s.Equal("Example City", got.Address.City.String())
	s.Equal("", got.Address.CountryCode.String())
	s.Equal([]string{entities.PostalInfoFieldCountryCode}, got.Missing)
	_, err = read.IsValid()
	s.NoError(err, "the contact is valid without it")
}

func (s *ContactSuite) TestIncompletePostalInfo_IsReplacedByPostalInfoOfItsType() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewContactRepository(tx, "APEX")
	s.storeDepositContact(repo, "incomplete-3", "7713_CONT-APEX")

	read, err := repo.GetContactByID(context.Background(), "incomplete-3")
	s.Require().NoError(err)
	// As the admin API's update does: the postal info sent replaces what
	// the contact has.
	addr, err := entities.NewAddress("Other City", "BE")
	s.Require().NoError(err)
	whole, err := entities.NewContactPostalInfo("int", "Other Person", addr)
	s.Require().NoError(err)
	read.PostalInfo = [2]*entities.ContactPostalInfo{whole}
	updated, err := repo.UpdateContact(context.Background(), read)
	s.Require().NoError(err)

	s.Require().NotNil(updated.PostalInfo[0])
	s.Equal("Other Person", updated.PostalInfo[0].Name.String())
	s.Equal("BE", updated.PostalInfo[0].Address.CountryCode.String())
	s.Nil(updated.IncompletePostalInfo[0])
	s.Equal("", s.storedRow(repo, "incomplete-3").OrgInt, "nothing of the incomplete form is left")
}
