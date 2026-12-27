package activities

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

type fakeExportService struct {
	export  *entities.Export
	runErr  error
	failErr error
	failed  []string
}

func (f *fakeExportService) Request(context.Context, entities.ExportKind, interfaces.ExportFilter, string) (*entities.ExportAnswer, error) {
	return nil, errors.New("not used")
}
func (f *fakeExportService) Get(context.Context, string, string) (*entities.Export, error) {
	return nil, errors.New("not used")
}
func (f *fakeExportService) List(context.Context, string, string, int) ([]*entities.Export, string, error) {
	return nil, "", errors.New("not used")
}
func (f *fakeExportService) WriteFile(context.Context, string, string, io.Writer) error {
	return errors.New("not used")
}
func (f *fakeExportService) Run(context.Context, string, func(int64)) (*entities.Export, error) {
	return f.export, f.runErr
}
func (f *fakeExportService) Fail(_ context.Context, id, reason string) error {
	f.failed = append(f.failed, id+": "+reason)
	return f.failErr
}

func TestRunExport(t *testing.T) {
	ctx := context.Background()

	t.Run("reports the rows written", func(t *testing.T) {
		acts := NewExportActivitiesWithService(&fakeExportService{export: &entities.Export{ID: "e-1", Rows: 4200}})
		written, err := acts.RunExport(ctx, "wf-1", "e-1")
		require.NoError(t, err)
		assert.Equal(t, int64(4200), written.Rows)
	})

	for name, refusal := range map[string]error{
		"an export that does not exist":   entities.ErrExportNotFound,
		"an export over the maximum":      entities.ErrExportTooLarge,
		"an export that already failed":   entities.ErrExportTransition,
		"a list with no source":           entities.ErrExportKindUnknown,
		"a filter its source cannot read": entities.ErrExportInvalid,
	} {
		t.Run(name+" is not retried", func(t *testing.T) {
			_, err := NewExportActivitiesWithService(&fakeExportService{runErr: refusal}).RunExport(ctx, "wf-1", "e-1")
			var appErr *temporal.ApplicationError
			require.ErrorAs(t, err, &appErr)
			assert.True(t, appErr.NonRetryable())
		})
	}

	t.Run("a store or read failure is retried", func(t *testing.T) {
		boom := errors.New("connection reset")
		_, err := NewExportActivitiesWithService(&fakeExportService{runErr: boom}).RunExport(ctx, "wf-1", "e-1")
		require.ErrorIs(t, err, boom)
		var appErr *temporal.ApplicationError
		assert.False(t, errors.As(err, &appErr))
	})
}

func TestFailExport(t *testing.T) {
	ctx := context.Background()
	svc := &fakeExportService{}
	require.NoError(t, NewExportActivitiesWithService(svc).FailExport(ctx, "e-1", "too many rows"))
	assert.Equal(t, []string{"e-1: too many rows"}, svc.failed)

	// Gone, or completed after all: nothing to mark.
	require.NoError(t, NewExportActivitiesWithService(&fakeExportService{failErr: entities.ErrExportNotFound}).FailExport(ctx, "e-1", "x"))
	require.NoError(t, NewExportActivitiesWithService(&fakeExportService{failErr: entities.ErrExportTransition}).FailExport(ctx, "e-1", "x"))

	boom := errors.New("connection reset")
	require.ErrorIs(t, NewExportActivitiesWithService(&fakeExportService{failErr: boom}).FailExport(ctx, "e-1", "x"), boom)
}
