package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMigrateRegistrarFamilyEPPPolicy runs the migration on families as the
// previous release left them: the policy in the policy column, NULL for
// "default", and epp_policy NULL, as AutoMigrate adds it. It works in a
// schema of its own, inside a transaction that is rolled back.
func TestMigrateRegistrarFamilyEPPPolicy(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	for _, stmt := range []string{
		"CREATE SCHEMA family_migration_test",
		"SET LOCAL search_path TO family_migration_test",
		"CREATE TABLE epp_policies (name varchar(32) PRIMARY KEY)",
		`CREATE TABLE registrar_families (name varchar(32) PRIMARY KEY, policy varchar(32), epp_policy varchar(32),
			CONSTRAINT fk_registrar_families_policy FOREIGN KEY (policy) REFERENCES epp_policies(name) ON DELETE RESTRICT)`,
		"CREATE INDEX idx_registrar_families_policy ON registrar_families (policy)",
		"INSERT INTO epp_policies VALUES ('default'), ('gold')",
		"INSERT INTO registrar_families VALUES ('limited-by-default', NULL, NULL), ('limited-by-gold', 'gold', NULL)",
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}
	read := func() map[string]*string {
		var rows []struct {
			Name      string
			EPPPolicy *string `gorm:"column:epp_policy"`
		}
		require.NoError(t, tx.Raw("SELECT name, epp_policy FROM registrar_families").Scan(&rows).Error)
		out := map[string]*string{}
		for _, r := range rows {
			out[r.Name] = r.EPPPolicy
		}
		return out
	}

	require.NoError(t, migrateRegistrarFamilyEPPPolicy(tx))
	got := read()
	require.NotNil(t, got["limited-by-default"])
	assert.Equal(t, "default", *got["limited-by-default"], "a family that had the default policy keeps its limits, by name")
	require.NotNil(t, got["limited-by-gold"])
	assert.Equal(t, "gold", *got["limited-by-gold"])
	assert.False(t, tx.Migrator().HasColumn("registrar_families", "policy"), "the old column is gone")

	// A family made after the migration only groups, and a rerun leaves it so.
	require.NoError(t, tx.Exec("INSERT INTO registrar_families (name) VALUES ('grouped')").Error)
	require.NoError(t, migrateRegistrarFamilyEPPPolicy(tx))
	got = read()
	assert.Nil(t, got["grouped"], "no policy: a rerun does not limit it")
	assert.Equal(t, "gold", *got["limited-by-gold"])

	// With the old key gone, the policy it held is free once the family lets go.
	require.NoError(t, tx.Exec("UPDATE registrar_families SET epp_policy = NULL WHERE name = 'limited-by-gold'").Error)
	assert.NoError(t, tx.Exec("DELETE FROM epp_policies WHERE name = 'gold'").Error)
}
