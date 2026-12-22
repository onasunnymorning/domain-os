package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func historyApp(t *testing.T, id, name, status string) entities.GTLDApplication {
	t.Helper()
	a, err := entities.NewGTLDApplication(entities.GTLDApplication{ApplicationID: id, Name: name, Applicant: "Glass Emotion, LLC", Type: "New gTLD", Status: status, ProcessingStage: "String Evaluation Processing"})
	require.NoError(t, err)
	return *a
}

func historyUpload(t *testing.T, at time.Time, apps ...entities.GTLDApplication) *entities.GTLDApplicationSet {
	t.Helper()
	set, err := entities.NewGTLDApplicationSet(apps, 0, nil, "applications.csv", at)
	require.NoError(t, err)
	return set
}

// clearGTLDApplicationHistory empties the applications, their observations
// and their header.
func clearGTLDApplicationHistory(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec("DELETE FROM reference_gtld_application_observations").Error)
	require.NoError(t, db.Exec("DELETE FROM reference_gtld_applications").Error)
	require.NoError(t, db.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceICANNGTLDApplications).Error)
}

// TestReferenceRepository_GTLDApplicationObservations is ticket T5's
// acceptance for applications: what an upload said stays readable after
// the next one replaced it.
func TestReferenceRepository_GTLDApplicationObservations(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	clearGTLDApplicationHistory(t, tx)
	ctx := context.Background()
	repo := NewReferenceRepository(tx)

	t1 := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	t2, t3, t4, t5 := t1.Add(24*time.Hour), t1.Add(48*time.Hour), t1.Add(72*time.Hour), t1.Add(96*time.Hour)
	const accounting, gym = "GEL2647T-T42189", "GYM2600T-T1"
	observations := func(id string) []entities.GTLDApplicationObservation {
		o, err := repo.ListGTLDApplicationObservations(ctx, id)
		require.NoError(t, err)
		return o
	}
	rows := func() int {
		var n int64
		require.NoError(t, tx.Model(&ReferenceGTLDApplicationObservationRecord{}).Count(&n).Error)
		return int(n)
	}
	type seen struct {
		status      string
		first, last time.Time
	}
	states := func(id string) []seen {
		out := []seen{}
		for _, o := range observations(id) {
			out = append(out, seen{o.Status, o.ObservedAt, o.LastObservedAt})
		}
		return out
	}

	none := observations(accounting)
	assert.NotNil(t, none)
	assert.Empty(t, none, "an ID no upload listed has no observations")

	t.Run("a status change between two uploads leaves both states, in order, with their times", func(t *testing.T) {
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t1, historyApp(t, accounting, "accounting", "Active"), historyApp(t, gym, "gym", "Active"))))
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t2, historyApp(t, accounting, "accounting", "Withdrawn"), historyApp(t, gym, "gym", "Active"))))

		assert.Equal(t, []seen{{"Active", t1, t1}, {"Withdrawn", t2, t2}}, states(accounting))
		assert.Equal(t, []seen{{"Active", t1, t2}}, states(gym), "an application that did not change has one observation, seen twice")

		first := observations(accounting)[0]
		assert.Equal(t, entities.GTLDApplicationState{Name: "accounting", Applicant: "Glass Emotion, LLC", Type: "New gTLD", Status: "Active", ProcessingStage: "String Evaluation Processing"}, first.GTLDApplicationState,
			"an observation holds the fields Explore shows")

		current, err := repo.ListGTLDApplications(ctx, "accounting")
		require.NoError(t, err)
		require.Len(t, current, 1)
		assert.Equal(t, "Withdrawn", current[0].Status, "the current table is the latest upload, as before")
	})

	t.Run("an identical upload adds no observation", func(t *testing.T) {
		before := rows()
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t3, historyApp(t, accounting, "accounting", "Withdrawn"), historyApp(t, gym, "gym", "Active"))))
		assert.Equal(t, before, rows())
		assert.Equal(t, []seen{{"Active", t1, t1}, {"Withdrawn", t2, t3}}, states(accounting), "the earlier state is untouched, the present one was seen again")
		assert.Equal(t, []seen{{"Active", t1, t3}}, states(gym))
	})

	t.Run("an application a later upload does not list keeps its history", func(t *testing.T) {
		before := rows()
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t4, historyApp(t, accounting, "accounting", "Withdrawn"))))
		gone, err := repo.ListGTLDApplications(ctx, "gym")
		require.NoError(t, err)
		assert.Empty(t, gone, "it left the current table")
		assert.Equal(t, before, rows())
		assert.Equal(t, []seen{{"Active", t1, t3}}, states(gym), "and its observation ends at the last upload that listed it")

		require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t5, historyApp(t, accounting, "accounting", "Withdrawn"), historyApp(t, gym, "gym", "Active"))))
		assert.Equal(t, []seen{{"Active", t1, t3}, {"Active", t5, t5}}, states(gym), "back in the same state, it is a new observation: the upload without it is not papered over")
	})

	t.Run("an upload older than the stored one is refused and changes nothing", func(t *testing.T) {
		before := rows()
		err := repo.ReplaceGTLDApplications(ctx, historyUpload(t, t4, historyApp(t, accounting, "accounting", "Active")))
		require.ErrorIs(t, err, entities.ErrReferenceStale)
		assert.Equal(t, before, rows())
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDApplications)
		require.NoError(t, err)
		assert.True(t, status.GeneratedAt.Equal(t5))
		assert.Equal(t, 2, status.Entries)
	})

	t.Run("an upload at the instant of the stored one corrects it", func(t *testing.T) {
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t5, historyApp(t, accounting, "accounting", "Withdrawn"), historyApp(t, gym, "gym", "Deactivated"))))
		assert.Equal(t, []seen{{"Active", t1, t3}, {"Deactivated", t5, t5}}, states(gym))
	})
}

// Applications uploaded before observations were kept are not lost by the
// first upload after: their stored state is recorded at its upload time.
func TestReferenceRepository_GTLDApplicationObservations_SeedsTheStoredSet(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	clearGTLDApplicationHistory(t, tx)
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	t1 := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)

	// As a release before this one left it: applications and a header.
	stored := []ReferenceGTLDApplicationRecord{
		toReferenceGTLDApplicationRecord(historyApp(t, "A-1", "accounting", "Active")),
		toReferenceGTLDApplicationRecord(historyApp(t, "B-1", "gym", "Active")),
	}
	require.NoError(t, tx.Create(&stored).Error)
	require.NoError(t, tx.Create(&ReferenceSetRecord{Source: entities.ReferenceSourceICANNGTLDApplications, GeneratedAt: t1, FetchedAt: t1, URL: "upload:old.csv", Entries: 2}).Error)

	require.NoError(t, repo.ReplaceGTLDApplications(ctx, historyUpload(t, t2, historyApp(t, "A-1", "accounting", "Withdrawn"), historyApp(t, "B-1", "gym", "Active"))))

	a, err := repo.ListGTLDApplicationObservations(ctx, "A-1")
	require.NoError(t, err)
	require.Len(t, a, 2)
	assert.Equal(t, "Active", a[0].Status)
	assert.True(t, a[0].ObservedAt.Equal(t1) && a[0].LastObservedAt.Equal(t1))
	assert.Equal(t, "Withdrawn", a[1].Status)
	assert.True(t, a[1].ObservedAt.Equal(t2))

	b, err := repo.ListGTLDApplicationObservations(ctx, "B-1")
	require.NoError(t, err)
	require.Len(t, b, 1)
	assert.True(t, b[0].ObservedAt.Equal(t1) && b[0].LastObservedAt.Equal(t2))
}

// Two uploads at once take the source's lock in turn: whatever order they
// land in, every application's observations are a sequence of periods that
// do not overlap, and the last one is the stored state.
func TestReferenceRepository_GTLDApplicationObservations_Concurrent(t *testing.T) {
	db := getTestDB()
	clearGTLDApplicationHistory(t, db)
	t.Cleanup(func() { clearGTLDApplicationHistory(t, db) })
	ctx := context.Background()
	repo := NewReferenceRepository(db)

	const uploads, applications = 8, 40
	base := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	statuses := []string{"Active", "Withdrawn", "Deactivated"}
	sets := make([]*entities.GTLDApplicationSet, uploads)
	for u := range sets {
		apps := make([]entities.GTLDApplication, 0, applications)
		for a := 0; a < applications; a++ {
			if (a+u)%7 == 0 {
				continue // not listed by this upload
			}
			apps = append(apps, historyApp(t, fmt.Sprintf("CONC-%03d", a), "gym", statuses[(a*u)%len(statuses)]))
		}
		sets[u] = historyUpload(t, base.Add(time.Duration(historyOrder[u])*time.Minute), apps...)
	}

	errs := make([]error, uploads)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for u := range sets {
		wg.Add(1)
		go func(u int) {
			defer wg.Done()
			<-start
			errs[u] = repo.ReplaceGTLDApplications(ctx, sets[u])
		}(u)
	}
	close(start)
	wg.Wait()

	accepted, landed := map[time.Time]bool{}, map[string]bool{}
	for u, err := range errs {
		if err == nil {
			accepted[sets[u].UploadedAt] = true
			for _, a := range sets[u].Applications {
				landed[a.ApplicationID] = true
			}
			continue
		}
		require.ErrorIs(t, err, entities.ErrReferenceStale, "an upload either lands or is refused as older than the stored one")
	}
	t.Logf("%d of %d uploads landed", len(accepted), uploads)
	require.NoError(t, errs[historyLatest], "the latest upload always lands")

	status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDApplications)
	require.NoError(t, err)
	last := sets[historyLatest]
	require.True(t, status.GeneratedAt.Equal(last.UploadedAt), "the stored set is the latest upload")

	current := map[string]entities.GTLDApplication{}
	for _, a := range last.Applications {
		current[a.ApplicationID] = a
	}
	for a := 0; a < applications; a++ {
		id := fmt.Sprintf("CONC-%03d", a)
		observations, err := repo.ListGTLDApplicationObservations(ctx, id)
		require.NoError(t, err)
		if !landed[id] {
			assert.Empty(t, observations, "%s: no upload that landed listed it", id)
			continue
		}
		require.NotEmpty(t, observations, id)
		for i, o := range observations {
			assert.True(t, accepted[o.ObservedAt] && accepted[o.LastObservedAt], "%s: observed only at uploads that landed", id)
			assert.False(t, o.LastObservedAt.Before(o.ObservedAt), id)
			if i > 0 {
				assert.True(t, observations[i-1].LastObservedAt.Before(o.ObservedAt), "%s: periods do not overlap", id)
			}
		}
		final := observations[len(observations)-1]
		if stored, listed := current[id]; listed {
			assert.Equal(t, stored.ObservedState(), final.GTLDApplicationState, "%s: the last observation is the stored state", id)
			assert.True(t, final.LastObservedAt.Equal(last.UploadedAt), id)
		} else {
			assert.True(t, final.LastObservedAt.Before(last.UploadedAt), "%s: not in the stored set, last observed before it", id)
		}
	}
}

// historyOrder is the minute each of eight concurrent writers stamps its
// list with. It is not the order they start in, so the writer that takes
// the lock first is not always the latest, and several land.
var historyOrder = [8]int{3, 0, 5, 1, 7, 2, 6, 4}

// historyLatest is the writer with the latest stamp.
const historyLatest = 4

func historyRar(id int, name string, status entities.IANARegistrarStatus) *entities.IANARegistrar {
	return &entities.IANARegistrar{GurID: id, Name: name, Status: status, RdapURL: "https://rdap.example/"}
}

func historyList(at time.Time, rars ...*entities.IANARegistrar) *entities.IANARegistrarSet {
	return &entities.IANARegistrarSet{Registrars: rars, GeneratedAt: at.Add(-time.Hour), FetchedAt: at, URL: "https://www.iana.org/registrar-ids.xml"}
}

// TestReferenceRepository_IANARegistrarNames is ticket T5's acceptance for
// registrars: a name IANA's list had stays readable after a refresh
// changed it.
func TestReferenceRepository_IANARegistrarNames(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	require.NoError(t, tx.Exec("DELETE FROM iana_registrar_names").Error)
	require.NoError(t, tx.Exec("DELETE FROM iana_registrars").Error)
	require.NoError(t, tx.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceIANARegistrars).Error)
	ctx := context.Background()
	refs := NewReferenceRepository(tx)
	directory := NewIANARegistrarRepository(tx)

	t1 := time.Date(2026, 7, 10, 3, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 8, 15, 3, 0, 0, 0, time.UTC)
	t3, t4, t5, t6 := t2.Add(24*time.Hour), t2.Add(48*time.Hour), t2.Add(72*time.Hour), t2.Add(96*time.Hour)
	const reserved, godaddy, dynadot = 1, 146, 472
	type seen struct {
		name        string
		status      entities.IANARegistrarStatus
		first, last time.Time
	}
	names := func(ids ...int) []seen {
		periods, err := directory.ListNames(ctx, ids)
		require.NoError(t, err)
		out := []seen{}
		for _, p := range periods {
			out = append(out, seen{p.Name, p.Status, p.FirstSeen, p.LastSeen})
		}
		return out
	}
	rows := func() int {
		var n int64
		require.NoError(t, tx.Model(&IANARegistrarNameRecord{}).Count(&n).Error)
		return int(n)
	}
	const accredited, terminated, isReserved = entities.IANARegistrarStatusAccredited, entities.IANARegistrarStatusTerminated, entities.IANARegistrarStatusReserved

	none, err := directory.ListNames(ctx, []int{dynadot})
	require.NoError(t, err)
	assert.NotNil(t, none)
	assert.Empty(t, none)

	t.Run("a registrar renamed between two refreshes shows both names with their dates", func(t *testing.T) {
		require.NoError(t, refs.ReplaceIANARegistrars(ctx, historyList(t1,
			historyRar(reserved, "Reserved", isReserved), historyRar(godaddy, "GoDaddy.com, LLC", accredited), historyRar(dynadot, "Dynadot, LLC", accredited)), false))
		require.NoError(t, refs.ReplaceIANARegistrars(ctx, historyList(t2,
			historyRar(reserved, "Reserved", isReserved), historyRar(godaddy, "GoDaddy.com, LLC", accredited), historyRar(dynadot, "Dynadot Inc", accredited)), false))

		assert.Equal(t, []seen{{"Dynadot, LLC", accredited, t1, t1}, {"Dynadot Inc", accredited, t2, t2}}, names(dynadot))
		assert.Equal(t, []seen{{"GoDaddy.com, LLC", accredited, t1, t2}}, names(godaddy))
		assert.Equal(t, []seen{{"Reserved", isReserved, t1, t2}}, names(reserved), "a Reserved entry has its history like any other")

		periods, err := directory.ListNames(ctx, []int{dynadot})
		require.NoError(t, err)
		july, err := entities.NewReportMonth(2026, time.July)
		require.NoError(t, err)
		then, wasSeen, ok := entities.IANARegistrarNameIn(periods, july)
		require.True(t, ok)
		assert.Equal(t, "Dynadot, LLC", then.Name, "a report row from 2026-07 is shown under the name the registrar had then")
		assert.False(t, wasSeen, "no refresh ran between 10 July and 15 August, so the month's end is between two sightings")
		_, wasSeen, _ = entities.IANARegistrarNameAt(periods, t1)
		assert.True(t, wasSeen)

		now, err := directory.GetByGurID(ctx, dynadot)
		require.NoError(t, err)
		assert.Equal(t, "Dynadot Inc", now.Name, "the directory is the latest list, as before")
	})

	t.Run("an unchanged refresh adds nothing", func(t *testing.T) {
		before := rows()
		require.NoError(t, refs.ReplaceIANARegistrars(ctx, historyList(t3,
			historyRar(reserved, "Reserved", isReserved), historyRar(godaddy, "GoDaddy.com, LLC", accredited), historyRar(dynadot, "Dynadot Inc", accredited)), false))
		assert.Equal(t, before, rows())
		assert.Equal(t, []seen{{"Dynadot, LLC", accredited, t1, t1}, {"Dynadot Inc", accredited, t2, t3}}, names(dynadot))
	})

	t.Run("a fetch that found the list unchanged counts as a sighting, and a status change and a Reserved rename are kept", func(t *testing.T) {
		require.NoError(t, refs.MarkFetched(ctx, entities.ReferenceSourceIANARegistrars, t4))
		require.NoError(t, refs.ReplaceIANARegistrars(ctx, historyList(t5,
			historyRar(reserved, "Reserved by IANA", isReserved), historyRar(godaddy, "GoDaddy.com, LLC", terminated), historyRar(dynadot, "Dynadot Inc", accredited)), false))

		assert.Equal(t, []seen{{"GoDaddy.com, LLC", accredited, t1, t4}, {"GoDaddy.com, LLC", terminated, t5, t5}}, names(godaddy),
			"the old status was last seen at the fetch that found nothing new, not at the replace before it")
		assert.Equal(t, []seen{{"Reserved", isReserved, t1, t4}, {"Reserved by IANA", isReserved, t5, t5}}, names(reserved))
		assert.Equal(t, []seen{{"Dynadot, LLC", accredited, t1, t1}, {"Dynadot Inc", accredited, t2, t5}}, names(dynadot))
	})

	t.Run("an entry that leaves the list keeps its names", func(t *testing.T) {
		before := rows()
		require.NoError(t, refs.ReplaceIANARegistrars(ctx, historyList(t6,
			historyRar(reserved, "Reserved by IANA", isReserved), historyRar(godaddy, "GoDaddy.com, LLC", terminated)), true))
		_, err := directory.GetByGurID(ctx, dynadot)
		require.ErrorIs(t, err, entities.ErrDirectoryRegistrarNotFound)
		assert.Equal(t, before, rows())
		assert.Equal(t, []seen{{"Dynadot, LLC", accredited, t1, t1}, {"Dynadot Inc", accredited, t2, t5}}, names(dynadot))

		both := names(godaddy, reserved, dynadot)
		require.Len(t, both, 6)
		assert.Equal(t, "Reserved", both[0].name, "several IDs come back by ID, then oldest first")
		assert.Equal(t, "Dynadot Inc", both[5].name)
	})

	t.Run("a list fetched before the stored one is refused and changes nothing", func(t *testing.T) {
		before := rows()
		err := refs.ReplaceIANARegistrars(ctx, historyList(t5, historyRar(reserved, "Reserved", isReserved), historyRar(godaddy, "Go Daddy", accredited)), false)
		require.ErrorIs(t, err, entities.ErrReferenceStale)
		assert.Equal(t, before, rows())
		still, err := directory.GetByGurID(ctx, godaddy)
		require.NoError(t, err)
		assert.Equal(t, "GoDaddy.com, LLC", still.Name)
	})
}

// A directory loaded before names were kept is not lost by the first
// refresh after: its entries are recorded at the stored list's fetch time.
func TestReferenceRepository_IANARegistrarNames_SeedsTheStoredDirectory(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	require.NoError(t, tx.Exec("DELETE FROM iana_registrar_names").Error)
	require.NoError(t, tx.Exec("DELETE FROM iana_registrars").Error)
	require.NoError(t, tx.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceIANARegistrars).Error)
	ctx := context.Background()
	t1 := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)

	require.NoError(t, tx.Create(&[]IANARegistrar{{GurID: 472, Name: "Dynadot, LLC", Status: "Accredited"}, {GurID: 1, Name: "Reserved", Status: "Reserved"}}).Error)
	require.NoError(t, tx.Create(&ReferenceSetRecord{Source: entities.ReferenceSourceIANARegistrars, GeneratedAt: t1.Add(-time.Hour), FetchedAt: t1, URL: "test", Entries: 2}).Error)

	require.NoError(t, NewReferenceRepository(tx).ReplaceIANARegistrars(ctx, historyList(t2,
		historyRar(472, "Dynadot Inc", entities.IANARegistrarStatusAccredited), historyRar(1, "Reserved", entities.IANARegistrarStatusReserved)), false))

	periods, err := NewIANARegistrarRepository(tx).ListNames(ctx, []int{1, 472})
	require.NoError(t, err)
	require.Len(t, periods, 3)
	assert.Equal(t, "Reserved", periods[0].Name)
	assert.True(t, periods[0].FirstSeen.Equal(t1) && periods[0].LastSeen.Equal(t2))
	assert.Equal(t, "Dynadot, LLC", periods[1].Name)
	assert.True(t, periods[1].FirstSeen.Equal(t1) && periods[1].LastSeen.Equal(t1))
	assert.Equal(t, "Dynadot Inc", periods[2].Name)
	assert.True(t, periods[2].FirstSeen.Equal(t2))
}

// Two refreshes at once take the source's lock in turn: every ID's names
// are periods that do not overlap, and the last one is the directory's.
func TestReferenceRepository_IANARegistrarNames_Concurrent(t *testing.T) {
	db := getTestDB()
	ctx := context.Background()
	const source = entities.ReferenceSourceIANARegistrars
	const firstID, registrars, refreshes = 9100000, 40, 8

	// The directory is one table for the whole database: put back what was
	// there, and take out what this test wrote.
	var directoryBefore []IANARegistrar
	require.NoError(t, db.Find(&directoryBefore).Error)
	var headerBefore []ReferenceSetRecord
	require.NoError(t, db.Where("source = ?", source).Find(&headerBefore).Error)
	var namesBefore []IANARegistrarNameRecord
	require.NoError(t, db.Find(&namesBefore).Error)
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DELETE FROM iana_registrar_names").Error)
		require.NoError(t, db.Exec("DELETE FROM iana_registrars").Error)
		require.NoError(t, db.Exec("DELETE FROM reference_sets WHERE source = ?", source).Error)
		if len(namesBefore) > 0 {
			require.NoError(t, db.CreateInBatches(&namesBefore, referenceBatch).Error)
		}
		if len(directoryBefore) > 0 {
			require.NoError(t, db.CreateInBatches(&directoryBefore, referenceBatch).Error)
		}
		if len(headerBefore) > 0 {
			require.NoError(t, db.Create(&headerBefore).Error)
		}
	})
	require.NoError(t, db.Exec("DELETE FROM iana_registrar_names").Error)
	require.NoError(t, db.Exec("DELETE FROM iana_registrars").Error)
	require.NoError(t, db.Exec("DELETE FROM reference_sets WHERE source = ?", source).Error)

	base := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	sets := make([]*entities.IANARegistrarSet, refreshes)
	for r := range sets {
		rars := make([]*entities.IANARegistrar, 0, registrars)
		for i := 0; i < registrars; i++ {
			if (i+r)%9 == 0 {
				continue // not in this list
			}
			rars = append(rars, historyRar(firstID+i, fmt.Sprintf("Registrar %d, name %d", i, (i*r)%3), entities.IANARegistrarStatusAccredited))
		}
		sets[r] = historyList(base.Add(time.Duration(historyOrder[r])*time.Minute), rars...)
	}

	refs := NewReferenceRepository(db)
	errs := make([]error, refreshes)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for r := range sets {
		wg.Add(1)
		go func(r int) {
			defer wg.Done()
			<-start
			errs[r] = refs.ReplaceIANARegistrars(ctx, sets[r], true)
		}(r)
	}
	close(start)
	wg.Wait()

	accepted, landed := map[time.Time]bool{}, map[int]bool{}
	for r, err := range errs {
		if err == nil {
			accepted[sets[r].FetchedAt] = true
			for _, rar := range sets[r].Registrars {
				landed[rar.GurID] = true
			}
			continue
		}
		require.True(t, errors.Is(err, entities.ErrReferenceStale), "a refresh either lands or is refused as older than the stored one: %v", err)
	}
	last := sets[historyLatest]
	t.Logf("%d of %d refreshes landed", len(accepted), refreshes)
	require.NoError(t, errs[historyLatest], "the latest refresh always lands")

	current := map[int]*entities.IANARegistrar{}
	for _, r := range last.Registrars {
		current[r.GurID] = r
	}
	directory := NewIANARegistrarRepository(db)
	count, err := directory.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, len(last.Registrars), count, "the directory is the latest list")

	for i := 0; i < registrars; i++ {
		id := firstID + i
		periods, err := directory.ListNames(ctx, []int{id})
		require.NoError(t, err)
		if !landed[id] {
			assert.Empty(t, periods, "%d: no refresh that landed listed it", id)
			continue
		}
		require.NotEmpty(t, periods, "%d", id)
		for p, period := range periods {
			assert.True(t, accepted[period.FirstSeen] && accepted[period.LastSeen], "%d: seen only at refreshes that landed", id)
			assert.False(t, period.LastSeen.Before(period.FirstSeen), "%d", id)
			if p > 0 {
				assert.True(t, periods[p-1].LastSeen.Before(period.FirstSeen), "%d: periods do not overlap", id)
			}
		}
		final := periods[len(periods)-1]
		if listed, ok := current[id]; ok {
			assert.Equal(t, listed.Name, final.Name, "%d: the last name is the directory's", id)
			assert.True(t, final.LastSeen.Equal(last.FetchedAt), "%d", id)
		} else {
			assert.True(t, final.LastSeen.Before(last.FetchedAt), "%d: not in the directory, last seen before it", id)
		}
	}
}
