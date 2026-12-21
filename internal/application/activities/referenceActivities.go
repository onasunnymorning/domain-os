package activities

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/sdk/activity"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	postgres "github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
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
// rdapInterval is how old a TLD's record from IANA's RDAP service may get
// before RefreshRootRDAP fetches it again.
func NewReferenceActivities(gormDB *gorm.DB, cfg reference.Config, rdapInterval time.Duration) *ReferenceActivities {
	return &ReferenceActivities{svc: services.NewReferenceService(postgres.NewReferenceRepository(gormDB), reference.NewSources(cfg, nil), services.WithRootRDAPInterval(rdapInterval))}
}

// NewReferenceActivitiesWithService builds the activities on a service
// (tests).
func NewReferenceActivitiesWithService(svc interfaces.ReferenceService) *ReferenceActivities {
	return &ReferenceActivities{svc: svc}
}

// RefreshReferenceData fetches every enabled source that is published as a
// file and stores each newer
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

// RefreshRootRDAP walks IANA's RDAP service for the TLDs whose record is
// missing or older than the walk interval, one request a second at most. It
// heartbeats with the name of each TLD it has dealt with, and a retry
// resumes after the last one, so a worker restart does not ask again for
// what was just fetched. A TLD whose request fails keeps its record and is
// counted; the activity errors, and Temporal retries, only when the walk
// could not go on.
func (a *ReferenceActivities) RefreshRootRDAP(ctx context.Context, correlationID string) (queries.ReferenceSourceRefresh, error) {
	after := ""
	var progress func(name string)
	if activity.IsActivity(ctx) {
		if activity.HasHeartbeatDetails(ctx) {
			if err := activity.GetHeartbeatDetails(ctx, &after); err != nil {
				after = ""
			}
		}
		activity.GetLogger(ctx).Info("Walking IANA's RDAP service", "correlationID", correlationID, "after", after)
		progress = func(name string) { activity.RecordHeartbeat(ctx, name) }
	}
	result, err := a.svc.RefreshRootRDAP(ctx, after, progress)
	if result == nil {
		result = &queries.ReferenceSourceRefresh{Source: entities.ReferenceSourceIANARDAP, Outcome: queries.ReferenceFailed}
	}
	if err != nil {
		return *result, fmt.Errorf("walk IANA's RDAP service: %w", err)
	}
	return *result, nil
}
