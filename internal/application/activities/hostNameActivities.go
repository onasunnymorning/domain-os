package activities

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/activity"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	postgres "github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// HostNameActivities count the figures kept per host name (ADR 0034) on the
// worker's shared database pool.
type HostNameActivities struct {
	svc interfaces.HostNameService
}

// NewHostNameActivities wires the activities to the worker's database.
func NewHostNameActivities(gormDB *gorm.DB) *HostNameActivities {
	return &HostNameActivities{svc: services.NewHostNameService(postgres.NewHostNameUsageRepository(gormDB))}
}

// NewHostNameActivitiesWithService builds the activities on a service (tests).
func NewHostNameActivitiesWithService(svc interfaces.HostNameService) *HostNameActivities {
	return &HostNameActivities{svc: svc}
}

// CountHostNames counts every host name: how many registrars hold a host of
// it and how many domains use them. It heartbeats after each range of names
// with how far it has come, and an attempt that follows one that stopped
// goes on from there, so a retry repeats one range at most.
func (a *HostNameActivities) CountHostNames(ctx context.Context, correlationID string) (entities.HostNameCount, error) {
	var from queries.HostNameProgress
	progress := func(queries.HostNameProgress) {}
	if activity.IsActivity(ctx) {
		if activity.HasHeartbeatDetails(ctx) {
			if err := activity.GetHeartbeatDetails(ctx, &from); err != nil {
				from = queries.HostNameProgress{}
			}
		}
		if from.After != "" {
			activity.GetLogger(ctx).Info("Counting host names from where the last attempt stopped", "after", from.After, "correlationID", correlationID)
		}
		progress = func(at queries.HostNameProgress) { activity.RecordHeartbeat(ctx, at) }
	}
	count, err := a.svc.CountAll(ctx, from, progress)
	if err != nil {
		return count, fmt.Errorf("count host names: %w", err)
	}
	return count, nil
}
