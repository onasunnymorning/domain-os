package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestTLDLaunchPlanRoundTrip stores a TLD's launch plan (ADR 0026) in the
// TLD's own columns and reads it back: no plan, a plan with no window, an
// open-ended window and a closed one.
func (s *TLDSuite) TestTLDLaunchPlanRoundTrip() {
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewGormTLDRepo(tx)
	ctx := context.Background()
	t := s.T()

	tld, err := entities.NewTLD("launchplan", "TLDSuiteRo")
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, tld))

	read := func() *entities.TLD {
		got, err := repo.GetByName(ctx, "launchplan", false)
		require.NoError(t, err)
		return got
	}
	assert.Nil(t, read().LaunchPlan, "a TLD starts with no plan")

	starts := time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC)
	ends := starts.AddDate(0, 0, 104)
	plans := []*entities.LaunchPlan{
		{Basis: entities.RPMBasisExemptBrand, Ruleset: entities.RPMRuleset2012},
		{Basis: entities.RPMBasisStandard, Ruleset: entities.RPMRuleset2026, SunriseType: entities.SunriseTypeEndDate, Claims: &entities.ClaimsWindow{Starts: starts}},
		{Basis: entities.RPMBasisStandard, Ruleset: entities.RPMRuleset2026, SunriseType: entities.SunriseTypeStartDate, Claims: &entities.ClaimsWindow{Starts: starts, Ends: &ends}},
	}
	for _, plan := range plans {
		tld = read()
		require.NoError(t, tld.SetLaunchPlan(plan, starts.AddDate(0, -3, 0)))
		require.NoError(t, repo.Update(ctx, tld))
		assert.Equal(t, plan, read().LaunchPlan)
		withPhases, err := repo.GetWithPhases(ctx, "launchplan")
		require.NoError(t, err)
		assert.Equal(t, plan, withPhases.LaunchPlan, "the cheap reader carries the plan too")
	}

	tld = read()
	require.NoError(t, tld.SetLaunchPlan(nil, starts.AddDate(0, -3, 0)))
	require.NoError(t, repo.Update(ctx, tld))
	assert.Nil(t, read().LaunchPlan, "a removed plan leaves nothing behind")
}

// TestRetireClaimsModePhases: the migration deletes the phases stored with
// the retired claims mode, started or not, with their prices, and leaves
// every other phase alone. It works in a schema of its own, inside a
// transaction that is rolled back.
func TestRetireClaimsModePhases(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	for _, stmt := range []string{
		"CREATE SCHEMA claims_mode_test",
		"SET LOCAL search_path TO claims_mode_test",
		"CREATE TABLE phases (id bigint PRIMARY KEY, tld_name text, name text, launch_mode text, starts timestamptz, ends timestamptz)",
		"CREATE TABLE prices (phase_id bigint REFERENCES phases(id) ON DELETE CASCADE, currency text)",
		`INSERT INTO phases VALUES (1, 'example', 'ga', '', now(), NULL), (2, 'example', 'sunrise', 'sunrise', now(), NULL),
			(3, 'example', 'started-claims', 'claims', now() - interval '10 days', now() + interval '80 days'),
			(4, 'example', 'future-claims', 'claims', now() + interval '10 days', NULL)`,
		"INSERT INTO prices VALUES (1, 'USD'), (3, 'USD'), (4, 'EUR')",
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}
	require.NoError(t, retireClaimsModePhases(tx))

	var names []string
	require.NoError(t, tx.Raw("SELECT name FROM phases ORDER BY id").Scan(&names).Error)
	assert.Equal(t, []string{"ga", "sunrise"}, names)
	var prices int64
	require.NoError(t, tx.Raw("SELECT count(*) FROM prices").Scan(&prices).Error)
	assert.EqualValues(t, 1, prices, "a retired phase's prices go with it")

	require.NoError(t, retireClaimsModePhases(tx), "a rerun finds none")
}

// TestLockTLDSerializes: a second transaction waits on the TLD's row lock
// until the first ends, which is what keeps two plan-affecting writes from
// each validating against a TLD the other is about to change.
func (s *TLDSuite) TestLockTLDSerializes() {
	t := s.T()
	ctx := context.Background()
	repo := NewGormTLDRepo(s.db)
	tld, err := entities.NewTLD("locktest", "TLDSuiteRo")
	require.NoError(t, err)
	_ = repo.DeleteByName(ctx, testPlatformScope, "locktest")
	require.NoError(t, repo.Create(ctx, tld))
	defer func() { _ = repo.DeleteByName(ctx, testPlatformScope, "locktest") }()

	first := s.db.Begin()
	require.NoError(t, NewGormTLDRepo(first).LockTLD(ctx, "locktest"))

	acquired := make(chan error, 1)
	go func() {
		second := s.db.Begin()
		defer second.Rollback()
		acquired <- NewGormTLDRepo(second).LockTLD(ctx, "locktest")
	}()
	// A domain insert's foreign-key check (KEY SHARE on the TLD's row) does
	// not wait for a phase write.
	var seen []string
	fk := s.db.Begin()
	require.NoError(t, fk.Exec("SET LOCAL lock_timeout = '2s'").Error)
	require.NoError(t, fk.Raw("SELECT name FROM tlds WHERE name = ? FOR KEY SHARE", "locktest").Scan(&seen).Error)
	require.NoError(t, fk.Rollback().Error)
	assert.Equal(t, []string{"locktest"}, seen)

	select {
	case err := <-acquired:
		t.Fatalf("the second writer did not wait for the first (its lock call returned %v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, first.Rollback().Error)
	select {
	case err := <-acquired:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the second writer never got the lock")
	}

	assert.NoError(t, repo.LockTLD(ctx, "no-such-tld"), "a TLD that does not exist locks nothing")
}
