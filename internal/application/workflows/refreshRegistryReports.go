package workflows

import (
	"fmt"
	"strings"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RegistryReportsIncompleteErrorType is the type of the error a run ends
// with when a request failed or a file was refused.
const RegistryReportsIncompleteErrorType = "RegistryReportsIncomplete"

// registryReportsBrokenMax is how many activities in a row may end in an
// error before the run stops.
const registryReportsBrokenMax = 3

// RefreshRegistryReportsParams is the input of the RefreshRegistryReports
// workflow. The schedule starts it with zero values, which asks for what
// is due for the TLDs that are followed. A backfill names the TLDs and the
// months, both ends included, and may name the kinds of report.
type RefreshRegistryReportsParams struct {
	TLDs []string `json:"tlds,omitempty"`
	// Kinds are the kinds of report a backfill asks for: "transactions",
	// "activity". Both when empty.
	Kinds []string `json:"kinds,omitempty"`
	// From and To are months, "2026-07" or "202607". To is From when
	// empty. From may be "earliest": each TLD is asked for from the month
	// it was delegated, up to To or the last month that has ended.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// RefreshRegistryReportsResult is the structured output of the
// RefreshRegistryReports workflow.
type RefreshRegistryReportsResult struct {
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	// Published and Quarantined count the versions this run stored.
	Published   int `json:"published"`
	Quarantined int `json:"quarantined"`
	// Unchanged counts the reports whose bytes were stored already.
	Unchanged int `json:"unchanged"`
	// NotPublished counts the months ICANN does not have yet.
	NotPublished int `json:"notPublished"`
	Refused      int `json:"refused"`
	Failed       int `json:"failed"`
	// Skipped counts the reports of a scheduled run that were not asked
	// for because an earlier month of the TLD's report of that kind was
	// not stored: not published yet, failed or refused. They are counted
	// and not listed.
	Skipped int `json:"skipped"`
	// Reports are the reports asked for, in order.
	Reports []queries.RegistryReportRefresh `json:"reports"`
	Notes   []string                        `json:"notes"`
}

// RefreshRegistryReports fetches ICANN's monthly registry reports, the
// per-registrar transactions report and the registry functions activity
// report, and stores them as versioned files (ADR 0029 decisions 4 and 8). One
// activity says which reports to ask for; then one activity per report
// asks for it and stores what it gets, one after the other. The spacing
// between two requests is kept by the activity, not here: it holds the
// installation's turn to ask through the request and the crawl delay after
// it, so two runs at once are spaced like one.
//
// A month that is not published yet, a request that fails and a file that
// is refused each leave what is published as it is and do not stop the
// reports after them. The run fails at the end when a request failed or a
// file was refused, so that someone looks.
func RefreshRegistryReports(ctx workflow.Context, params RefreshRegistryReportsParams) (RefreshRegistryReportsResult, error) {
	logger := workflow.GetLogger(ctx)
	result := RefreshRegistryReportsResult{StartedAt: workflow.Now(ctx), Reports: []queries.RegistryReportRefresh{}}

	if err := workflow.SetQueryHandler(ctx, "progress", func() (RefreshRegistryReportsResult, error) { return result, nil }); err != nil {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Failed to register query handler: "+err.Error())
		return result, err
	}

	planCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// Reads of the database only; no request is made.
		StartToCloseTimeout: 2 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    30 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    10 * time.Minute,
			MaximumAttempts:    3,
		},
	})
	var plan queries.RegistryReportPlan
	selection := queries.RegistryReportSelection{TLDs: params.TLDs, Kinds: params.Kinds, From: params.From, To: params.To}
	if err := workflow.ExecuteActivity(planCtx, "PlanRegistryReports", getWorkflowID(ctx), selection).Get(ctx, &plan); err != nil {
		logger.Error("Planning the registry reports failed", "error", err)
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "Planning failed: "+err.Error())
		return result, err
	}
	if !plan.Enabled {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "The registry reports are turned off for this installation (ICANN_REGISTRY_REPORTS_URL=off); nothing was asked for")
		return result, nil
	}
	if len(plan.Reports) == 0 {
		result.CompletedAt = workflow.Now(ctx)
		result.Notes = append(result.Notes, "No report is due: a TLD is followed once a backfill has stored a report for it")
		return result, nil
	}

	fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		// The wait for the installation's turn (another run may hold it),
		// one download of up to two minutes, the store, and the crawl
		// delay of up to five minutes after the request. The activity
		// heartbeats every 30 seconds.
		StartToCloseTimeout: 30 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			// Retried only when the database could not be reached; a
			// publisher that fails is an outcome, not an error. Slow on
			// purpose, and never sooner than the longest crawl delay.
			InitialInterval:    entities.RegistryReportFetchSpacingMax,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Hour,
			MaximumAttempts:    3,
		},
	})

	// stopped holds the reports of a scheduled run, by TLD and kind, for
	// which a month was not stored: their later months are not asked for.
	// The next run asks only for the months after the latest one stored of
	// that kind, so going on past a month that failed would leave it
	// behind for good. One kind stopping does not stop the other.
	stopped := map[string]bool{}
	// storedOf holds the reports, by TLD and kind, of which this run found
	// a month at ICANN. Until then a report marked Leading (nothing of its
	// kind is stored for the TLD) that ICANN does not have, or that is
	// refused, does not stop the months after it: the next run would start
	// at the same month, and the kind would never get past it. A request
	// that failed still stops it, since that month may be there next time.
	storedOf := map[string]bool{}
	var problems []string
	// broken counts the activities in a row that ended in an error, which
	// is the database being out of reach and not the publisher: the run
	// stops then, since every report after would wait as long to fail.
	broken := 0
	for _, ref := range plan.Reports {
		series := ref.TLD + " " + ref.ReportKind()
		if broken == registryReportsBrokenMax {
			problems = append(problems, fmt.Sprintf("stopped before %s: %d reports in a row could not be dealt with", ref, broken))
			break
		}
		if plan.StopAtUnpublished && stopped[series] {
			result.Skipped++
			continue
		}
		var fetched queries.RegistryReportRefresh
		if err := workflow.ExecuteActivity(fetchCtx, "FetchRegistryReport", getWorkflowID(ctx), ref).Get(ctx, &fetched); err != nil {
			if temporal.IsCanceledError(err) {
				result.CompletedAt = workflow.Now(ctx)
				result.Notes = append(result.Notes, "Cancelled before "+ref.String())
				return result, err
			}
			logger.Error("Fetching a registry report failed", "tld", ref.TLD, "kind", ref.ReportKind(), "month", ref.Month.String(), "error", err)
			fetched = queries.RegistryReportRefresh{TLD: ref.TLD, Month: ref.Month, Kind: ref.ReportKind(), Outcome: queries.RegistryReportFailed, Error: err.Error()}
			broken++
		} else {
			broken = 0
		}
		result.Reports = append(result.Reports, fetched)
		switch fetched.Outcome {
		case queries.RegistryReportPublished:
			result.Published++
			storedOf[series] = true
			if fetched.SupersededVersion > 0 {
				result.Notes = append(result.Notes, fmt.Sprintf("%s: version %d takes the place of version %d", ref, fetched.Version, fetched.SupersededVersion))
			}
		case queries.RegistryReportQuarantined:
			result.Quarantined++
			storedOf[series] = true
			result.Notes = append(result.Notes, fmt.Sprintf("%s: version %d is quarantined: %s", ref, fetched.Version, strings.Join(fetched.Problems, "; ")))
		case queries.RegistryReportUnchanged:
			result.Unchanged++
			storedOf[series] = true
			if fetched.State != entities.RegistryReportFilePublished {
				result.Notes = append(result.Notes, fmt.Sprintf("%s: ICANN still has the bytes of version %d, which is %s", ref, fetched.Version, fetched.State))
			}
		case queries.RegistryReportNotPublished:
			result.NotPublished++
			stopped[series] = !ref.Leading || storedOf[series]
		case queries.RegistryReportRefused:
			result.Refused++
			stopped[series] = !ref.Leading || storedOf[series]
			problems = append(problems, fmt.Sprintf("%s refused: %s", ref, fetched.Error))
		default:
			result.Failed++
			stopped[series] = true
			problems = append(problems, fmt.Sprintf("%s failed: %s", ref, fetched.Error))
		}
	}

	result.CompletedAt = workflow.Now(ctx)
	result.Notes = append(result.Notes, problems...)
	result.Notes = append(result.Notes, fmt.Sprintf("%d reports asked for of %d: %d published, %d quarantined, %d unchanged, %d not published yet, %d refused, %d failed; %d left out behind a month that was not stored",
		len(result.Reports), len(plan.Reports), result.Published, result.Quarantined, result.Unchanged, result.NotPublished, result.Refused, result.Failed, result.Skipped))
	if len(problems) > 0 {
		shown := problems
		if len(shown) > 5 {
			shown = shown[:5]
		}
		return result, temporal.NewApplicationError(
			fmt.Sprintf("%d registry reports failed or were refused, of %d asked for; what was published stands: %s", result.Failed+result.Refused, len(result.Reports), strings.Join(shown, " | ")),
			RegistryReportsIncompleteErrorType)
	}
	return result, nil
}
