package workflows

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// SyncSpec5Workflow replaces the stored Specification 5 labels with the
// list ICANN publishes, through one activity on the worker's database. A
// file that is empty or much shorter than what is stored is refused and
// what was stored stands, so a bad fetch cannot leave nothing reserved.
func SyncSpec5Workflow(ctx workflow.Context) error {
	// Get the workflow ID
	workflowID := getWorkflowID(ctx)

	// RetryPolicy specifies how to automatically handle retries if an Activity fails.
	retrypolicy := &temporal.RetryPolicy{
		InitialInterval:        time.Second,
		BackoffCoefficient:     2.0,
		MaximumInterval:        10 * time.Minute,
		MaximumAttempts:        3,
		NonRetryableErrorTypes: []string{"none"},
	}

	options := workflow.ActivityOptions{
		// Timeout options specify when to automatically timeout Activity functions.
		StartToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy:         retrypolicy,
	}

	// Apply the options.
	ctx = workflow.WithActivityOptions(ctx, options)

	// Execute activity to sync Spec5 labels
	err := workflow.ExecuteActivity(ctx, "RefreshSpec5Labels", workflowID).Get(ctx, nil)
	if err != nil {
		workflow.GetLogger(ctx).Error("Failed to sync Spec5 labels", "error", err)
		return err
	}

	return nil
}
