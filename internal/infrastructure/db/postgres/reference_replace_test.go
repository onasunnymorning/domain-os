package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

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

	require.ErrorIs(s.T(), replaceIANARars(tx, nil, false), entities.ErrReferenceShrunk, "an empty first load is refused")
	require.NoError(s.T(), replaceIANARars(tx, ianaRars(2500), false), "a first load is accepted, in batches")
	require.Equal(s.T(), 2500, count())

	require.ErrorIs(s.T(), replaceIANARars(tx, ianaRars(1000), false), entities.ErrReferenceShrunk)
	require.Equal(s.T(), 2500, count(), "a refused list changes nothing")
	require.ErrorIs(s.T(), replaceIANARars(tx, nil, true), entities.ErrReferenceShrunk, "an empty list is refused even when forced")
	require.Equal(s.T(), 2500, count())

	twice := append(ianaRars(2500), ianaRars(1)...)
	require.Error(s.T(), replaceIANARars(tx, twice, false), "an ID listed twice fails the insert")
	require.Equal(s.T(), 2500, count(), "a failed insert leaves the stored list as it was")

	require.NoError(s.T(), replaceIANARars(tx, ianaRars(2400), false), "a few entries fewer is a normal change")
	require.Equal(s.T(), 2400, count())
	require.NoError(s.T(), replaceIANARars(tx, ianaRars(1000), true), "a forced replace takes a much shorter list")
	require.Equal(s.T(), 1000, count())
}

// The list's freshness is written with the list and with nothing else: a
// refused or failed replace leaves the header as it was, and a list fetched
// again is stored again, since IANA dates its file by the day.
func (s *IANARarSuite) TestReplace_RecordsFreshness() {
	ctx := context.Background()
	tx := s.db.Begin()
	defer tx.Rollback()
	refs := NewReferenceRepository(tx)
	require.NoError(s.T(), tx.Exec("DELETE FROM iana_registrars").Error)
	require.NoError(s.T(), tx.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceIANARegistrars).Error)
	status := func() *entities.ReferenceSetStatus {
		st, err := refs.SourceStatus(ctx, entities.ReferenceSourceIANARegistrars)
		require.NoError(s.T(), err)
		return st
	}
	require.Nil(s.T(), status(), "never fetched")

	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	fetched := day.Add(26 * time.Hour)
	set := &entities.IANARegistrarSet{Registrars: ianaRars(2000), GeneratedAt: day, FetchedAt: fetched, URL: "https://www.iana.org/registrar-ids.xml", Rejected: 1}
	require.NoError(s.T(), refs.ReplaceIANARegistrars(ctx, set, false))
	st := status()
	require.NotNil(s.T(), st)
	require.Equal(s.T(), 2000, st.Entries)
	require.Equal(s.T(), 1, st.Rejected)
	require.True(s.T(), st.GeneratedAt.Equal(day))
	require.True(s.T(), st.FetchedAt.Equal(fetched))
	require.Equal(s.T(), "https://www.iana.org/registrar-ids.xml", st.URL)

	short := &entities.IANARegistrarSet{Registrars: ianaRars(10), GeneratedAt: day.Add(48 * time.Hour), FetchedAt: fetched.Add(48 * time.Hour), URL: set.URL}
	require.ErrorIs(s.T(), refs.ReplaceIANARegistrars(ctx, short, false), entities.ErrReferenceShrunk)
	st = status()
	require.Equal(s.T(), 2000, st.Entries, "a refused list leaves the header as it was")
	require.True(s.T(), st.FetchedAt.Equal(fetched))

	// The same day's file with one registrar changed is the latest word.
	again := &entities.IANARegistrarSet{Registrars: ianaRars(2001), GeneratedAt: day, FetchedAt: fetched.Add(time.Hour), URL: set.URL}
	require.NoError(s.T(), refs.ReplaceIANARegistrars(ctx, again, false))
	st = status()
	require.Equal(s.T(), 2001, st.Entries)
	require.True(s.T(), st.FetchedAt.Equal(fetched.Add(time.Hour)))

	labels := &entities.Spec5LabelSet{Labels: spec5Labels(300), GeneratedAt: day, FetchedAt: fetched, URL: "https://www.icann.org/ReservedNames.xml"}
	require.NoError(s.T(), tx.Exec("DELETE FROM spec5_labels").Error)
	require.NoError(s.T(), refs.ReplaceSpec5Labels(ctx, labels, false))
	spec5, err := refs.SourceStatus(ctx, entities.ReferenceSourceICANNSpec5)
	require.NoError(s.T(), err)
	require.Equal(s.T(), 300, spec5.Entries)
	all, err := refs.Status(ctx)
	require.NoError(s.T(), err)
	sources := map[string]bool{}
	for _, one := range all {
		sources[one.Source] = true
	}
	require.True(s.T(), sources[entities.ReferenceSourceIANARegistrars] && sources[entities.ReferenceSourceICANNSpec5])
}

// replaceIANARars and replaceSpec5 store a list as a refresh does.
func replaceIANARars(db *gorm.DB, rars []*entities.IANARegistrar, allowShrink bool) error {
	now := time.Now().UTC()
	return NewReferenceRepository(db).ReplaceIANARegistrars(context.Background(),
		&entities.IANARegistrarSet{Registrars: rars, GeneratedAt: now, FetchedAt: now, URL: "test"}, allowShrink)
}

func replaceSpec5(db *gorm.DB, labels []*entities.Spec5Label, allowShrink bool) error {
	now := time.Now().UTC()
	return NewReferenceRepository(db).ReplaceSpec5Labels(context.Background(),
		&entities.Spec5LabelSet{Labels: labels, GeneratedAt: now, FetchedAt: now, URL: "test"}, allowShrink)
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

	require.ErrorIs(s.T(), replaceSpec5(tx, nil, false), entities.ErrReferenceShrunk, "an empty first load is refused")
	require.NoError(s.T(), replaceSpec5(tx, spec5Labels(2500), false), "a first load is accepted, in batches")
	require.Equal(s.T(), 2500, count())

	require.ErrorIs(s.T(), replaceSpec5(tx, spec5Labels(400), false), entities.ErrReferenceShrunk)
	require.Equal(s.T(), 2500, count(), "a refused list leaves every label reserved")

	twice := append(spec5Labels(2500), spec5Labels(1)...)
	require.Error(s.T(), replaceSpec5(tx, twice, false), "a label listed twice fails the insert")
	require.Equal(s.T(), 2500, count(), "a failed insert leaves the stored labels as they were")

	require.NoError(s.T(), replaceSpec5(tx, spec5Labels(400), true), "a forced replace takes a much shorter list")
	require.Equal(s.T(), 400, count())
	labels, _, err := repo.List(ctx, queries.ListItemsQuery{PageSize: 5})
	require.NoError(s.T(), err)
	require.Len(s.T(), labels, 5)
}
