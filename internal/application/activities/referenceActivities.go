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
// before RefreshRootRDAP fetches it again. lookups is which public services
// LookupRegistrar may ask and lookupInterval how old a registrar's stored
// lookup may get before it is asked for again.
func NewReferenceActivities(gormDB *gorm.DB, cfg reference.Config, rdapInterval time.Duration, lookups reference.RegistrarLookupConfig, lookupInterval time.Duration) *ReferenceActivities {
	return &ReferenceActivities{svc: services.NewReferenceService(postgres.NewReferenceRepository(gormDB), reference.NewSources(cfg, nil),
		services.WithRootRDAPInterval(rdapInterval),
		services.WithRegistrarLookups(reference.NewRegistrarLookups(lookups, nil), lookupInterval))}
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

// registrarLookupRefusedType marks a lookup that asking again cannot make
// succeed: the ID is not one, or IANA's list has no such registrar.
const registrarLookupRefusedType = "RegistrarLookupRefused"

// LookupRegistrar asks the public services about one registrar (its own
// domain over RDAP at the registry and at the registrar, and the registry
// WHOIS by name) and stores what they say. A lookup that is not due is left
// alone and reported as skipped. A service that fails is recorded in the
// lookup and does not fail the activity; the activity errors, and Temporal
// retries, only when the store or the context failed. An ID that is not
// one, or one IANA's list does not have, is not retried.
func (a *ReferenceActivities) LookupRegistrar(ctx context.Context, correlationID string, gurID int, force bool) (queries.RegistrarLookupRefresh, error) {
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("Looking a registrar up", "correlationID", correlationID, "gurID", gurID, "force", force)
		stop := heartbeat(ctx, tmchHeartbeatEvery, "looking a registrar up")
		defer stop()
	}
	result, err := a.svc.RefreshRegistrarLookup(ctx, gurID, force)
	if result == nil {
		result = &queries.RegistrarLookupRefresh{GurID: gurID, Outcome: queries.ReferenceFailed}
	}
	switch {
	case err == nil:
		return *result, nil
	case errors.Is(err, entities.ErrReferenceEntryInvalid), errors.Is(err, entities.ErrReferenceRegistrarUnknown):
		return *result, temporal.NewNonRetryableApplicationError(fmt.Sprintf("look up registrar %d: %s", gurID, err.Error()), registrarLookupRefusedType, err)
	default:
		return *result, fmt.Errorf("look up registrar %d: %w", gurID, err)
	}
}
