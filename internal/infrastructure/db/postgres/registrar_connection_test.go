package postgres

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// TestSetConnection: the connection state has one writer (ADR 0028). A
// registrar is stored provisioned, a whole-registrar save carrying a stale
// state does not put it back, and writing the state does not undo a profile
// change made since the registrar was read.
func (s *RegistrarSuite) TestSetConnection() {
	tx := s.db.Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewGormRegistrarRepository(tx)

	registrar, _ := entities.NewRegistrar("connection-rar", "Gomamma Connection Inc.",
		"contact@gomamma.com", 12347, getValidRegistrarPostalInfoArr())
	created, err := repo.Create(ctx, registrar)
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.RegistrarConnectionProvisioned, created.Connection)

	connected, err := repo.SetConnection(ctx, "connection-rar", entities.RegistrarConnectionConnected)
	require.NoError(s.T(), err)
	require.True(s.T(), connected.IsConnected())

	// A profile save from a copy read while it was provisioned keeps it
	// connected, and writing the state keeps the rename.
	created.Name = "Renamed Connection Inc."
	updated, err := repo.Update(ctx, created)
	require.NoError(s.T(), err)
	require.Equal(s.T(), "Renamed Connection Inc.", updated.Name)
	require.True(s.T(), updated.IsConnected(), "a stale save disconnected the registrar")
	onboarding, err := repo.SetConnection(ctx, "connection-rar", entities.RegistrarConnectionOnboarding)
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.RegistrarConnectionOnboarding, onboarding.Connection)
	require.Equal(s.T(), "Renamed Connection Inc.", onboarding.Name)
	// And a save from a copy that is still connected does not connect it.
	updated, err = repo.Update(ctx, connected)
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.RegistrarConnectionOnboarding, updated.Connection, "a stale save connected the registrar")

	_, err = repo.SetConnection(ctx, "connection-rar", "live")
	require.ErrorIs(s.T(), err, entities.ErrInvalidRegistrarConnection)
	_, err = repo.SetConnection(ctx, "no-such-registrar", entities.RegistrarConnectionConnected)
	require.ErrorIs(s.T(), err, entities.ErrRegistrarNotFound)

	// The list shows the state and filters on it.
	other, _ := entities.NewRegistrar("connection-rar-2", "Gomamma Sponsor Inc.",
		"contact@gomamma.com", 12348, getValidRegistrarPostalInfoArr())
	_, err = repo.Create(ctx, other)
	require.NoError(s.T(), err)
	list := func(connection string) map[string]entities.RegistrarConnection {
		items, _, err := repo.List(ctx, queries.ListItemsQuery{PageSize: 100, Filter: queries.ListRegistrarsFilter{ClidLike: "connection-rar", ConnectionEquals: connection}})
		require.NoError(s.T(), err)
		out := map[string]entities.RegistrarConnection{}
		for _, item := range items {
			out[item.ClID.String()] = item.Connection
		}
		return out
	}
	require.Equal(s.T(), map[string]entities.RegistrarConnection{
		"connection-rar": entities.RegistrarConnectionOnboarding, "connection-rar-2": entities.RegistrarConnectionProvisioned,
	}, list(""))
	require.Equal(s.T(), map[string]entities.RegistrarConnection{"connection-rar-2": entities.RegistrarConnectionProvisioned}, list("provisioned"))
	require.Empty(s.T(), list("connected"))

	// A row that predates the column reads as provisioned everywhere.
	require.NoError(s.T(), tx.Exec("UPDATE registrars SET connection = NULL WHERE cl_id = 'connection-rar-2'").Error)
	got, err := repo.GetByClID(ctx, "connection-rar-2", false)
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.RegistrarConnectionProvisioned, got.Connection)
	require.Equal(s.T(), entities.RegistrarConnectionProvisioned, list("")["connection-rar-2"])
}

// The access a login is admitted on carries its registrar's connection
// state, so a login of a registrar that is not connected is refused.
func (s *EPPCredentialSuite) TestAccessCarriesTheConnectionState() {
	tx := s.begin()
	ctx := context.Background()
	repo := NewEPPCredentialRepository(tx)
	s.registrar(tx, "epp-conn-rar", 9151)
	addLogin := func(a *entities.EPPRegistrarAccess) ([]entities.DomainEvent, error) {
		_, err := a.AddLogin("epp-conn-login", entities.EPPLoginRoleTransform, "tester", s.now)
		return nil, err
	}

	saved, err := repo.UpdateAccess(ctx, "epp-conn-rar", addLogin)
	s.Require().NoError(err)
	s.Equal(entities.RegistrarConnectionProvisioned, saved.Connection)
	got, err := repo.GetAccessByLogin(ctx, "epp-conn-login")
	s.Require().NoError(err)
	s.Equal(entities.RegistrarConnectionProvisioned, got.Connection, "credentials can be prepared before the registrar connects")

	_, err = NewGormRegistrarRepository(tx).SetConnection(ctx, "epp-conn-rar", entities.RegistrarConnectionConnected)
	s.Require().NoError(err)
	got, err = repo.GetAccessByLogin(ctx, "epp-conn-login")
	s.Require().NoError(err)
	s.Equal(entities.RegistrarConnectionConnected, got.Connection)
	got, err = repo.GetAccess(ctx, "epp-conn-rar")
	s.Require().NoError(err)
	s.Equal(entities.RegistrarConnectionConnected, got.Connection)

	// Saving the access does not write the state, whatever the copy says.
	_, err = repo.UpdateAccess(ctx, "epp-conn-rar", func(a *entities.EPPRegistrarAccess) ([]entities.DomainEvent, error) {
		a.Connection = entities.RegistrarConnectionProvisioned
		_, err := a.AddAllowedNetwork("192.0.2.0/24", "", "tester", s.now)
		return nil, err
	})
	s.Require().NoError(err)
	got, err = repo.GetAccess(ctx, "epp-conn-rar")
	s.Require().NoError(err)
	s.Equal(entities.RegistrarConnectionConnected, got.Connection)

	// A row that predates the column is not connected.
	s.Require().NoError(tx.Exec("UPDATE registrars SET connection = NULL WHERE cl_id = 'epp-conn-rar'").Error)
	got, err = repo.GetAccessByLogin(ctx, "epp-conn-login")
	s.Require().NoError(err)
	s.Equal(entities.RegistrarConnectionProvisioned, got.Connection)
}

// TestMigrateRegistrarConnection runs the migration on registrars as the
// previous release left them: no state (the column NULL, as AutoMigrate
// adds it). It works in a schema of its own, inside a transaction that is
// rolled back.
func TestMigrateRegistrarConnection(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	for _, stmt := range []string{
		"CREATE SCHEMA connection_migration_test",
		"SET LOCAL search_path TO connection_migration_test",
		"CREATE TABLE registrars (cl_id text PRIMARY KEY, connection text)",
		"CREATE TABLE epp_logins (login_id text PRIMARY KEY, cl_id text)",
		`INSERT INTO registrars VALUES ('with-login', NULL), ('with-two-logins', ''), ('bulk-created', NULL),
			('also-bulk-created', ''), ('onboarding-with-login', 'onboarding'), ('left-provisioned', 'provisioned')`,
		`INSERT INTO epp_logins VALUES ('l1', 'with-login'), ('l2', 'with-two-logins'), ('l3', 'with-two-logins'),
			('l4', 'onboarding-with-login'), ('l5', 'left-provisioned')`,
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}
	read := func() map[string]string {
		var rows []struct{ ClID, Connection string }
		require.NoError(t, tx.Raw("SELECT cl_id, connection FROM registrars").Scan(&rows).Error)
		out := map[string]string{}
		for _, r := range rows {
			out[r.ClID] = r.Connection
		}
		return out
	}
	want := map[string]string{
		"with-login": "connected", "with-two-logins": "connected",
		"bulk-created": "provisioned", "also-bulk-created": "provisioned",
		"onboarding-with-login": "onboarding", "left-provisioned": "provisioned",
	}

	require.NoError(t, migrateRegistrarConnection(tx))
	assert.Equal(t, want, read(), "a registrar with a login is connected, any other provisioned, and a state already set is kept")

	// A rerun reads nothing: a login added since does not connect anyone.
	require.NoError(t, tx.Exec("INSERT INTO epp_logins VALUES ('l6', 'bulk-created')").Error)
	require.NoError(t, migrateRegistrarConnection(tx))
	assert.Equal(t, want, read())

	// Without the logins table every registrar is provisioned.
	require.NoError(t, tx.Exec("DROP TABLE epp_logins").Error)
	require.NoError(t, tx.Exec("UPDATE registrars SET connection = NULL WHERE cl_id = 'with-login'").Error)
	require.NoError(t, migrateRegistrarConnection(tx))
	assert.Equal(t, "provisioned", read()["with-login"])
}

// NameTaken sees a name held as a name or as a nickname, and the directory
// answers a missing ID with its sentinel (ADR 0028).
func (s *RegistrarSuite) TestNameTaken() {
	tx := s.db.Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewGormRegistrarRepository(tx)

	registrar, _ := entities.NewRegistrar("name-taken-rar", "Gomamma Names Inc.",
		"contact@gomamma.com", 12349, getValidRegistrarPostalInfoArr())
	registrar.NickName = "Gomamma Names"
	_, err := repo.Create(ctx, registrar)
	require.NoError(s.T(), err)

	for name, want := range map[string]bool{"Gomamma Names Inc.": true, "Gomamma Names": true, "Gomamma": false, "gomamma names inc.": false} {
		taken, err := repo.NameTaken(ctx, name)
		require.NoError(s.T(), err)
		require.Equal(s.T(), want, taken, name)
	}

	_, err = NewIANARegistrarRepository(tx).GetByGurID(ctx, 987654321)
	require.ErrorIs(s.T(), err, entities.ErrDirectoryRegistrarNotFound)
}
