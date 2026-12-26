package workflows

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ExportListParams is the input of the ExportList workflow.
type ExportListParams struct {
	// ExportID is the recorded export to write.
	ExportID string `json:"exportId"`
}

// ExportListResult is the structured output of the ExportList workflow.
type ExportListResult struct {
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	ExportID    string    `json:"exportId"`
	// Outcome is completed or failed.
	Outcome string   `json:"outcome"`
	Rows    int64    `json:"rows"`
	Notes   []string `json:"notes"`
}

// ExportListTypeName is the Temporal type name the workflow is registered
// under: its function name. The API, which registers no workflows, starts
// it by this name.
const ExportListTypeName = "ExportList"

// ExportListWorkflowID is the ID an export runs under: one per export, so
// starting the same export twice joins the run instead of writing it twice.
func ExportListWorkflowID(exportID string) string { return "export-" + exportID }

const (
	exportListOutcomeCompleted = "completed"
	exportListOutcomeFailed    = "failed"
)

// ExportList writes one background list export (ADR 0031): a single
// activity pages through the list and stores the file in parts. The
// activity records its progress with each part, so a retry carries on from
// the last page written. When it fails for good, the export is marked
// failed so whoever asked sees why.
func ExportList(ctx workflow.Context, params ExportListParams) (ExportListResult, error) {
	logger := workflow.GetLogger(ctx)
	result := ExportListResult{StartedAt: workflow.Now(ctx), ExportID: params.ExportID, Notes: []string{}}

	runCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// The largest export is 5,000 pages; a page is one indexed read.
		StartToCloseTimeout: 2 * time.Hour,
		HeartbeatTimeout:    2 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    10 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    2 * time.Minute,
			MaximumAttempts:    5,
		},
	})

	var written queries.ExportWritten
	err := workflow.ExecuteActivity(runCtx, "RunExport", getWorkflowID(ctx), params.ExportID).Get(ctx, &written)
	if err == nil {
		result.Outcome, result.Rows = exportListOutcomeCompleted, written.Rows
		result.CompletedAt = workflow.Now(ctx)
		return result, nil
	}

	logger.Error("Export failed", "exportID", params.ExportID, "error", err)
	result.Outcome = exportListOutcomeFailed
	result.Notes = append(result.Notes, "The export failed: "+err.Error())

	failCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: 5 * time.Second, MaximumAttempts: 5},
	})
	if failErr := workflow.ExecuteActivity(failCtx, "FailExport", params.ExportID, err.Error()).Get(ctx, nil); failErr != nil {
		logger.Error("Export could not be marked failed", "exportID", params.ExportID, "error", failErr)
		result.Notes = append(result.Notes, "The export could not be marked failed: "+failErr.Error())
	}
	result.CompletedAt = workflow.Now(ctx)
	return result, err
}
