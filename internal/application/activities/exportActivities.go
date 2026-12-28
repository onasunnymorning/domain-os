package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	postgres "github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// exportRefusedType marks an export error a retry cannot change.
const exportRefusedType = "ExportRefused"

// exportHeartbeatEvery keeps a slow page from looking like a dead worker.
const exportHeartbeatEvery = 30 * time.Second

// ExportActivities write background list exports (ADR 0031) on the
// worker's shared database pool.
type ExportActivities struct {
	svc interfaces.ExportService
}

// NewExportActivities wires the activities to the worker's database, with
// every list that can be exported. The worker hands exports to nobody, so
// its service has no starter.
func NewExportActivities(gormDB *gorm.DB, repositoryID entities.RepositoryID) *ExportActivities {
	return &ExportActivities{svc: services.NewExportService(postgres.NewExportRepository(gormDB), []interfaces.ExportSource{
		services.NewDomainExportSource(postgres.NewDomainRepository(gormDB, repositoryID), nil),
		services.NewRegistrarExportSource(postgres.NewGormRegistrarRepository(gormDB)),
		services.NewContactExportSource(postgres.NewContactRepository(gormDB, repositoryID)),
		services.NewHostExportSource(postgres.NewGormHostRepository(gormDB, repositoryID)),
	})}
}

// NewExportActivitiesWithService builds the activities on a service (tests).
func NewExportActivitiesWithService(svc interfaces.ExportService) *ExportActivities {
	return &ExportActivities{svc: svc}
}

// RunExport writes the export, carrying on from what a previous attempt
// stored. It errors, and Temporal retries, when the store or the list read
// failed; an export that cannot be written whatever is retried is refused
// once.
func (a *ExportActivities) RunExport(ctx context.Context, correlationID, exportID string) (queries.ExportWritten, error) {
	var beat func(rows int64)
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Writing export", "correlationID", correlationID, "exportID", exportID)
		stop := heartbeat(ctx, exportHeartbeatEvery, "writing export "+exportID)
		defer stop()
		beat = func(rows int64) { activity.RecordHeartbeat(ctx, rows) }
	}
	export, err := a.svc.Run(ctx, exportID, beat)
	switch {
	case err == nil:
		return queries.ExportWritten{Rows: export.Rows}, nil
	case errors.Is(err, entities.ErrExportNotFound),
		errors.Is(err, entities.ErrExportTooLarge),
		errors.Is(err, entities.ErrExportTransition),
		errors.Is(err, entities.ErrExportKindUnknown),
		errors.Is(err, entities.ErrExportInvalid):
		return queries.ExportWritten{}, temporal.NewNonRetryableApplicationError(fmt.Sprintf("export %s: %s", exportID, err.Error()), exportRefusedType, err)
	default:
		return queries.ExportWritten{}, fmt.Errorf("export %s: %w", exportID, err)
	}
}

// FailExport marks the export failed with the reason. An export that is
// gone, or that completed after all, is left as it is.
func (a *ExportActivities) FailExport(ctx context.Context, exportID, reason string) error {
	err := a.svc.Fail(ctx, exportID, reason)
	if errors.Is(err, entities.ErrExportNotFound) || errors.Is(err, entities.ErrExportTransition) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("mark export %s failed: %w", exportID, err)
	}
	return nil
}
