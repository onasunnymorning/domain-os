package activities

import (
	"context"
	"errors"
	"fmt"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	postgres "github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RegistryReportSelectionErrorType marks an activity error that no retry
// cures: the run asked for reports that cannot be asked for.
const RegistryReportSelectionErrorType = "RegistryReportSelectionInvalid"

// RegistryReportActivities fetch ICANN's monthly registry reports and
// store them as versioned files (ADR 0029) on the worker's shared database
// pool.
type RegistryReportActivities struct {
	svc interfaces.RegistryReportService
}

// NewRegistryReportActivities wires the activities to the worker's
// database and the source described by cfg (read at the composition root,
// INV-17). The fetcher shares its spacing with the installation's other
// workers through the database. With the source turned off a run asks for
// nothing, so the schedule can exist on every installation.
func NewRegistryReportActivities(gormDB *gorm.DB, cfg reference.RegistryReportsConfig) *RegistryReportActivities {
	fetcher := reference.NewRegistryReports(cfg, nil, reference.WithRegistryReportsGate(postgres.NewRegistryReportFetchGate(gormDB)))
	return &RegistryReportActivities{svc: services.NewRegistryReportService(postgres.NewRegistryReportRepository(gormDB), postgres.NewIANARegistrarRepository(gormDB), fetcher,
		services.WithRegistryReportDelegations(postgres.NewReferenceRepository(gormDB)))}
}

// NewRegistryReportActivitiesWithService builds the activities on a
// service (tests).
func NewRegistryReportActivitiesWithService(svc interfaces.RegistryReportService) *RegistryReportActivities {
	return &RegistryReportActivities{svc: svc}
}

// permanent marks the refusals a retry would only repeat.
func permanentRegistryReportError(err error) error {
	for _, refusal := range []error{entities.ErrRegistryReportSelectionInvalid, entities.ErrRegistryReportKindInvalid, entities.ErrReportMonthInvalid, entities.ErrReferenceEntryInvalid} {
		if errors.Is(err, refusal) {
			return temporal.NewNonRetryableApplicationError(err.Error(), RegistryReportSelectionErrorType, err)
		}
	}
	return err
}

// PlanRegistryReports says which reports the run asks for: a backfill's
// selection, or for a selection that names nothing, what is due for the
// TLDs that are followed. It makes no request.
func (a *RegistryReportActivities) PlanRegistryReports(ctx context.Context, correlationID string, selection queries.RegistryReportSelection) (queries.RegistryReportPlan, error) {
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Planning registry reports", "correlationID", correlationID, "scheduled", selection.Scheduled())
	}
	plan, err := a.svc.Plan(ctx, selection)
	if err != nil {
		return queries.RegistryReportPlan{}, permanentRegistryReportError(fmt.Errorf("plan registry reports: %w", err))
	}
	return *plan, nil
}

// FetchRegistryReport asks for one report and stores what it gets. It
// waits for the installation's turn to ask and keeps the crawl delay after
// the request, so it takes at least that long. A month not yet published,
// a failed request and a refused file are reported in the result and
// leave what is published as it is; the activity errors, and Temporal
// retries, only when the directory or the store could not be reached. A
// retry is safe: bytes already stored are stored once.
func (a *RegistryReportActivities) FetchRegistryReport(ctx context.Context, correlationID string, ref entities.RegistryReportRef) (queries.RegistryReportRefresh, error) {
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Fetching registry report", "correlationID", correlationID, "tld", ref.TLD, "kind", ref.ReportKind(), "month", ref.Month.String())
		stop := heartbeat(ctx, tmchHeartbeatEvery, "fetching registry report "+ref.String())
		defer stop()
	}
	result, err := a.svc.Refresh(ctx, ref)
	if err != nil {
		return queries.RegistryReportRefresh{TLD: ref.TLD, Month: ref.Month, Kind: ref.ReportKind(), Outcome: queries.RegistryReportFailed, Error: err.Error()},
			permanentRegistryReportError(fmt.Errorf("fetch registry report %s: %w", ref, err))
	}
	return *result, nil
}
