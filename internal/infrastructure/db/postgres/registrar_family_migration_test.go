package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
