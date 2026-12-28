package workflows

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RefreshHostNamesParams is the input of the RefreshHostNames workflow. It
// has no settings; the schedule starts it with zero values.
type RefreshHostNamesParams struct{}

// RefreshHostNamesResult is the structured output of the RefreshHostNames
// workflow.
type RefreshHostNamesResult struct {
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	// Names is how many host names were counted, Changed how many had
	// figures that differ from those kept, Removed how many kept names no
	// host carries any more.
	Names   int64    `json:"names"`
	Changed int64    `json:"changed"`
	Removed int64    `json:"removed"`
	Notes   []string `json:"notes"`
}

// RefreshHostNames counts, for every name a host carries, how many
// registrars hold a host of that name and how many domains use them
// (ADR 0034), through one activity that works a range of names at a time.
// The host names list reads what it writes.
func RefreshHostNames(ctx workflow.Context, params RefreshHostNamesParams) (RefreshHostNamesResult, error) {
	logger := workflow.GetLogger(ctx)
	result := RefreshHostNamesResult{StartedAt: workflow.Now(ctx)}

	if err := workflow.SetQueryHandler(ctx, "progress", func() (RefreshHostNamesResult, error) { return result, nil }); err != nil {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Failed to register query handler: "+err.Error())
		return result, err
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// A pass over a very large registry is tens of thousands of short
		// ranges. The activity heartbeats after each; one range is stopped
		// by the database after two minutes, well inside the heartbeat
		// timeout.
		StartToCloseTimeout: 12 * time.Hour,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Minute,
			BackoffCoefficient: 2.0,
			MaximumInterval:    30 * time.Minute,
			MaximumAttempts:    5,
		},
	})

	var count entities.HostNameCount
	if err := workflow.ExecuteActivity(ctx, "CountHostNames", getWorkflowID(ctx)).Get(ctx, &count); err != nil {
		logger.Error("Host name count failed", "error", err)
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Host name count failed: "+err.Error())
		return result, err
	}

	result.Names, result.Changed, result.Removed = count.Names, count.Changed, count.Removed
	result.CompletedAt = workflow.Now(ctx)
	result.Notes = append(result.Notes, fmt.Sprintf("%d host names counted: %d changed, %d removed", count.Names, count.Changed, count.Removed))
	return result, nil
}
