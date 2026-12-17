package postgres

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestTrademarkRecordRepository runs the repository against the migrated
// test database, inside a transaction that is rolled back.
func TestTrademarkRecordRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewTrademarkRecordRepository(tx, "TEST")
	now := time.Now().UTC().Truncate(time.Microsecond)
	base := time.Now().UnixNano() % 1e9 * 10 // ROIDs unique to this run
	roid := func(n int64, kind string) entities.RoidType {
		id, err := entities.NewRoidType(base+n, kind, "TEST")
		require.NoError(t, err)
		return id
	}
	sunrise := &entities.Phase{Name: "sunrise", Type: entities.PhaseTypeLaunch}
	mark := &entities.SignedMark{ID: "0000001761376042759136-65535", NotBefore: now.AddDate(0, -1, 0), NotAfter: now.AddDate(1, 0, 0)}
	notice := entities.ClaimsNotice{ID: "a1b2c3d40000000000000001", NotAfter: now.Add(24 * time.Hour), AcceptedAt: now.Add(-time.Hour)}

	t.Run("a sunrise application, allocated and reported", func(t *testing.T) {
		r, err := entities.NewSunriseTrademarkRecord(mark, "brand.tmrtest", "rar-one", sunrise, now)
		require.NoError(t, err)
		require.NoError(t, r.ForApplication(roid(1, entities.RoidTypeApplication)))
		stored, err := repo.CreateTrademarkRecord(ctx, r)
		require.NoError(t, err)
		assert.NotZero(t, stored.ID)
		r.ID = stored.ID
		assert.Equal(t, r, stored, "the record reads back as written, the evidence and the times in UTC")

		got, err := repo.GetTrademarkRecordByApplication(ctx, r.ApplicationID)
		require.NoError(t, err)
		assert.Equal(t, stored, got)
		_, err = repo.GetTrademarkRecordByDomain(ctx, roid(2, entities.RoidTypeDomain))
		assert.ErrorIs(t, err, entities.ErrTrademarkRecordNotFound)

		// The whole identifier is asked for: the same number as another
		// kind of object, of another repository or on its own finds nothing.
		n, err := r.ApplicationID.Int64()
		require.NoError(t, err)
		asDomain, err := entities.NewRoidType(n, entities.RoidTypeDomain, "TEST")
		require.NoError(t, err)
		elsewhere, err := entities.NewRoidType(n, entities.RoidTypeApplication, "OTHER")
		require.NoError(t, err)
		for _, id := range []entities.RoidType{asDomain, elsewhere, entities.RoidType(strconv.FormatInt(n, 10)), ""} {
			_, err = repo.GetTrademarkRecordByApplication(ctx, id)
			assert.ErrorIs(t, err, entities.ErrTrademarkRecordNotFound, string(id))
		}
		_, err = repo.GetTrademarkRecordByDomain(ctx, r.ApplicationID)
		assert.ErrorIs(t, err, entities.ErrTrademarkRecordNotFound, "an application's ID is not a domain's ROID")

		// A second record for the application is refused.
		again, err := entities.NewSunriseTrademarkRecord(mark, "brand.tmrtest", "rar-one", sunrise, now)
		require.NoError(t, err)
		require.NoError(t, again.ForApplication(r.ApplicationID))
		require.NoError(t, tx.SavePoint("dup").Error)
		_, err = repo.CreateTrademarkRecord(ctx, again)
		assert.ErrorIs(t, err, entities.ErrTrademarkRecordExists)
		require.NoError(t, tx.RollbackTo("dup").Error)

		// Waiting on an allocation, it is not something to report.
		pending, err := repo.ListTrademarkRecordsToReport(ctx, 10, stored.ID-1)
		require.NoError(t, err)
		assert.Empty(t, pending)

		require.NoError(t, got.Registered(roid(2, entities.RoidTypeDomain), now.Add(time.Minute)))
		updated, err := repo.UpdateTrademarkRecord(ctx, got)
		require.NoError(t, err)
		assert.Equal(t, got, updated)
		byDomain, err := repo.GetTrademarkRecordByDomain(ctx, got.DomainRoID)
		require.NoError(t, err)
		assert.Equal(t, got, byDomain)
		assert.Equal(t, entities.TrademarkReportingPending, byDomain.Reporting)

		pending, err = repo.ListTrademarkRecordsToReport(ctx, 10, stored.ID-1)
		require.NoError(t, err)
		require.Len(t, pending, 1)
		assert.Equal(t, byDomain, pending[0])

		require.NoError(t, byDomain.Reported(now.Add(time.Hour)))
		_, err = repo.UpdateTrademarkRecord(ctx, byDomain)
		require.NoError(t, err)
		pending, err = repo.ListTrademarkRecordsToReport(ctx, 10, stored.ID-1)
		require.NoError(t, err)
		assert.Empty(t, pending)
	})

	t.Run("a claims registration in GA, and the order of what is to report", func(t *testing.T) {
		var ids []int64
		for i, name := range []string{"one.tmrtest", "two.tmrtest", "three.tmrtest"} {
			r, err := entities.NewClaimsTrademarkRecord(notice, name, "rar-two", nil, now)
			require.NoError(t, err)
			require.NoError(t, r.Registered(roid(int64(10+i), entities.RoidTypeDomain), now))
			stored, err := repo.CreateTrademarkRecord(ctx, r)
			require.NoError(t, err)
			assert.Empty(t, stored.PhaseName, "GA is never named")
			assert.Empty(t, stored.SMDID)
			assert.Equal(t, notice.ID, stored.NoticeID)
			ids = append(ids, stored.ID)
		}
		page, err := repo.ListTrademarkRecordsToReport(ctx, 2, ids[0]-1)
		require.NoError(t, err)
		require.Len(t, page, 2)
		assert.Equal(t, ids[:2], []int64{page[0].ID, page[1].ID})
		page, err = repo.ListTrademarkRecordsToReport(ctx, 2, page[1].ID)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, ids[2], page[0].ID)

		// Another record for a domain that has one is refused.
		dup, err := entities.NewClaimsTrademarkRecord(notice, "one.tmrtest", "rar-two", nil, now)
		require.NoError(t, err)
		require.NoError(t, dup.Registered(roid(10, entities.RoidTypeDomain), now))
		require.NoError(t, tx.SavePoint("dup").Error)
		_, err = repo.CreateTrademarkRecord(ctx, dup)
		assert.ErrorIs(t, err, entities.ErrTrademarkRecordExists)
		require.NoError(t, tx.RollbackTo("dup").Error)
	})

	t.Run("what is refused", func(t *testing.T) {
		_, err := repo.CreateTrademarkRecord(ctx, &entities.TrademarkRecord{Kind: entities.TrademarkRecordSunrise, Name: "half.tmrtest", ClID: "rar-one", VerifiedAt: now, Reporting: entities.TrademarkReportingWaiting})
		assert.ErrorIs(t, err, entities.ErrInvalidTrademarkRecord, "a record without its evidence is not stored")

		// An identifier of another kind or another installation is not
		// stored by its number, on create or on update: read back, it would
		// name a different domain or application.
		host, err := entities.NewRoidType(base+30, entities.RoidTypeHost, "TEST")
		require.NoError(t, err)
		for name, set := range map[string]func(r *entities.TrademarkRecord){
			"another kind as the domain": func(r *entities.TrademarkRecord) { r.DomainRoID = host },
			"another repository's domain": func(r *entities.TrademarkRecord) {
				r.DomainRoID, _ = entities.NewRoidType(base+30, entities.RoidTypeDomain, "OTHER")
			},
			"a domain's ROID as the application": func(r *entities.TrademarkRecord) { r.ApplicationID = roid(30, entities.RoidTypeDomain) },
			"another repository's application": func(r *entities.TrademarkRecord) {
				r.ApplicationID, _ = entities.NewRoidType(base+30, entities.RoidTypeApplication, "OTHER")
			},
		} {
			r, err := entities.NewClaimsTrademarkRecord(notice, "wrong.tmrtest", "rar-two", nil, now)
			require.NoError(t, err)
			require.NoError(t, r.Registered(roid(30, entities.RoidTypeDomain), now))
			set(r)
			_, err = repo.CreateTrademarkRecord(ctx, r)
			assert.ErrorIs(t, err, entities.ErrInvalidTrademarkRecord, name)
			r.ID = 1
			_, err = repo.UpdateTrademarkRecord(ctx, r)
			assert.ErrorIs(t, err, entities.ErrInvalidTrademarkRecord, name)
		}

		gone, err := entities.NewClaimsTrademarkRecord(notice, "gone.tmrtest", "rar-two", nil, now)
		require.NoError(t, err)
		gone.ID = 1 << 60
		_, err = repo.UpdateTrademarkRecord(ctx, gone)
		assert.ErrorIs(t, err, entities.ErrTrademarkRecordNotFound)
	})
}

func TestNameClaimsCoverageRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewNameClaimsCoverageRepository(tx)
	released := time.Now().UTC().Truncate(time.Microsecond)

	none, err := repo.GetNameClaimsCoverage(ctx, "released.tmrtest")
	require.NoError(t, err)
	assert.Nil(t, none, "a name never released has no coverage, and that is not an error")
	assert.False(t, none.Covers(released))

	c, err := entities.NewNameClaimsCoverage("released.tmrtest", released)
	require.NoError(t, err)
	require.NoError(t, repo.SaveNameClaimsCoverage(ctx, c))
	got, err := repo.GetNameClaimsCoverage(ctx, "Released.TMRTEST")
	require.NoError(t, err)
	assert.Equal(t, c, got)
	assert.True(t, got.Covers(released.AddDate(0, 0, entities.ClaimsPeriodDays-1)))
	assert.False(t, got.Covers(released.AddDate(0, 0, entities.ClaimsPeriodDays)))

	// Released again, the name starts a new window.
	later, err := entities.NewNameClaimsCoverage("released.tmrtest", released.AddDate(0, 6, 0))
	require.NoError(t, err)
	require.NoError(t, repo.SaveNameClaimsCoverage(ctx, later))
	got, err = repo.GetNameClaimsCoverage(ctx, "released.tmrtest")
	require.NoError(t, err)
	assert.Equal(t, later, got)

	assert.ErrorIs(t, repo.SaveNameClaimsCoverage(ctx, nil), entities.ErrInvalidNameClaimsCoverage)
	// A window shorter than the 90 days is not stored, and what was stored
	// stays.
	short := &entities.NameClaimsCoverage{Name: "released.tmrtest", ReleasedAt: later.ReleasedAt, CoveredUntil: later.CoveredUntil.Add(-time.Second)}
	assert.ErrorIs(t, repo.SaveNameClaimsCoverage(ctx, short), entities.ErrInvalidNameClaimsCoverage)
	got, err = repo.GetNameClaimsCoverage(ctx, "released.tmrtest")
	require.NoError(t, err)
	assert.Equal(t, later, got)

	require.NoError(t, repo.DeleteNameClaimsCoverage(ctx, "released.tmrtest"))
	require.NoError(t, repo.DeleteNameClaimsCoverage(ctx, "released.tmrtest"))
	got, err = repo.GetNameClaimsCoverage(ctx, "released.tmrtest")
	require.NoError(t, err)
	assert.Nil(t, got)
}
