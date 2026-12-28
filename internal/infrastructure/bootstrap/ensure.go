// Package bootstrap provides self-healing startup routines for Temporal
// infrastructure. It ensures all required schedules exist on every deploy,
// eliminating the need for manual CLI commands or init containers.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

// scheduleSpec defines a schedule to be ensured on startup.
type scheduleSpec struct {
	ID            string        // Deterministic, fixed ID — makes Create idempotent
	Workflow      interface{}   // Workflow type name (string) or function reference; see scheduleDrifted
	Queue         string        // Task queue to run on
	Interval      time.Duration // How often to run
	Offset        time.Duration // Offset within the interval
	Args          []interface{} // Workflow arguments (nil for zero-param)
	CatchupWindow time.Duration // How far back to catch up after an outage
	Note          string        // Human-readable description shown in Temporal UI
}

// Options carries the schedule settings that come from configuration. The
// composition root reads them (INV-17).
type Options struct {
	// EscrowIntakeSweepInterval is how often escrow-intake-sweep runs; see
	// config.EscrowIntakeSweepInterval.
	EscrowIntakeSweepInterval time.Duration
	// TMCHRefreshInterval is how often refresh-tmch runs; see config.LoadTMCH.
	TMCHRefreshInterval time.Duration
	// ReferenceRefreshInterval is how often refresh-reference-data runs; see
	// config.LoadReference.
	ReferenceRefreshInterval time.Duration
	// RegistryReportsInterval is how often refresh-registry-reports runs;
	// see config.LoadReference.
	RegistryReportsInterval time.Duration
}

// desiredSchedules returns the canonical list of schedules that must exist.
// This is the single source of truth — add schedules here. A schedule taken off
// this list is not deleted from Temporal by its absence: add its ID to
// retiredSchedules in the same change, or it keeps firing.
func desiredSchedules(opts Options) []scheduleSpec {
	sweep := opts.EscrowIntakeSweepInterval
	return []scheduleSpec{
		{
			ID:            "expiry-loop",
			Workflow:      workflows.ExpiryLoop,
			Queue:         temporal.QueueLifecycle,
			Interval:      time.Hour,
			Offset:        0,
			Args:          []interface{}{workflows.ExpiryLoopParams{}},
			CatchupWindow: time.Hour,
			Note:          "Expires domains hourly — managed by bootstrap",
		},
		{
			ID:            "purge-loop",
			Workflow:      workflows.PurgeLoop,
			Queue:         temporal.QueueLifecycle,
			Interval:      time.Hour,
			Offset:        30 * time.Minute,
			Args:          []interface{}{workflows.PurgeLoopParams{}},
			CatchupWindow: time.Hour,
			Note:          "Purges redeemed domains hourly — managed by bootstrap",
		},
		{
			ID:            "restore-loop",
			Workflow:      workflows.RestoreTypeName,
			Queue:         temporal.QueueLifecycle,
			Interval:      time.Hour,
			Offset:        45 * time.Minute,
			Args:          []interface{}{workflows.RestoreLoopParams{}},
			CatchupWindow: time.Hour,
			Note:          "Reverts lapsed restores every hour — managed by bootstrap",
		},
		{
			ID:            "transfer-approval-loop",
			Workflow:      workflows.TransferApprovalLoop,
			Queue:         temporal.QueueLifecycle,
			Interval:      time.Hour,
			Offset:        15 * time.Minute,
			Args:          []interface{}{workflows.TransferApprovalLoopParams{}},
			CatchupWindow: time.Hour,
			Note:          "Approves transfers unanswered by the end of their pending transfer period, hourly — managed by bootstrap",
		},
		{
			ID:            "reconcile-registrars",
			Workflow:      workflows.ReconcileRegistrars,
			Queue:         temporal.QueueScheduled,
			Interval:      24 * time.Hour,
			Offset:        2 * time.Hour,
			Args:          []interface{}{workflows.ReconcileRegistrarsParams{}},
			CatchupWindow: 24 * time.Hour,
			Note:          "Refreshes the IANA registrar directory and reconciles registrars against it daily (ADR 0028) — managed by bootstrap",
		},
		{
			ID:            "refresh-tmch",
			Workflow:      workflows.RefreshTMCH,
			Queue:         temporal.QueueScheduled,
			Interval:      opts.TMCHRefreshInterval,
			Offset:        0,
			Args:          []interface{}{workflows.RefreshTMCHParams{}},
			CatchupWindow: opts.TMCHRefreshInterval,
			Note:          "Refreshes the TMCH CA bundle, SMD revocation list and DNL list (ADR 0024 §4) — managed by bootstrap",
		},
		{
			ID:            "refresh-host-names",
			Workflow:      workflows.RefreshHostNames,
			Queue:         temporal.QueueScheduled,
			Interval:      24 * time.Hour,
			Offset:        7 * time.Hour,
			Args:          []interface{}{workflows.RefreshHostNamesParams{}},
			CatchupWindow: 24 * time.Hour,
			Note:          "Counts registrars and domains per host name daily at 07:00 UTC (ADR 0034) — managed by bootstrap",
		},
		{
			ID:            "refresh-reference-data",
			Workflow:      workflows.RefreshReferenceData,
			Queue:         temporal.QueueScheduled,
			Interval:      opts.ReferenceRefreshInterval,
			Offset:        3 * time.Hour,
			Args:          []interface{}{workflows.RefreshReferenceDataParams{}},
			CatchupWindow: opts.ReferenceRefreshInterval,
			Note:          "Refreshes the ICANN and IANA reference data used for suggestions (ADR 0027) — managed by bootstrap",
		},
		{
			ID:            "refresh-registry-reports",
			Workflow:      workflows.RefreshRegistryReports,
			Queue:         temporal.QueueScheduled,
			Interval:      opts.RegistryReportsInterval,
			Offset:        5 * time.Hour,
			Args:          []interface{}{workflows.RefreshRegistryReportsParams{}},
			CatchupWindow: opts.RegistryReportsInterval,
			Note:          "Fetches ICANN's monthly registry reports that are due, ten seconds apart (ADR 0029) — managed by bootstrap",
		},
		{
			ID:            "update-fx",
			Workflow:      workflows.UpdateFX,
			Queue:         temporal.QueueFastOps,
			Interval:      24 * time.Hour,
			Offset:        18 * time.Hour, // 18:00 UTC — after the ECB reference publication (~14:15 UTC)
			Args:          []interface{}{workflows.UpdateFXParams{}},
			CatchupWindow: 24 * time.Hour,
			Note:          "Updates FX rates daily from Frankfurter at 18:00 UTC — managed by bootstrap",
		},
		{
			ID:            "sync-spec5",
			Workflow:      workflows.SyncSpec5TypeName,
			Queue:         temporal.QueueScheduled,
			Interval:      24 * time.Hour,
			Offset:        4 * time.Hour,
			CatchupWindow: 24 * time.Hour,
			Note:          "Syncs Spec5 XML daily — managed by bootstrap",
		},
		{
			ID:            "event-relay",
			Workflow:      workflows.EventRelay,
			Queue:         temporal.QueueScheduled,
			Interval:      5 * time.Minute,
			Offset:        0,
			Args:          []interface{}{workflows.EventRelayParams{}},
			CatchupWindow: 5 * time.Minute,
			Note:          "Archives events to S3 every 5 minutes — managed by bootstrap",
		},
		{
			ID:            "event-prune",
			Workflow:      workflows.EventPrune,
			Queue:         temporal.QueueScheduled,
			Interval:      24 * time.Hour,
			Offset:        6 * time.Hour,
			Args:          []interface{}{workflows.EventPruneParams{}},
			CatchupWindow: 24 * time.Hour,
			Note:          "Prunes archived events daily — managed by bootstrap",
		},
		{
			// Always registered: ESCROW_INTAKE_SFTP_ENABLED gates the work inside
			// the sweep, so turning intake off needs no schedule deletion.
			ID:            "escrow-intake-sweep",
			Workflow:      workflows.EscrowIntakeSweepTypeName,
			Queue:         temporal.QueueScheduled,
			Interval:      sweep,
			Offset:        0,
			Args:          []interface{}{workflows.EscrowIntakeSweepParams{}},
			CatchupWindow: sweep,
			Note:          "Starts validation of escrow deposits received over sFTP — managed by bootstrap",
		},
	}
}

// retiredSchedule names a schedule that an earlier release created and that
// must no longer exist.
type retiredSchedule struct {
	ID string // The schedule ID as it was created
	// TerminateRuns ends the runs the schedule left behind. Set it when the
	// workflow type is no longer registered on any worker: such a run can never
	// make progress and retries its first workflow task until it is terminated.
	// Leave it unset when the type still exists, so a run in flight completes.
	TerminateRuns bool
	Reason        string // Why it was retired; recorded on a terminated run
}

// retiredSchedules returns the schedules that earlier releases created and that
// are deleted on startup wherever they still exist. Temporal keeps a schedule
// until it is deleted, so dropping one from desiredSchedules is not enough.
// Entries stay here for good: an environment that skipped releases still has to
// be cleaned, and an ID on this list must never be reused for a new schedule
// (Test_retiredSchedules_NotDesired).
func retiredSchedules() []retiredSchedule {
	const renamed = "renamed when the dominos- prefix was dropped from schedule IDs"
	// dominos-restore-workflow fired the type "RestoreWorkflow", which workers
	// have registered only as "Restore" since the Workflow suffix was dropped
	// from type names: its runs are as stuck as SyncRegistrars ones.
	const syncGone = "the SyncRegistrars workflow was replaced by reconcile-registrars (ADR 0028)"
	return []retiredSchedule{
		{ID: "sync-registrars", TerminateRuns: true, Reason: syncGone},
		{ID: "dominos-sync-registrars", TerminateRuns: true, Reason: syncGone},
		{ID: "dominos-expiry-loop", Reason: renamed},
		{ID: "dominos-purge-loop", Reason: renamed},
		{ID: "dominos-restore-workflow", TerminateRuns: true, Reason: renamed},
		{ID: "dominos-update-fx", Reason: renamed},
	}
}

// EnsureTemporalInfrastructure is a self-healing startup routine that ensures
// all required Temporal schedules exist with the correct configuration. It is
// idempotent — safe to call on every deploy.
//
// Behavior:
//   - If a schedule does not exist, it is created.
//   - If a schedule exists but its configuration has drifted from the desired
//     state, it is updated to match.
//   - If a schedule already matches, it is silently skipped.
//   - If a schedule on the retired list still exists, it is deleted, and the
//     runs it left behind are terminated when their workflow type is gone.
//
// Call this once at worker startup, after the Temporal client is connected.
func EnsureTemporalInfrastructure(c client.Client, opts Options) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schedules := desiredSchedules(opts)
	created, updated, upToDate := 0, 0, 0

	for _, spec := range schedules {
		action, err := ensureSchedule(ctx, c, spec)
		if err != nil {
			log.Printf("[infra] WARNING: failed to ensure schedule %q: %v", spec.ID, err)
			continue
		}
		switch action {
		case scheduleCreated:
			created++
		case scheduleUpdated:
			updated++
		case scheduleUpToDate:
			upToDate++
		}
	}

	retired := 0
	for _, r := range retiredSchedules() {
		deleted, err := retireSchedule(ctx, c, r)
		if err != nil {
			log.Printf("[infra] WARNING: failed to retire schedule %q: %v", r.ID, err)
			continue
		}
		if deleted {
			retired++
		}
	}

	log.Printf("[infra] Schedule reconciliation complete: %d created, %d updated, %d up-to-date (total: %d), %d retired",
		created, updated, upToDate, len(schedules), retired)
}

// retireSchedule deletes a retired schedule if it still exists and reports
// whether it did. A schedule that is already gone is the expected case and is
// not an error.
//
// Runs are terminated before the schedule is deleted: the schedule is the only
// record of which runs it started, so if a termination fails the schedule is
// left in place and the next startup tries again. It is paused first, so that
// it cannot start a run between the moment its runs are read and the moment it
// is deleted; a schedule left paused by a failure here starts nothing more.
func retireSchedule(ctx context.Context, c client.Client, r retiredSchedule) (bool, error) {
	handle := c.ScheduleClient().GetHandle(ctx, r.ID)
	if r.TerminateRuns {
		err := handle.Pause(ctx, client.SchedulePauseOptions{Note: "retired: " + r.Reason})
		if isNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("pause retired schedule %q: %w", r.ID, err)
		}
	}
	desc, err := handle.Describe(ctx)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("describe retired schedule %q: %w", r.ID, err)
	}

	if r.TerminateRuns {
		for _, run := range desc.Info.RunningWorkflows {
			// No run ID: terminate whatever run of this workflow ID is current.
			err := c.TerminateWorkflow(ctx, run.WorkflowID, "", "schedule "+r.ID+" retired: "+r.Reason)
			if err != nil && !isNotFound(err) {
				return false, fmt.Errorf("terminate run %q of retired schedule %q: %w", run.WorkflowID, r.ID, err)
			}
			if err == nil {
				log.Printf("[infra] Terminated run %q of retired schedule %q", run.WorkflowID, r.ID)
			}
		}
	}

	if err := handle.Delete(ctx); err != nil && !isNotFound(err) {
		return false, fmt.Errorf("delete retired schedule %q: %w", r.ID, err)
	}
	log.Printf("[infra] Schedule %q deleted (retired: %s)", r.ID, r.Reason)
	return true, nil
}

// isNotFound reports whether err is Temporal's NotFound.
func isNotFound(err error) bool {
	var notFound *serviceerror.NotFound
	return errors.As(err, &notFound)
}

type scheduleAction int

const (
	scheduleCreated  scheduleAction = iota
	scheduleUpdated  scheduleAction = iota
	scheduleUpToDate scheduleAction = iota
)

// buildScheduleOptions returns the ScheduleOptions for a given spec.
func buildScheduleOptions(spec scheduleSpec) client.ScheduleOptions {
	return client.ScheduleOptions{
		ID: spec.ID,
		Spec: client.ScheduleSpec{
			Intervals: []client.ScheduleIntervalSpec{
				{
					Every:  spec.Interval,
					Offset: spec.Offset,
				},
			},
		},
		Action: &client.ScheduleWorkflowAction{
			ID:        spec.ID + "-run",
			Workflow:  spec.Workflow,
			Args:      spec.Args,
			TaskQueue: spec.Queue,
		},
		Overlap:       enumspb.SCHEDULE_OVERLAP_POLICY_SKIP,
		CatchupWindow: spec.CatchupWindow,
		Note:          spec.Note,
	}
}

// ensureSchedule creates a schedule if it doesn't exist, or updates it if the
// configuration has drifted from the desired state.
func ensureSchedule(ctx context.Context, c client.Client, spec scheduleSpec) (scheduleAction, error) {
	opts := buildScheduleOptions(spec)

	_, err := c.ScheduleClient().Create(ctx, opts)
	if err == nil {
		log.Printf("[infra] Schedule %q created (every %s, offset %s, queue %s)",
			spec.ID, spec.Interval, spec.Offset, spec.Queue)
		return scheduleCreated, nil
	}

	// "Already exists" is the expected case on subsequent startups.
	// The SDK may return either serviceerror.AlreadyExists (gRPC-level) or
	// ErrScheduleAlreadyRunning (SDK-level, from go.temporal.io/sdk/internal)
	// depending on the code path. We check for both.
	var alreadyExists *serviceerror.AlreadyExists
	isAlreadyExists := errors.As(err, &alreadyExists) ||
		strings.Contains(err.Error(), "already registered")
	if !isAlreadyExists {
		return 0, fmt.Errorf("create schedule %q: %w", spec.ID, err)
	}

	// Schedule exists — check for drift and update if needed.
	handle := c.ScheduleClient().GetHandle(ctx, spec.ID)
	desc, descErr := handle.Describe(ctx)
	if descErr != nil {
		return 0, fmt.Errorf("describe schedule %q for drift check: %w", spec.ID, descErr)
	}

	if !scheduleDrifted(*desc, spec) {
		log.Printf("[infra] Schedule %q is up to date — skipping", spec.ID)
		return scheduleUpToDate, nil
	}

	// Update the schedule to match the desired state.
	updateErr := handle.Update(ctx, client.ScheduleUpdateOptions{
		DoUpdate: func(input client.ScheduleUpdateInput) (*client.ScheduleUpdate, error) {
			// Replace the schedule spec and policies with our desired state.
			input.Description.Schedule.Spec = &client.ScheduleSpec{
				Intervals: []client.ScheduleIntervalSpec{
					{
						Every:  spec.Interval,
						Offset: spec.Offset,
					},
				},
			}
			input.Description.Schedule.Policy = &client.SchedulePolicies{
				Overlap:       enumspb.SCHEDULE_OVERLAP_POLICY_SKIP,
				CatchupWindow: spec.CatchupWindow,
			}
			input.Description.Schedule.State = &client.ScheduleState{
				Note: spec.Note,
			}
			// Repoint the action at the desired workflow type. The persisted
			// action keeps the type it was created with, so a renamed workflow
			// would otherwise keep firing under its old name. Args stay as the
			// SDK returned them (already-encoded payloads).
			if name, ok := spec.Workflow.(string); ok {
				if action, ok := input.Description.Schedule.Action.(*client.ScheduleWorkflowAction); ok {
					action.Workflow = name
				}
			}
			return &client.ScheduleUpdate{
				Schedule: &input.Description.Schedule,
			}, nil
		},
	})
	if updateErr != nil {
		return 0, fmt.Errorf("update drifted schedule %q: %w", spec.ID, updateErr)
	}

	log.Printf("[infra] Schedule %q updated (drift detected — reconciled to desired state)", spec.ID)
	return scheduleUpdated, nil
}

// scheduleDrifted returns true if the existing schedule's configuration differs
// from the desired spec. Only checks the fields we manage.
func scheduleDrifted(desc client.ScheduleDescription, spec scheduleSpec) bool {
	sched := desc.Schedule

	// Check interval
	if sched.Spec != nil && len(sched.Spec.Intervals) > 0 {
		interval := sched.Spec.Intervals[0]
		if interval.Every != spec.Interval || interval.Offset != spec.Offset {
			return true
		}
	} else {
		// No spec or intervals means drift
		return true
	}

	// Check workflow action (task queue, workflow ID pattern)
	if action, ok := sched.Action.(*client.ScheduleWorkflowAction); ok {
		if action.TaskQueue != spec.Queue {
			log.Printf("[infra] Schedule %q task queue drifted: have %q, want %q", spec.ID, action.TaskQueue, spec.Queue)
			return true
		}

		// Check workflow type. Describe returns it as a string. Specs that hold
		// a function reference are skipped: those workflows register under
		// their function name, which has never changed.
		if want, ok := spec.Workflow.(string); ok {
			if have, _ := action.Workflow.(string); have != want {
				log.Printf("[infra] Schedule %q workflow type drifted: have %q, want %q", spec.ID, have, want)
				return true
			}
		}
	}

	// Check overlap policy
	if sched.Policy != nil {
		if sched.Policy.Overlap != enumspb.SCHEDULE_OVERLAP_POLICY_SKIP {
			return true
		}
		if sched.Policy.CatchupWindow != spec.CatchupWindow {
			return true
		}
	} else {
		// No policy means drift — we want explicit policies
		return true
	}

	// Check note
	if sched.State != nil {
		if sched.State.Note != spec.Note {
			return true
		}
	} else {
		return true
	}

	return false
}
