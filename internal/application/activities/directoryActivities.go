package activities

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/activity"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	postgres "github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// DirectoryActivities keep the two lists the registry reads from ICANN and
// IANA in step, on the worker's shared database pool: the directory of
// IANA registrars, with the registrars reconciled against it (ADR 0028),
// and the Specification 5 reserved labels.
type DirectoryActivities struct {
	reconcile interfaces.RegistrarReconcileService
	spec5     Spec5Refresher
}

// Spec5Refresher fetches a reference source and stores it with its
// freshness (interfaces.ReferenceService); the activity asks it for the
// Specification 5 labels, never forced.
type Spec5Refresher interface {
	RefreshSource(ctx context.Context, source string, force bool) (*queries.ReferenceSourceRefresh, error)
}

// NewDirectoryActivities wires the activities to the worker's database and
// the sources described by cfg (read at the composition root, INV-17).
// Both lists are fetched and stored through the reference service, so
// their freshness is recorded with them (ADR 0027).
func NewDirectoryActivities(gormDB *gorm.DB, cfg reference.Config) *DirectoryActivities {
	logger, _ := zap.NewProduction()
	lists := services.NewReferenceService(postgres.NewReferenceRepository(gormDB), reference.NewSources(cfg, nil))
	directory := postgres.NewIANARegistrarRepository(gormDB)
	events := postgres.NewPostgresEventPublisher(gormDB, logger, false)
	reconcile := services.NewRegistrarReconcileService(
		lists, directory, postgres.NewRegistrarReconcileRepository(gormDB), postgres.NewTransactor(gormDB),
		events, "domain-os/worker")
	// The daily run also warns about the poll queues of registrars that
	// are not connected (ADR 0028, decision 5).
	reconcile.SetPollQueueWarner(services.NewUnconnectedRegistrarService(
		postgres.NewUnconnectedRegistrarRepository(gormDB), postgres.NewTransactor(gormDB), events, "domain-os/worker"))
	return &DirectoryActivities{reconcile: reconcile, spec5: lists}
}

// NewDirectoryActivitiesWithServices builds the activities on services
// (tests).
func NewDirectoryActivitiesWithServices(reconcile interfaces.RegistrarReconcileService, spec5 Spec5Refresher) *DirectoryActivities {
	return &DirectoryActivities{reconcile: reconcile, spec5: spec5}
}

// ReconcileRegistrars refreshes the directory and reconciles the
// registrars against it. It returns the result and, when the refresh or a
// registrar failed, an error so Temporal retries: a retry is safe, since a
// status already recorded is no change and a registrar has one open case.
func (a *DirectoryActivities) ReconcileRegistrars(ctx context.Context, correlationID string) (queries.RegistrarReconcileResult, error) {
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Reconciling registrars with the IANA directory", "correlationID", correlationID)
		stop := heartbeat(ctx, tmchHeartbeatEvery, "reconciling registrars")
		defer stop()
	}
	result, err := a.reconcile.Reconcile(ctx)
	if result == nil {
		result = &queries.RegistrarReconcileResult{}
	}
	if err != nil {
		return *result, fmt.Errorf("reconcile registrars: %w", err)
	}
	return *result, nil
}

// RefreshSpec5Labels replaces the stored Specification 5 labels with the
// list ICANN publishes when ICANN has changed it, in one transaction and
// guarded against an empty or shrunken file: a refused file keeps what was
// stored and fails the activity. A source the installation turned off is
// no failure.
func (a *DirectoryActivities) RefreshSpec5Labels(ctx context.Context, correlationID string) error {
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Refreshing Specification 5 labels", "correlationID", correlationID)
		stop := heartbeat(ctx, tmchHeartbeatEvery, "refreshing Specification 5 labels")
		defer stop()
	}
	refresh, err := a.spec5.RefreshSource(ctx, entities.ReferenceSourceICANNSpec5, false)
	if err != nil {
		return fmt.Errorf("refresh Specification 5 labels: %w", err)
	}
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Specification 5 labels", "outcome", refresh.Outcome)
	}
	return nil
}
