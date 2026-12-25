package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestEPPContactIncompletePostalInfoOverPostgres follows a contact an escrow
// import stored with a blank country code, on the Postgres repository: its
// stored form survives an update of something else, the contact cannot be
// shown until it is repaired, and its registrar repairs it by sending what
// is missing.
func TestEPPContactIncompletePostalInfoOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	ctx := appcontext.WithUserID(context.Background(), "epp:"+f.rar1)
	repo := postgres.NewContactRepository(f.db, "EPPTEST")
	svc := NewEPPContactService(EPPContactServiceDeps{Contacts: repo, Roids: f.roids, Events: f.events})
	scope := entities.RegistrarClID(f.rar1)
	str := func(s string) *string { return &s }
	id := "i" + f.rar1

	// As the import stores it: past the contact rules, through ToDBContact.
	roid, err := f.roids.GenerateRoid("contact")
	require.NoError(t, err)
	c, err := entities.NewContact(id, roid.String(), "before@example.test", "Contact-Auth-1!", f.rar1)
	require.NoError(t, err)
	staged := entities.RDEContactPostalInfo{
		Type: "int", Name: "Example Person", Org: "Example Org",
		Address: entities.RDEAddress{Street: []string{"1 Example Street", "", ""}, City: "Example City", PostalCode: "1000"},
	}
	pi, missing, err := staged.ToDepositEntity()
	require.NoError(t, err)
	require.Equal(t, []string{entities.PostalInfoFieldCountryCode}, missing)
	c.PostalInfo[0] = pi
	require.NoError(t, f.db.Create(postgres.ToDBContact(c)).Error)
	t.Cleanup(func() { f.db.Exec("DELETE FROM contacts WHERE id = ?", id) })

	stored := func(t *testing.T) *entities.Contact {
		t.Helper()
		got, err := repo.GetContactByID(ctx, id)
		require.NoError(t, err)
		return got
	}

	t.Run("an update of the email keeps the stored form", func(t *testing.T) {
		_, err := svc.Update(ctx, scope, commands.EPPUpdateContactCommand{ID: id, Email: str("after@example.test")})
		require.NoError(t, err)
		got := stored(t)
		assert.Equal(t, "after@example.test", got.Email)
		require.NotNil(t, got.IncompletePostalInfo[0])
		assert.Equal(t, "Example Person", got.IncompletePostalInfo[0].Name.String())
		assert.Equal(t, "Example Org", got.IncompletePostalInfo[0].Org.String())
		assert.Equal(t, "1 Example Street", got.IncompletePostalInfo[0].Address.Street1.String())
		assert.Equal(t, "Example City", got.IncompletePostalInfo[0].Address.City.String())
	})
	t.Run("info is refused, naming the missing field and no value", func(t *testing.T) {
		_, err := svc.Info(ctx, scope, id)
		require.ErrorIs(t, err, entities.ErrEPPContactWithoutPostalInfo)
		assert.Contains(t, err.Error(), "the int postal address the registry holds has no country code: send <contact:addr> in an update")
		assert.NotContains(t, err.Error(), "Example")
	})
	t.Run("an update that leaves the field blank is refused and changes nothing", func(t *testing.T) {
		_, err := svc.Update(ctx, scope, commands.EPPUpdateContactCommand{ID: id,
			PostalInfo: []commands.EPPPostalInfo{{Type: "int", Name: str("Other Person")}}})
		require.ErrorIs(t, err, entities.ErrEPPPostalInfoIncomplete)
		assert.Contains(t, err.Error(), "no country code")
		assert.Equal(t, "Example Person", stored(t).IncompletePostalInfo[0].Name.String())
	})
	t.Run("the whole is validated: a completed int form must still be ASCII", func(t *testing.T) {
		_, err := svc.Update(ctx, scope, commands.EPPUpdateContactCommand{ID: id,
			PostalInfo: []commands.EPPPostalInfo{{Type: "int", Addr: &commands.EPPContactAddress{City: "Exämple City", CC: "BE"}}}})
		require.ErrorIs(t, err, entities.ErrInvalidASCIIInIntAddress)
		assert.NotNil(t, stored(t).IncompletePostalInfo[0])
	})
	t.Run("sending the address repairs it and keeps the name and organisation", func(t *testing.T) {
		_, err := svc.Update(ctx, scope, commands.EPPUpdateContactCommand{ID: id,
			PostalInfo: []commands.EPPPostalInfo{{Type: "int", Addr: &commands.EPPContactAddress{Streets: []string{"2 Example Street"}, City: "Example City", CC: "be"}}}})
		require.NoError(t, err)
		got := stored(t)
		assert.Nil(t, got.IncompletePostalInfo[0])
		require.NotNil(t, got.PostalInfo[0])
		assert.Equal(t, "Example Person", got.PostalInfo[0].Name.String())
		assert.Equal(t, "Example Org", got.PostalInfo[0].Org.String())
		assert.Equal(t, "2 Example Street", got.PostalInfo[0].Address.Street1.String())
		assert.Equal(t, "", got.PostalInfo[0].Address.PostalCode.String(), "the address is replaced whole, as in any update")
		assert.Equal(t, "BE", got.PostalInfo[0].Address.CountryCode.String())

		info, err := svc.Info(ctx, scope, id)
		require.NoError(t, err)
		assert.Equal(t, "Example Person", info.PostalInfo[0].Name.String())
	})
}
