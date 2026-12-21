package postgres

import (
	"context"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The rules for registrars that are not connected and what they keep per
// registrar (ADR 0028, decision 5).
func (s *RegistrarSuite) TestUnconnectedRegistrarRepository() {
	tx := s.db.Begin()
	defer tx.Rollback()
	ctx := context.Background()
	rars := NewGormRegistrarRepository(tx)
	repo := NewUnconnectedRegistrarRepository(tx)

	// Until they are set, the rules are the defaults.
	rules, err := repo.GetRules(ctx)
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.DefaultUnconnectedRegistrarRules(), rules)

	for _, clid := range []string{"unc-prov", "unc-conn"} {
		rar, _ := entities.NewRegistrar(clid, "Unconnected "+clid+" Inc.", "contact@"+clid+".example", 0, getValidRegistrarPostalInfoArr())
		_, err := rars.Create(ctx, rar)
		require.NoError(s.T(), err)
	}
	require.NoError(s.T(), tx.Exec("UPDATE registrars SET connection = 'provisioned' WHERE cl_id = 'unc-prov'").Error)
	require.NoError(s.T(), tx.Exec("UPDATE registrars SET connection = 'connected' WHERE cl_id = 'unc-conn'").Error)

	// A registrar with no row has no renewals and no hold.
	st, err := repo.State(ctx, "unc-prov")
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.UnconnectedRegistrarState{ClID: "unc-prov"}, st)

	// Renewals are counted in the database.
	for i := 0; i < 3; i++ {
		require.NoError(s.T(), repo.RecordAutoRenewal(ctx, "unc-prov"))
	}
	st, err = repo.State(ctx, "unc-prov")
	require.NoError(s.T(), err)
	require.Equal(s.T(), 3, st.AutoRenewals)
	require.Nil(s.T(), st.HeldAt)

	// The first hold is the hold; a second keeps the first and its reason.
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	newly, err := repo.Hold(ctx, "unc-prov", "first reason", at)
	require.NoError(s.T(), err)
	require.True(s.T(), newly)
	newly, err = repo.Hold(ctx, "unc-prov", "second reason", at.Add(time.Hour))
	require.NoError(s.T(), err)
	require.False(s.T(), newly)
	st, err = repo.State(ctx, "unc-prov")
	require.NoError(s.T(), err)
	require.NotNil(s.T(), st.HeldAt)
	require.True(s.T(), at.Equal(*st.HeldAt))
	require.Equal(s.T(), "first reason", st.HeldReason)
	require.Equal(s.T(), 3, st.AutoRenewals, "a hold keeps the count")

	// A release ends the hold and keeps the count; releasing a registrar
	// with no hold, or no row, changes nothing.
	require.NoError(s.T(), repo.Release(ctx, "unc-prov"))
	st, err = repo.State(ctx, "unc-prov")
	require.NoError(s.T(), err)
	require.Nil(s.T(), st.HeldAt)
	require.Equal(s.T(), 3, st.AutoRenewals)
	require.NoError(s.T(), repo.Release(ctx, "unc-prov"))
	require.NoError(s.T(), repo.Release(ctx, "unc-nobody"))
	newly, err = repo.Hold(ctx, "unc-prov", "first reason", at)
	require.NoError(s.T(), err)
	require.True(s.T(), newly, "a released registrar can be held again")

	// A hold on a registrar with no row yet makes the row.
	newly, err = repo.Hold(ctx, "unc-conn", "held while provisioned", at)
	require.NoError(s.T(), err)
	require.True(s.T(), newly)

	// Only a registrar that is not connected counts as held.
	held, err := repo.ListHeld(ctx)
	require.NoError(s.T(), err)
	var clids []string
	for _, h := range held {
		clids = append(clids, h.ClID)
	}
	require.Contains(s.T(), clids, "unc-prov")
	require.NotContains(s.T(), clids, "unc-conn", "a connected registrar's old hold does not count")

	// Poll queues: only registrars that are not connected, at or above the
	// depth asked for, deepest first.
	for i := 0; i < 3; i++ {
		require.NoError(s.T(), tx.Create(&PollMessageRecord{ClID: "unc-prov", CreatedAt: at, Message: "transfer requested"}).Error)
		require.NoError(s.T(), tx.Create(&PollMessageRecord{ClID: "unc-conn", CreatedAt: at, Message: "transfer requested"}).Error)
	}
	depths, err := repo.PollQueueDepths(ctx, 3)
	require.NoError(s.T(), err)
	var prov int
	for _, d := range depths {
		require.NotEqual(s.T(), "unc-conn", d.ClID)
		if d.ClID == "unc-prov" {
			prov = d.Depth
			require.Equal(s.T(), "provisioned", d.Connection)
		}
	}
	require.Equal(s.T(), 3, prov)
	depths, err = repo.PollQueueDepths(ctx, 4)
	require.NoError(s.T(), err)
	for _, d := range depths {
		require.NotEqual(s.T(), "unc-prov", d.ClID, "below the depth asked for")
	}

	// Setting the rules stores them and releases every hold; the counts stay.
	require.NoError(s.T(), repo.SetRules(ctx, entities.UnconnectedRegistrarRules{AutoRenewDays: 30, AutoRenewLimit: 10, PollQueueWarning: 50}))
	rules, err = repo.GetRules(ctx)
	require.NoError(s.T(), err)
	require.Equal(s.T(), 30, rules.AutoRenewDays)
	require.Equal(s.T(), 10, rules.AutoRenewLimit)
	require.Equal(s.T(), 50, rules.PollQueueWarning)
	require.False(s.T(), rules.UpdatedAt.IsZero())
	st, err = repo.State(ctx, "unc-prov")
	require.NoError(s.T(), err)
	require.Nil(s.T(), st.HeldAt)
	require.Empty(s.T(), st.HeldReason)
	require.Equal(s.T(), 3, st.AutoRenewals)

	// Setting them again replaces the one row.
	require.NoError(s.T(), repo.SetRules(ctx, entities.UnconnectedRegistrarRules{AutoRenewDays: 0, AutoRenewLimit: 0, PollQueueWarning: 1}))
	rules, err = repo.GetRules(ctx)
	require.NoError(s.T(), err)
	require.Zero(s.T(), rules.AutoRenewDays, "zero is stored as zero, not read as unset")
	var rows int64
	require.NoError(s.T(), tx.Model(&UnconnectedRegistrarRulesRecord{}).Count(&rows).Error)
	require.Equal(s.T(), int64(1), rows)
}
