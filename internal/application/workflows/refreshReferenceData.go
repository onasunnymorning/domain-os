package workflows

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RefreshReferenceDataParams is the input of the RefreshReferenceData
// workflow. It has no settings today; the schedule starts it with zero
// values.
type RefreshReferenceDataParams struct{}

// RefreshReferenceDataResult is the structured output of the
// RefreshReferenceData workflow.
type RefreshReferenceDataResult struct {
	StartedAt   time.Time                        `json:"startedAt"`
	CompletedAt time.Time                        `json:"completedAt"`
	Refreshed   int                              `json:"refreshed"`
	Failed      int                              `json:"failed"`
	Sources     []queries.ReferenceSourceRefresh `json:"sources"`
	Notes       []string                         `json:"notes"`
}

// RefreshReferenceData fetches the ecosystem reference sources (ADR 0027:
// what ICANN and IANA publish about TLDs and operators) and stores each one
// its publisher has regenerated, through one activity. A source that fails
// keeps what was stored; the run fails, and is retried, when any source
// failed.
func RefreshReferenceData(ctx workflow.Context, params RefreshReferenceDataParams) (RefreshReferenceDataResult, error) {
	logger := workflow.GetLogger(ctx)
	result := RefreshReferenceDataResult{StartedAt: workflow.Now(ctx), Sources: []queries.ReferenceSourceRefresh{}}

	if err := workflow.SetQueryHandler(ctx, "progress", func() (RefreshReferenceDataResult, error) { return result, nil }); err != nil {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Failed to register query handler: "+err.Error())
		return result, err
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// One download of up to two minutes per source, then its replace;
		// the activity heartbeats every 30 seconds while it runs.
		StartToCloseTimeout: 15 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			// Slow to retry on purpose: the publishers are public services,
			// and data a few hours older costs nothing.
			InitialInterval:    5 * time.Minute,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Hour,
			MaximumAttempts:    3,
		},
	})

	var refreshed queries.ReferenceRefreshResult
	if err := workflow.ExecuteActivity(ctx, "RefreshReferenceData", getWorkflowID(ctx)).Get(ctx, &refreshed); err != nil {
		logger.Error("Reference data refresh failed", "error", err)
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Reference data refresh failed: "+err.Error())
		return result, err
	}

	if refreshed.Sources != nil {
		result.Sources = refreshed.Sources
	}
	result.Refreshed = refreshed.Refreshed()
	result.Failed = refreshed.Failed()
	result.CompletedAt = workflow.Now(ctx)
	result.Notes = append(result.Notes, fmt.Sprintf("%d of %d sources refreshed", result.Refreshed, len(result.Sources)))
	return result, nil
}
