package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func newStoredExport(t *testing.T, repo *ExportRepository, at time.Time) *entities.Export {
	t.Helper()
	id := fmt.Sprintf("export-test-%d", time.Now().UnixNano())
	export, err := entities.NewExport(id, entities.ExportKindDomains, json.RawMessage(`{"TldEquals":"example"}`), []string{"TLD example", "Status clientHold"}, "auth0|admin", at)
	require.NoError(t, err)
	require.NoError(t, repo.Create(context.Background(), export))
	t.Cleanup(func() {
		getTestDB().Exec("DELETE FROM export_parts WHERE export_id = ?", id)
		getTestDB().Exec("DELETE FROM exports WHERE id = ?", id)
	})
	return export
}

func TestExportRepository(t *testing.T) {
	ctx := context.Background()
	repo := NewExportRepository(getTestDB())
	at := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	t.Run("an export is stored and read back", func(t *testing.T) {
		export := newStoredExport(t, repo, at)
		got, err := repo.Get(ctx, export.ID)
		require.NoError(t, err)
		assert.Equal(t, entities.ExportPending, got.State)
		assert.Equal(t, entities.ExportKindDomains, got.Kind)
		assert.JSONEq(t, `{"TldEquals":"example"}`, string(got.Filter))
		assert.Equal(t, []string{"TLD example", "Status clientHold"}, got.Criteria)

		// A row from before criteria were kept holds NULL: not known, which
		// is not the same as none.
		require.NoError(t, getTestDB().Exec("UPDATE exports SET criteria = NULL WHERE id = ?", export.ID).Error)
		old, err := repo.Get(ctx, export.ID)
		require.NoError(t, err)
		assert.Nil(t, old.Criteria)
		// It stays not known when the export is saved again.
		require.NoError(t, repo.Save(ctx, old))
		old, err = repo.Get(ctx, export.ID)
		require.NoError(t, err)
		assert.Nil(t, old.Criteria)

		whole, err := entities.NewExport(fmt.Sprintf("whole-%d", time.Now().UnixNano()), entities.ExportKindDomains, json.RawMessage(`{}`), nil, "auth0|admin", at)
		require.NoError(t, err)
		require.NoError(t, repo.Create(ctx, whole))
		t.Cleanup(func() { getTestDB().Exec("DELETE FROM exports WHERE id = ?", whole.ID) })
		got, err = repo.Get(ctx, whole.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{}, got.Criteria, "the whole list is known to have no filters")
		assert.Equal(t, "auth0|admin", got.RequestedBy)
		assert.True(t, got.CreatedAt.Equal(at))
		assert.Nil(t, got.StartedAt)

		_, err = repo.Get(ctx, "no-such-export")
		require.ErrorIs(t, err, entities.ErrExportNotFound)
	})

	t.Run("parts are stored in order with the progress, and only the next one", func(t *testing.T) {
		export := newStoredExport(t, repo, at)

		// Not running yet: no part is taken.
		early := *export
		early.State = entities.ExportRunning
		require.NoError(t, early.Wrote(10, 6, "c1"))
		require.ErrorIs(t, repo.AppendPart(ctx, &early, []byte("part-0")), entities.ErrExportPartOutOfOrder)

		require.NoError(t, export.Begin(at))
		require.NoError(t, repo.Save(ctx, export))
		require.NoError(t, export.Wrote(1000, 6, "c1"))
		require.NoError(t, repo.AppendPart(ctx, export, []byte("part-0")))

		// A second writer that still thinks no part is stored is refused,
		// and leaves nothing behind.
		stale, err := entities.NewExport(export.ID, entities.ExportKindDomains, json.RawMessage(`{}`), nil, "", at)
		require.NoError(t, err)
		require.NoError(t, stale.Begin(at))
		require.NoError(t, stale.Wrote(999, 6, "other"))
		require.ErrorIs(t, repo.AppendPart(ctx, stale, []byte("stale")), entities.ErrExportPartOutOfOrder)

		require.NoError(t, export.Wrote(7, 6, ""))
		require.NoError(t, repo.AppendPart(ctx, export, []byte("part-1")))

		got, err := repo.Get(ctx, export.ID)
		require.NoError(t, err)
		assert.Equal(t, int64(1007), got.Rows)
		assert.Equal(t, int64(12), got.Bytes)
		assert.Equal(t, 2, got.Parts)
		assert.Empty(t, got.Cursor)
		assert.False(t, got.PagesLeft())

		for seq, want := range []string{"part-0", "part-1"} {
			data, err := repo.Part(ctx, export.ID, seq)
			require.NoError(t, err)
			assert.Equal(t, want, string(data))
		}
		_, err = repo.Part(ctx, export.ID, 2)
		require.ErrorIs(t, err, entities.ErrExportNotFound)
	})

	t.Run("saving the state keeps the progress", func(t *testing.T) {
		export := newStoredExport(t, repo, at)
		require.NoError(t, export.Begin(at))
		require.NoError(t, repo.Save(ctx, export))
		require.NoError(t, export.Wrote(5, 6, ""))
		require.NoError(t, repo.AppendPart(ctx, export, []byte("p")))

		// A caller holding an older copy completes it: rows and parts stay.
		older := &entities.Export{ID: export.ID, State: entities.ExportRunning}
		require.NoError(t, older.Complete(at.Add(time.Minute)))
		require.NoError(t, repo.Save(ctx, older))

		got, err := repo.Get(ctx, export.ID)
		require.NoError(t, err)
		assert.Equal(t, entities.ExportCompleted, got.State)
		assert.Equal(t, int64(5), got.Rows)
		assert.Equal(t, 1, got.Parts)
		require.NotNil(t, got.ExpiresAt)
		assert.True(t, got.ExpiresAt.Equal(at.Add(time.Minute).Add(entities.ExportRetention)))

		require.ErrorIs(t, repo.Save(ctx, &entities.Export{ID: "no-such-export", State: entities.ExportFailed}), entities.ErrExportNotFound)
	})

	t.Run("parts of expired and long-failed exports are deleted, others kept", func(t *testing.T) {
		write := func(finish func(e *entities.Export)) *entities.Export {
			e := newStoredExport(t, repo, at)
			require.NoError(t, e.Begin(at))
			require.NoError(t, repo.Save(ctx, e))
			require.NoError(t, e.Wrote(1, 6, ""))
			require.NoError(t, repo.AppendPart(ctx, e, []byte("p")))
			finish(e)
			require.NoError(t, repo.Save(ctx, e))
			return e
		}
		expired := write(func(e *entities.Export) { require.NoError(t, e.Complete(at)) })
		fresh := write(func(e *entities.Export) { require.NoError(t, e.Complete(at.Add(48*time.Hour))) })
		failedLongAgo := write(func(e *entities.Export) { require.NoError(t, e.Fail("x", at)) })
		running := write(func(*entities.Export) {})

		now := at.Add(entities.ExportRetention + time.Hour)
		_, err := repo.DeleteExpiredParts(ctx, now)
		require.NoError(t, err)

		has := func(e *entities.Export) bool {
			_, err := repo.Part(ctx, e.ID, 0)
			return err == nil
		}
		assert.False(t, has(expired))
		assert.False(t, has(failedLongAgo))
		assert.True(t, has(fresh))
		assert.True(t, has(running))

		// The record of an expired export stays: it says the file is gone.
		got, err := repo.Get(ctx, expired.ID)
		require.NoError(t, err)
		require.ErrorIs(t, got.Fetchable(now), entities.ErrExportExpired)
	})

	t.Run("a requester's exports are listed newest first, a page at a time, and nobody else's", func(t *testing.T) {
		who := fmt.Sprintf("lister-%d", time.Now().UnixNano())
		var ids []string
		for i := 0; i < 5; i++ {
			id := fmt.Sprintf("export-list-%d-%d", time.Now().UnixNano(), i)
			// Two share an instant: the ID keeps their order fixed.
			created := at.Add(time.Duration(i/2) * time.Minute)
			export, err := entities.NewExport(id, entities.ExportKindRegistrars, json.RawMessage(`{}`), nil, who, created)
			require.NoError(t, err)
			require.NoError(t, repo.Create(ctx, export))
			ids = append(ids, id)
		}
		other := newStoredExport(t, repo, at.Add(time.Hour))
		t.Cleanup(func() { getTestDB().Exec("DELETE FROM exports WHERE requested_by = ?", who) })

		var got []string
		cursor := ""
		for page := 0; page < 5; page++ {
			exports, next, err := repo.ListByRequester(ctx, who, cursor, 2)
			require.NoError(t, err)
			require.LessOrEqual(t, len(exports), 2)
			for _, e := range exports {
				got = append(got, e.ID)
				assert.Equal(t, who, e.RequestedBy)
			}
			if next == "" {
				break
			}
			cursor = next
		}
		// Newest first; within one instant, the larger ID first.
		assert.Equal(t, []string{ids[4], ids[3], ids[2], ids[1], ids[0]}, got)
		assert.NotContains(t, got, other.ID)

		_, _, err := repo.ListByRequester(ctx, who, "not a cursor", 2)
		require.ErrorIs(t, err, entities.ErrExportInvalid)

		none, next, err := repo.ListByRequester(ctx, "nobody-asked", "", 2)
		require.NoError(t, err)
		assert.Empty(t, none)
		assert.Empty(t, next)
	})
}
