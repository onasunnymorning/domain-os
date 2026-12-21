package postgres

import (
	"context"
	"fmt"

	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

func ianaRars(n int) []*entities.IANARegistrar {
	rars := make([]*entities.IANARegistrar, n)
	for i := range rars {
		rars[i] = &entities.IANARegistrar{GurID: 20000 + i, Name: fmt.Sprintf("registrar %d", i), Status: entities.IANARegistrarStatusAccredited}
	}
	return rars
}

func spec5Labels(n int) []*entities.Spec5Label {
	labels := make([]*entities.Spec5Label, n)
	for i := range labels {
		labels[i] = &entities.Spec5Label{Label: fmt.Sprintf("reserved-%04d", i), Type: "IGOs"}
	}
	return labels
}

// A whole-list replace is one transaction and is guarded against a
// truncated list (INV-05).
func (s *IANARarSuite) TestUpdateAll_GuardedAndAtomic() {
	ctx := context.Background()
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewIANARegistrarRepository(tx)
	count := func() int {
		n, err := repo.Count(ctx)
		require.NoError(s.T(), err)
		return n
	}
	require.NoError(s.T(), tx.Exec("DELETE FROM iana_registrars").Error)

	require.ErrorIs(s.T(), repo.UpdateAll(ctx, nil, false), entities.ErrReferenceShrunk, "an empty first load is refused")
	require.NoError(s.T(), repo.UpdateAll(ctx, ianaRars(2500), false), "a first load is accepted, in batches")
	require.Equal(s.T(), 2500, count())

	require.ErrorIs(s.T(), repo.UpdateAll(ctx, ianaRars(1000), false), entities.ErrReferenceShrunk)
	require.Equal(s.T(), 2500, count(), "a refused list changes nothing")
	require.ErrorIs(s.T(), repo.UpdateAll(ctx, nil, true), entities.ErrReferenceShrunk, "an empty list is refused even when forced")
	require.Equal(s.T(), 2500, count())

	twice := append(ianaRars(2500), ianaRars(1)...)
	require.Error(s.T(), repo.UpdateAll(ctx, twice, false), "an ID listed twice fails the insert")
	require.Equal(s.T(), 2500, count(), "a failed insert leaves the stored list as it was")

	require.NoError(s.T(), repo.UpdateAll(ctx, ianaRars(2400), false), "a few entries fewer is a normal change")
	require.Equal(s.T(), 2400, count())
	require.NoError(s.T(), repo.UpdateAll(ctx, ianaRars(1000), true), "a forced replace takes a much shorter list")
	require.Equal(s.T(), 1000, count())
}

func (s *Spec5Suite) TestUpdateAll_GuardedAndAtomic() {
	ctx := context.Background()
	tx := s.db.Begin()
	defer tx.Rollback()
	repo := NewSpec5Repository(tx)
	count := func() int {
		var n int64
		require.NoError(s.T(), tx.Model(&Spec5Label{}).Count(&n).Error)
		return int(n)
	}
	require.NoError(s.T(), tx.Exec("DELETE FROM spec5_labels").Error)

	require.ErrorIs(s.T(), repo.UpdateAll(ctx, nil, false), entities.ErrReferenceShrunk, "an empty first load is refused")
	require.NoError(s.T(), repo.UpdateAll(ctx, spec5Labels(2500), false), "a first load is accepted, in batches")
	require.Equal(s.T(), 2500, count())

	require.ErrorIs(s.T(), repo.UpdateAll(ctx, spec5Labels(400), false), entities.ErrReferenceShrunk)
	require.Equal(s.T(), 2500, count(), "a refused list leaves every label reserved")

	twice := append(spec5Labels(2500), spec5Labels(1)...)
	require.Error(s.T(), repo.UpdateAll(ctx, twice, false), "a label listed twice fails the insert")
	require.Equal(s.T(), 2500, count(), "a failed insert leaves the stored labels as they were")

	require.NoError(s.T(), repo.UpdateAll(ctx, spec5Labels(400), true), "a forced replace takes a much shorter list")
	require.Equal(s.T(), 400, count())
	labels, _, err := repo.List(ctx, queries.ListItemsQuery{PageSize: 5})
	require.NoError(s.T(), err)
	require.Len(s.T(), labels, 5)
}
