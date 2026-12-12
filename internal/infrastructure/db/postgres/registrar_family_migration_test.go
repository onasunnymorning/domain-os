package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestMigrateRegistrarFamilyEPPPolicy runs the migration on families as the
// previous release left them: the policy in the policy column, NULL for
// "default", with epp_policy NULL and epp_policy_migrated false, as
// AutoMigrate adds them. It works in a schema of its own, inside a
// transaction that is rolled back.
func TestMigrateRegistrarFamilyEPPPolicy(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	for _, stmt := range []string{
		"CREATE SCHEMA family_migration_test",
		"SET LOCAL search_path TO family_migration_test",
		"CREATE TABLE epp_policies (name varchar(32) PRIMARY KEY)",
		`CREATE TABLE registrar_families (name varchar(32) PRIMARY KEY, policy varchar(32), epp_policy varchar(32),
			epp_policy_migrated boolean NOT NULL DEFAULT false,
			CONSTRAINT fk_registrar_families_policy FOREIGN KEY (policy) REFERENCES epp_policies(name) ON DELETE RESTRICT)`,
		"INSERT INTO epp_policies VALUES ('default'), ('gold'), ('silver')",
		"INSERT INTO registrar_families (name, policy) VALUES ('limited-by-default', NULL), ('limited-by-gold', 'gold')",
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}
	read := func() map[string]string {
		var rows []struct {
			Name      string
			EPPPolicy *string `gorm:"column:epp_policy"`
		}
		require.NoError(t, tx.Raw("SELECT name, epp_policy FROM registrar_families").Scan(&rows).Error)
		out := map[string]string{}
		for _, r := range rows {
			out[r.Name] = "(none)"
			if r.EPPPolicy != nil {
				out[r.Name] = *r.EPPPolicy
			}
		}
		return out
	}

	require.NoError(t, migrateRegistrarFamilyEPPPolicy(tx))
	assert.Equal(t, map[string]string{"limited-by-default": "default", "limited-by-gold": "gold"}, read(),
		"each family keeps its limits, by name")
	assert.True(t, tx.Migrator().HasColumn("registrar_families", "policy"), "the legacy column stays for the previous release (ADR 0010)")

	// This release then writes families, each marked migrated: one that only
	// groups, one whose policy it removes, one whose policy it changes.
	for _, stmt := range []string{
		"INSERT INTO registrar_families (name, epp_policy_migrated) VALUES ('grouped', true)",
		"UPDATE registrar_families SET epp_policy = NULL WHERE name = 'limited-by-default'",
		"UPDATE registrar_families SET epp_policy = 'silver' WHERE name = 'limited-by-gold'",
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}
	want := map[string]string{"grouped": "(none)", "limited-by-default": "(none)", "limited-by-gold": "silver"}
	require.NoError(t, migrateRegistrarFamilyEPPPolicy(tx))
	assert.Equal(t, want, read(), "a rerun changes nothing")

	// A rollback: the previous release makes a family its way, and its
	// migrate job puts the legacy foreign key back. The second deploy
	// migrates that family and leaves the others as this release set them.
	require.NoError(t, tx.Exec("INSERT INTO registrar_families (name, policy) VALUES ('made-by-old', 'gold')").Error)
	require.NoError(t, migrateRegistrarFamilyEPPPolicy(tx))
	want["made-by-old"] = "gold"
	assert.Equal(t, want, read(), "only the family the old release made is migrated")

	// The legacy column's values are not kept up, and no longer hold a policy.
	require.NoError(t, tx.Exec("UPDATE registrar_families SET epp_policy = NULL WHERE name = 'made-by-old'").Error)
	assert.NoError(t, tx.Exec("DELETE FROM epp_policies WHERE name = 'gold'").Error, "the legacy foreign key is gone")
}

// TestLegacyRegistrarFamilyDuringRollingDeploy covers a family the previous
// release writes after the migration ran, while both releases serve: its
// policy is in the legacy column and it is not marked migrated. It is read
// with that policy, so it stays limited and guarded; a write of this
// release makes the family this release's; and a policy's deletion leaves
// nothing in the legacy column for the previous release's foreign key to
// trip over after a rollback.
func TestLegacyRegistrarFamilyDuringRollingDeploy(t *testing.T) {
	// A connection of its own: the legacy column is added inside the
	// transaction, and a connection that had already prepared a read of the
	// table would refuse the changed row type (SQLSTATE 0A000).
	db := setupTestDB()
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	tx := db.Begin()
	defer tx.Rollback()
	repo := NewEPPPolicyRepository(tx)
	ctx := context.Background()
	noPolicyEvents := func(*entities.EPPPolicy) ([]entities.DomainEvent, error) { return nil, nil }
	for _, name := range []string{"legacy-gold", "legacy-silver"} {
		p := &entities.EPPPolicy{Name: name, UpdatedAt: time.Now().UTC(), Limits: entities.DefaultEPPPolicyLimits()}
		require.NoError(t, repo.SavePolicy(ctx, p, noPolicyEvents))
	}
	// The database as the previous release left it, and three families it
	// writes after the migration.
	for _, stmt := range []string{
		"ALTER TABLE registrar_families ADD COLUMN IF NOT EXISTS policy varchar(32)",
		`INSERT INTO registrar_families (name, policy, updated_at) VALUES
			('legacy-on-default', NULL, now()), ('legacy-on-gold', 'legacy-gold', now()), ('legacy-on-silver', 'legacy-silver', now())`,
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}
	policyOf := func(name string) string {
		f, err := repo.GetFamily(ctx, name)
		require.NoError(t, err)
		return f.EPPPolicy
	}
	assert.Equal(t, entities.EPPPolicyDefault, policyOf("legacy-on-default"), "limited as the release that made it meant")
	assert.Equal(t, "legacy-gold", policyOf("legacy-on-gold"))
	fs, err := repo.ListFamilies(ctx)
	require.NoError(t, err)
	listed := map[string]string{}
	for _, f := range fs {
		listed[f.Name] = f.EPPPolicy
	}
	assert.Equal(t, "legacy-gold", listed["legacy-on-gold"], "the list the EPP nodes load says the same")

	noPolicyDeleteEvents := func(*entities.EPPPolicy) []entities.DomainEvent { return nil }
	assert.ErrorIs(t, repo.DeletePolicy(ctx, "legacy-gold", noPolicyDeleteEvents), entities.ErrEPPPolicyInUse, "a legacy family is assigned it")

	// This release removes one family's policy and saves another: both are
	// then its own, and the next migration run leaves them alone.
	var was string
	require.NoError(t, repo.AssignFamilyPolicy(ctx, "legacy-on-gold", "", func(before string) []entities.DomainEvent { was = before; return nil }))
	assert.Equal(t, "legacy-gold", was)
	saved := &entities.RegistrarFamily{Name: "legacy-on-silver", DisplayName: "Silver", Members: []entities.ClIDType{}, UpdatedAt: time.Now().UTC()}
	require.NoError(t, repo.SaveFamily(ctx, saved, func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error) {
		assert.Equal(t, "legacy-silver", before.EPPPolicy, "what a save may be refused for")
		return nil, nil
	}))
	assert.Equal(t, "legacy-silver", saved.EPPPolicy, "a save keeps the policy")

	require.NoError(t, migrateRegistrarFamilyEPPPolicy(tx))
	assert.Empty(t, policyOf("legacy-on-gold"), "the removal is not undone")
	assert.Equal(t, "legacy-silver", policyOf("legacy-on-silver"))
	assert.Equal(t, entities.EPPPolicyDefault, policyOf("legacy-on-default"), "the untouched one is migrated")

	// The policy no family is assigned can go, and takes its legacy
	// references with it.
	require.NoError(t, repo.DeletePolicy(ctx, "legacy-gold", noPolicyDeleteEvents))
	var left int64
	require.NoError(t, tx.Raw("SELECT COUNT(*) FROM registrar_families WHERE policy = 'legacy-gold'").Scan(&left).Error)
	assert.Zero(t, left, "nothing for the previous release's foreign key to refuse")
	assert.ErrorIs(t, repo.DeletePolicy(ctx, "legacy-silver", noPolicyDeleteEvents), entities.ErrEPPPolicyInUse)
}
