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
// what ICANN and IANA publish about TLDs and operators) in two activities.
// The first stores each source published as a file that its publisher has
// regenerated. The second walks IANA's RDAP service, one TLD a request, for
// the records that are missing or have grown older than the walk interval:
// most days it has nothing to ask for. A source that fails keeps what was
// stored and does not stop the walk; the run fails when either activity
// did.
func RefreshReferenceData(ctx workflow.Context, params RefreshReferenceDataParams) (RefreshReferenceDataResult, error) {
	logger := workflow.GetLogger(ctx)
	result := RefreshReferenceDataResult{StartedAt: workflow.Now(ctx), Sources: []queries.ReferenceSourceRefresh{}}

	if err := workflow.SetQueryHandler(ctx, "progress", func() (RefreshReferenceDataResult, error) { return result, nil }); err != nil {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Failed to register query handler: "+err.Error())
		return result, err
	}

	// A run started before the walk existed has no walk in its history, and
	// ended as soon as the first activity failed. Asked here, before any
	// activity, a run already in flight replays as that version.
	walks := workflow.GetVersion(ctx, "walk-iana-rdap", workflow.DefaultVersion, 1) != workflow.DefaultVersion

	filesCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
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
	filesErr := workflow.ExecuteActivity(filesCtx, "RefreshReferenceData", getWorkflowID(ctx)).Get(ctx, &refreshed)
	if filesErr != nil {
		logger.Error("Reference data refresh failed", "error", filesErr)
		result.Notes = append(result.Notes, "Reference data refresh failed: "+filesErr.Error())
	} else if refreshed.Sources != nil {
		result.Sources = refreshed.Sources
	}
	if !walks {
		result.Refreshed, result.Failed = refreshed.Refreshed(), refreshed.Failed()
		result.CompletedAt = workflow.Now(ctx)
		if filesErr == nil {
			result.Notes = append(result.Notes, fmt.Sprintf("%d of %d sources refreshed", result.Refreshed, len(result.Sources)))
		}
		return result, filesErr
	}

	walkCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// A full walk is about 1,440 requests at one a second at most, so
		// half an hour when every record is due (the first run); the
		// activity heartbeats after each TLD, and one request may take up
		// to two minutes before it times out.
		StartToCloseTimeout: 3 * time.Hour,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			// A retry resumes after the last TLD the attempt before dealt
			// with (the heartbeat carries its name).
			InitialInterval:    5 * time.Minute,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Hour,
			MaximumAttempts:    3,
		},
	})

	var walked queries.ReferenceSourceRefresh
	walkErr := workflow.ExecuteActivity(walkCtx, "RefreshRootRDAP", getWorkflowID(ctx)).Get(ctx, &walked)
	if walkErr != nil {
		logger.Error("Walk of IANA's RDAP service failed", "error", walkErr)
		result.Notes = append(result.Notes, "Walk of IANA's RDAP service failed: "+walkErr.Error())
	} else {
		// The walk's outcome takes the place of the "deferred" the first
		// activity reported for the same source.
		replaced := false
		for i := range result.Sources {
			if result.Sources[i].Source == walked.Source {
				result.Sources[i], replaced = walked, true
			}
		}
		if !replaced {
			result.Sources = append(result.Sources, walked)
		}
		if walked.Fetched > 0 || walked.Missed > 0 {
			result.Notes = append(result.Notes, fmt.Sprintf("%s: %d records fetched, %d TLDs got none", walked.Source, walked.Fetched, walked.Missed))
		}
	}

	for _, s := range result.Sources {
		switch s.Outcome {
		case queries.ReferenceRefreshed:
			result.Refreshed++
		case queries.ReferenceFailed:
			result.Failed++
		}
	}
	result.CompletedAt = workflow.Now(ctx)
	result.Notes = append(result.Notes, fmt.Sprintf("%d of %d sources refreshed", result.Refreshed, len(result.Sources)))
	if filesErr != nil {
		return result, filesErr
	}
	return result, walkErr
}
