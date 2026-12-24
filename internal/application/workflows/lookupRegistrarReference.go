package workflows

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// LookupRegistrarReferenceParams is the input of the
// LookupRegistrarReference workflow.
type LookupRegistrarReferenceParams struct {
	// GurID is the registrar's IANA ID.
	GurID int `json:"gurId"`
	// Force asks for a lookup that is not due; the hour between two
	// lookups of one registrar still holds.
	Force bool `json:"force"`
}

// LookupRegistrarReferenceResult is the structured output of the
// LookupRegistrarReference workflow.
type LookupRegistrarReferenceResult struct {
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	GurID       int       `json:"gurId"`
	// Outcome is refreshed, skipped (the stored lookup is not due),
	// disabled (the installation lets a lookup ask nothing) or failed.
	Outcome string     `json:"outcome"`
	DueAt   *time.Time `json:"dueAt,omitempty"`
	// Answers is what each service did, by service.
	Answers []LookupRegistrarReferenceAnswer `json:"answers"`
	Notes   []string                         `json:"notes"`
}

// LookupRegistrarReferenceAnswer is one service's outcome in the result. The
// facts themselves are in the stored lookup, not in workflow history.
type LookupRegistrarReferenceAnswer struct {
	Source   string `json:"source"`
	Outcome  string `json:"outcome"`
	Verified bool   `json:"verified"`
	Detail   string `json:"detail,omitempty"`
}

// LookupRegistrarReferenceTypeName is the Temporal type name the workflow
// is registered under: its function name. A process that registers no
// workflows (the API) starts it by this name.
const LookupRegistrarReferenceTypeName = "LookupRegistrarReference"

// LookupRegistrarReferenceWorkflowID is the ID under which a registrar's
// lookup runs. One ID per registrar, so that a second request for the same
// registrar while one runs joins it instead of asking the services twice.
func LookupRegistrarReferenceWorkflowID(gurID int) string {
	return fmt.Sprintf("lookup-registrar-%d", gurID)
}

// LookupRegistrarReference asks three public services about one registrar
// (ADR 0027, "What is asked about one registrar") in one activity, and
// stores what they say for the onboarding form to suggest from. It is
// started for one registrar when an administrator asks; no schedule runs
// it. A service that fails is recorded and does not fail the run.
func LookupRegistrarReference(ctx workflow.Context, params LookupRegistrarReferenceParams) (LookupRegistrarReferenceResult, error) {
	logger := workflow.GetLogger(ctx)
	result := LookupRegistrarReferenceResult{StartedAt: workflow.Now(ctx), GurID: params.GurID, Answers: []LookupRegistrarReferenceAnswer{}}

	if err := workflow.SetQueryHandler(ctx, "progress", func() (LookupRegistrarReferenceResult, error) { return result, nil }); err != nil {
		result.CompletedAt = workflow.Now(ctx)
		result.Outcome = queries.ReferenceFailed
		result.Notes = append(result.Notes, "Failed to register query handler: "+err.Error())
		return result, err
	}

	activityCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// At most four requests of twenty seconds each, a second apart.
		StartToCloseTimeout: 3 * time.Minute,
		HeartbeatTimeout:    2 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			// Only the store or the worker failing is retried: a service
			// that does not answer is an answer of the lookup.
			InitialInterval:    10 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Minute,
			MaximumAttempts:    3,
		},
	})

	var refreshed queries.RegistrarLookupRefresh
	if err := workflow.ExecuteActivity(activityCtx, "LookupRegistrar", getWorkflowID(ctx), params.GurID, params.Force).Get(ctx, &refreshed); err != nil {
		logger.Error("Registrar lookup failed", "gurID", params.GurID, "error", err)
		result.CompletedAt = workflow.Now(ctx)
		result.Outcome = queries.ReferenceFailed
		result.Notes = append(result.Notes, "Registrar lookup failed: "+err.Error())
		return result, err
	}

	result.Outcome, result.DueAt = refreshed.Outcome, refreshed.DueAt
	if refreshed.Lookup != nil {
		answered := 0
		for _, a := range refreshed.Lookup.Answers {
			result.Answers = append(result.Answers, LookupRegistrarReferenceAnswer{Source: a.Source, Outcome: a.Outcome, Verified: a.Verified, Detail: a.Detail})
			if a.Outcome == entities.RegistrarLookupAnswered {
				answered++
			}
		}
		result.Notes = append(result.Notes, fmt.Sprintf("%d of %d services answered about the registrar", answered, len(refreshed.Lookup.Answers)))
	}
	switch refreshed.Outcome {
	case queries.ReferenceSkipped:
		result.Notes = append(result.Notes, "The stored lookup is not due yet; nothing was asked")
	case queries.ReferenceDisabled:
		result.Notes = append(result.Notes, "The installation lets a lookup ask no service (REGISTRAR_LOOKUP_RDAP and REGISTRAR_LOOKUP_WHOIS_SERVER are off)")
	}
	result.CompletedAt = workflow.Now(ctx)
	return result, nil
}
