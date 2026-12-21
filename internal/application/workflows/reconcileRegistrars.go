package workflows

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReconcileRegistrarsParams is the input of the ReconcileRegistrars
// workflow. It has no settings today; the schedule starts it with zero
// values.
type ReconcileRegistrarsParams struct{}

// ReconcileRegistrarsResult is the structured output of the
// ReconcileRegistrars workflow: the run's own times, a line or two for an
// operator, and what the reconcile found.
type ReconcileRegistrarsResult struct {
	StartedAt   time.Time                        `json:"startedAt"`
	CompletedAt time.Time                        `json:"completedAt"`
	Notes       []string                         `json:"notes"`
	Reconcile   queries.RegistrarReconcileResult `json:"reconcile"`
}

// ReconcileRegistrars refreshes the directory of IANA registrars and
// reconciles the registrars that have an IANA ID against it (ADR 0028,
// decision 7), through one activity. It records what IANA says about each
// accreditation, reports changed names as proposals and opens a
// termination case for a new termination. It creates no registrar and
// changes no registrar's status. The run fails, and is retried, when the
// directory could not be refreshed or a registrar could not be reconciled.
func ReconcileRegistrars(ctx workflow.Context, params ReconcileRegistrarsParams) (ReconcileRegistrarsResult, error) {
	logger := workflow.GetLogger(ctx)
	result := ReconcileRegistrarsResult{StartedAt: workflow.Now(ctx), Notes: []string{}}

	if err := workflow.SetQueryHandler(ctx, "progress", func() (ReconcileRegistrarsResult, error) { return result, nil }); err != nil {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Failed to register query handler: "+err.Error())
		return result, err
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// One download of up to two minutes, the replace, then one read and
		// at most one small transaction a registrar; the activity
		// heartbeats every 30 seconds while it runs.
		StartToCloseTimeout: 15 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			// Slow to retry on purpose: IANA's registry is a public service
			// and a directory a few hours older costs nothing.
			InitialInterval:    5 * time.Minute,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Hour,
			MaximumAttempts:    3,
		},
	})

	err := workflow.ExecuteActivity(ctx, "ReconcileRegistrars", getWorkflowID(ctx)).Get(ctx, &result.Reconcile)
	result.CompletedAt = workflow.Now(ctx)
	if err != nil {
		logger.Error("Registrar reconcile failed", "error", err)
		result.Notes = append(result.Notes, "Registrar reconcile failed: "+err.Error())
		return result, err
	}

	r := result.Reconcile
	if r.DirectoryNote != "" {
		result.Notes = append(result.Notes, r.DirectoryNote)
	}
	result.Notes = append(result.Notes, fmt.Sprintf(
		"%d registrars compared with %d directory entries: %d IANA status changes, %d name proposals, %d terminations, %d not in the directory",
		r.Registrars, r.DirectoryEntries, len(r.StatusChanges), len(r.NameProposals), len(r.Terminations), len(r.NotInDirectory)))
	if len(r.Terminations) > 0 {
		result.Notes = append(result.Notes, "A termination opened a case and locked nothing: record where the domains go once ICANN names the gaining registrar")
	}
	return result, nil
}
