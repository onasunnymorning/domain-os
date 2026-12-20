package activities

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/activity"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	postgres "github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceActivities refresh the ecosystem reference data (ADR 0027) on
// the worker's shared database pool.
type ReferenceActivities struct {
	svc interfaces.ReferenceService
}

// NewReferenceActivities wires the activities to the worker's database and
// the sources described by cfg (read at the composition root, INV-17). A
// source the installation turned off is reported as disabled and not
// fetched, so the schedule can exist on every installation.
func NewReferenceActivities(gormDB *gorm.DB, cfg reference.Config) *ReferenceActivities {
	return &ReferenceActivities{svc: services.NewReferenceService(postgres.NewReferenceRepository(gormDB), reference.NewSources(cfg, nil))}
}

// NewReferenceActivitiesWithService builds the activities on a service
// (tests).
func NewReferenceActivitiesWithService(svc interfaces.ReferenceService) *ReferenceActivities {
	return &ReferenceActivities{svc: svc}
}

// RefreshReferenceData fetches every enabled source and stores each newer
// generation. It returns the result and, when any source failed, an error
// so Temporal retries: a retry is safe, a source already stored is left
// unchanged.
func (a *ReferenceActivities) RefreshReferenceData(ctx context.Context, correlationID string) (queries.ReferenceRefreshResult, error) {
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Refreshing reference data", "correlationID", correlationID)
		stop := heartbeat(ctx, tmchHeartbeatEvery, "refreshing reference data")
		defer stop()
	}
	result, err := a.svc.Refresh(ctx)
	if result == nil {
		result = &queries.ReferenceRefreshResult{}
	}
	if err != nil {
		return *result, fmt.Errorf("refresh reference data: %w", err)
	}
	return *result, nil
}
