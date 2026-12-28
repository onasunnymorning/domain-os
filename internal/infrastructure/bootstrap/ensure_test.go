package bootstrap

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

func Test_desiredSchedules_AllDefined(t *testing.T) {
	specs := desiredSchedules(testOptions)

	// We must have exactly 14 schedules.
	require.Len(t, specs, 14, "expected 14 schedules in desiredSchedules()")

	// Map by ID for easy lookup
	byID := make(map[string]scheduleSpec, len(specs))
	for _, s := range specs {
		byID[s.ID] = s
	}

	t.Run("expiry-loop", func(t *testing.T) {
		s, ok := byID["expiry-loop"]
		require.True(t, ok, "missing schedule expiry-loop")
		assert.Equal(t, temporal.QueueLifecycle, s.Queue)
		assert.Equal(t, time.Hour, s.Interval)
		assert.Equal(t, time.Duration(0), s.Offset)
		assert.Equal(t, time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.ExpiryLoopParams)
		assert.True(t, ok, "ExpiryLoop args should be ExpiryLoopParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("refresh-tmch", func(t *testing.T) {
		s, ok := byID["refresh-tmch"]
		require.True(t, ok, "missing schedule refresh-tmch")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, testOptions.TMCHRefreshInterval, s.Interval)
		assert.Equal(t, testOptions.TMCHRefreshInterval, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.RefreshTMCHParams)
		assert.True(t, ok, "RefreshTMCH args should be RefreshTMCHParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("refresh-host-names", func(t *testing.T) {
		s, ok := byID["refresh-host-names"]
		require.True(t, ok, "missing schedule refresh-host-names")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, 24*time.Hour, s.Interval)
		assert.Equal(t, 7*time.Hour, s.Offset)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.RefreshHostNamesParams)
		assert.True(t, ok, "RefreshHostNames args should be RefreshHostNamesParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("refresh-reference-data", func(t *testing.T) {
		s, ok := byID["refresh-reference-data"]
		require.True(t, ok, "missing schedule refresh-reference-data")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, testOptions.ReferenceRefreshInterval, s.Interval)
		assert.Equal(t, testOptions.ReferenceRefreshInterval, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.RefreshReferenceDataParams)
		assert.True(t, ok, "RefreshReferenceData args should be RefreshReferenceDataParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("refresh-registry-reports", func(t *testing.T) {
		s, ok := byID["refresh-registry-reports"]
		require.True(t, ok, "missing schedule refresh-registry-reports")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, testOptions.RegistryReportsInterval, s.Interval)
		assert.Equal(t, testOptions.RegistryReportsInterval, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		// Zero values: the scheduled run names nothing and asks for what
		// is due. A backfill is launched by hand.
		assert.Equal(t, workflows.RefreshRegistryReportsParams{}, s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("transfer-approval-loop", func(t *testing.T) {
		s, ok := byID["transfer-approval-loop"]
		require.True(t, ok, "missing schedule transfer-approval-loop")
		assert.Equal(t, temporal.QueueLifecycle, s.Queue)
		assert.Equal(t, time.Hour, s.Interval)
		assert.Equal(t, 15*time.Minute, s.Offset)
		assert.Equal(t, time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.TransferApprovalLoopParams)
		assert.True(t, ok, "TransferApprovalLoop args should be TransferApprovalLoopParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("purge-loop", func(t *testing.T) {
		s, ok := byID["purge-loop"]
		require.True(t, ok, "missing schedule purge-loop")
		assert.Equal(t, temporal.QueueLifecycle, s.Queue)
		assert.Equal(t, time.Hour, s.Interval)
		assert.Equal(t, 30*time.Minute, s.Offset)
		assert.Equal(t, time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.PurgeLoopParams)
		assert.True(t, ok, "PurgeLoop args should be PurgeLoopParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("restore-loop", func(t *testing.T) {
		s, ok := byID["restore-loop"]
		require.True(t, ok, "missing schedule restore-loop")
		assert.Equal(t, workflows.RestoreTypeName, s.Workflow)
		assert.Equal(t, temporal.QueueLifecycle, s.Queue)
		assert.Equal(t, time.Hour, s.Interval)
		assert.Equal(t, 45*time.Minute, s.Offset)
		assert.Equal(t, time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.RestoreLoopParams)
		assert.True(t, ok, "RestoreWorkflow args should be RestoreLoopParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("reconcile-registrars", func(t *testing.T) {
		s, ok := byID["reconcile-registrars"]
		require.True(t, ok, "missing schedule reconcile-registrars")
		_, old := byID["sync-registrars"]
		assert.False(t, old, "sync-registrars was replaced by reconcile-registrars (ADR 0028)")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, 24*time.Hour, s.Interval)
		assert.Equal(t, 2*time.Hour, s.Offset)
		assert.Equal(t, 24*time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.ReconcileRegistrarsParams)
		require.True(t, ok, "ReconcileRegistrars args should be ReconcileRegistrarsParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("update-fx", func(t *testing.T) {
		s, ok := byID["update-fx"]
		require.True(t, ok, "missing schedule update-fx")
		assert.Equal(t, temporal.QueueFastOps, s.Queue)
		assert.Equal(t, 24*time.Hour, s.Interval)
		assert.Equal(t, 18*time.Hour, s.Offset, "runs at 18:00 UTC, after the ECB reference publication")
		assert.Equal(t, 24*time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.UpdateFXParams)
		assert.True(t, ok, "UpdateFX args should be UpdateFXParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("sync-spec5", func(t *testing.T) {
		s, ok := byID["sync-spec5"]
		require.True(t, ok, "missing schedule sync-spec5")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, 24*time.Hour, s.Interval)
		assert.Equal(t, 4*time.Hour, s.Offset)
		assert.Equal(t, 24*time.Hour, s.CatchupWindow)
		assert.Nil(t, s.Args)
		assert.NotEmpty(t, s.Note)
	})

	t.Run("event-relay", func(t *testing.T) {
		s, ok := byID["event-relay"]
		require.True(t, ok, "missing schedule event-relay")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, 5*time.Minute, s.Interval)
		assert.Equal(t, time.Duration(0), s.Offset)
		assert.Equal(t, 5*time.Minute, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.EventRelayParams)
		assert.True(t, ok, "EventRelay args should be EventRelayParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("event-prune", func(t *testing.T) {
		s, ok := byID["event-prune"]
		require.True(t, ok, "missing schedule event-prune")
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, 24*time.Hour, s.Interval)
		assert.Equal(t, 6*time.Hour, s.Offset)
		assert.Equal(t, 24*time.Hour, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.EventPruneParams)
		assert.True(t, ok, "EventPrune args should be EventPruneParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})

	t.Run("escrow-intake-sweep", func(t *testing.T) {
		s, ok := byID["escrow-intake-sweep"]
		require.True(t, ok, "missing schedule escrow-intake-sweep")
		assert.Equal(t, workflows.EscrowIntakeSweepTypeName, s.Workflow)
		assert.Equal(t, temporal.QueueScheduled, s.Queue)
		assert.Equal(t, testOptions.EscrowIntakeSweepInterval, s.Interval)
		assert.Equal(t, s.Interval, s.CatchupWindow)
		require.Len(t, s.Args, 1)
		_, ok = s.Args[0].(workflows.EscrowIntakeSweepParams)
		assert.True(t, ok, "EscrowIntakeSweepWorkflow args should be EscrowIntakeSweepParams, got %T", s.Args[0])
		assert.NotEmpty(t, s.Note)
	})
}

var testOptions = Options{EscrowIntakeSweepInterval: 5 * time.Minute, TMCHRefreshInterval: 6 * time.Hour, ReferenceRefreshInterval: 24 * time.Hour, RegistryReportsInterval: 7 * 24 * time.Hour}

func Test_desiredSchedules_UniqueIDs(t *testing.T) {
	specs := desiredSchedules(testOptions)
	ids := make(map[string]bool, len(specs))
	for _, s := range specs {
		assert.False(t, ids[s.ID], "duplicate schedule ID: %s", s.ID)
		ids[s.ID] = true
	}
}

func Test_buildScheduleOptions(t *testing.T) {
	spec := scheduleSpec{
		ID:            "test-schedule",
		Queue:         "test-queue",
		Interval:      2 * time.Hour,
		Offset:        15 * time.Minute,
		Args:          []interface{}{"arg1"},
		CatchupWindow: 3 * time.Hour,
		Note:          "Test note",
	}

	opts := buildScheduleOptions(spec)

	assert.Equal(t, "test-schedule", opts.ID)
	assert.Equal(t, "Test note", opts.Note)
	assert.Equal(t, 3*time.Hour, opts.CatchupWindow)
	assert.Equal(t, enumspb.SCHEDULE_OVERLAP_POLICY_SKIP, opts.Overlap)

	action, ok := opts.Action.(*client.ScheduleWorkflowAction)
	require.True(t, ok)
	assert.Equal(t, "test-schedule-run", action.ID)
	assert.Equal(t, "test-queue", action.TaskQueue)
	assert.Equal(t, []interface{}{"arg1"}, action.Args)

	require.Len(t, opts.Spec.Intervals, 1)
	assert.Equal(t, 2*time.Hour, opts.Spec.Intervals[0].Every)
	assert.Equal(t, 15*time.Minute, opts.Spec.Intervals[0].Offset)
}

func Test_scheduleDrifted(t *testing.T) {
	spec := scheduleSpec{
		ID:            "test",
		Interval:      time.Hour,
		Offset:        30 * time.Minute,
		CatchupWindow: time.Hour,
		Note:          "Test schedule",
	}

	matchingDesc := client.ScheduleDescription{
		Schedule: client.Schedule{
			Spec: &client.ScheduleSpec{
				Intervals: []client.ScheduleIntervalSpec{
					{Every: time.Hour, Offset: 30 * time.Minute},
				},
			},
			Policy: &client.SchedulePolicies{
				Overlap:       enumspb.SCHEDULE_OVERLAP_POLICY_SKIP,
				CatchupWindow: time.Hour,
			},
			State: &client.ScheduleState{
				Note: "Test schedule",
			},
		},
	}

	t.Run("no drift when matching", func(t *testing.T) {
		assert.False(t, scheduleDrifted(matchingDesc, spec))
	})

	t.Run("drift on interval change", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.Spec = &client.ScheduleSpec{
			Intervals: []client.ScheduleIntervalSpec{
				{Every: 2 * time.Hour, Offset: 30 * time.Minute},
			},
		}
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on offset change", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.Spec = &client.ScheduleSpec{
			Intervals: []client.ScheduleIntervalSpec{
				{Every: time.Hour, Offset: 15 * time.Minute},
			},
		}
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on overlap policy change", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.Policy = &client.SchedulePolicies{
			Overlap:       enumspb.SCHEDULE_OVERLAP_POLICY_BUFFER_ONE,
			CatchupWindow: time.Hour,
		}
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on catchup window change", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.Policy = &client.SchedulePolicies{
			Overlap:       enumspb.SCHEDULE_OVERLAP_POLICY_SKIP,
			CatchupWindow: 24 * time.Hour,
		}
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on note change", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.State = &client.ScheduleState{
			Note: "Different note",
		}
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on nil spec", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.Spec = nil
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on nil policy", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.Policy = nil
		assert.True(t, scheduleDrifted(desc, spec))
	})

	t.Run("drift on nil state", func(t *testing.T) {
		desc := matchingDesc
		desc.Schedule.State = nil
		assert.True(t, scheduleDrifted(desc, spec))
	})
}

func Test_desiredSchedules_RenamedWorkflowsUseTypeNames(t *testing.T) {
	// These workflows are registered under a name without the "Workflow"
	// suffix. A schedule must name that type, not the Go function: the worker's
	// alias does not exist in the process that creates the schedule.
	want := map[string]string{
		"restore-loop":        workflows.RestoreTypeName,
		"sync-spec5":          workflows.SyncSpec5TypeName,
		"escrow-intake-sweep": workflows.EscrowIntakeSweepTypeName,
	}
	got := make(map[string]interface{})
	for _, s := range desiredSchedules(testOptions) {
		got[s.ID] = s.Workflow
	}
	for id, name := range want {
		assert.Equal(t, name, got[id], "schedule %s", id)
	}
}

func Test_scheduleDrifted_WorkflowType(t *testing.T) {
	spec := scheduleSpec{
		ID:            "test",
		Workflow:      "Restore",
		Queue:         "q",
		Interval:      time.Hour,
		CatchupWindow: time.Hour,
		Note:          "n",
	}
	desc := func(workflowType interface{}) client.ScheduleDescription {
		return client.ScheduleDescription{Schedule: client.Schedule{
			Spec:   &client.ScheduleSpec{Intervals: []client.ScheduleIntervalSpec{{Every: time.Hour}}},
			Action: &client.ScheduleWorkflowAction{TaskQueue: "q", Workflow: workflowType},
			Policy: &client.SchedulePolicies{Overlap: enumspb.SCHEDULE_OVERLAP_POLICY_SKIP, CatchupWindow: time.Hour},
			State:  &client.ScheduleState{Note: "n"},
		}}
	}

	assert.False(t, scheduleDrifted(desc("Restore"), spec), "same type is not drift")
	assert.True(t, scheduleDrifted(desc("RestoreWorkflow"), spec), "a schedule still on the old type name must be repointed")

	// Function-reference specs name workflows that were never renamed.
	fnSpec := spec
	fnSpec.Workflow = workflows.ExpiryLoop
	assert.False(t, scheduleDrifted(desc("ExpiryLoop"), fnSpec))
}

// fakeTemporal is the part of the Temporal client retireSchedule uses. The
// embedded interfaces are nil: any other call panics, which is the point.
type fakeTemporal struct {
	client.Client

	schedules    map[string][]string // schedule ID -> workflow IDs of its running runs
	pauseErr     error
	describeErr  error
	terminateErr error
	deleteErr    error

	calls []string // "pause <schedule id>", "terminate <workflow id>" and "delete <schedule id>", in order
}

func (f *fakeTemporal) ScheduleClient() client.ScheduleClient { return &fakeScheduleClient{f: f} }

type fakeScheduleClient struct {
	client.ScheduleClient
	f *fakeTemporal
}

func (c *fakeScheduleClient) GetHandle(_ context.Context, id string) client.ScheduleHandle {
	return &fakeScheduleHandle{f: c.f, id: id}
}

func (f *fakeTemporal) TerminateWorkflow(_ context.Context, workflowID, runID, _ string, _ ...interface{}) error {
	f.calls = append(f.calls, "terminate "+workflowID+" run="+runID)
	return f.terminateErr
}

type fakeScheduleHandle struct {
	client.ScheduleHandle
	f  *fakeTemporal
	id string
}

func (h *fakeScheduleHandle) Pause(context.Context, client.SchedulePauseOptions) error {
	if h.f.pauseErr != nil {
		return h.f.pauseErr
	}
	if _, ok := h.f.schedules[h.id]; !ok {
		return serviceerror.NewNotFound("schedule not found")
	}
	h.f.calls = append(h.f.calls, "pause "+h.id)
	return nil
}

func (h *fakeScheduleHandle) Describe(context.Context) (*client.ScheduleDescription, error) {
	if h.f.describeErr != nil {
		return nil, h.f.describeErr
	}
	running, ok := h.f.schedules[h.id]
	if !ok {
		return nil, serviceerror.NewNotFound("schedule not found")
	}
	desc := &client.ScheduleDescription{}
	for _, id := range running {
		desc.Info.RunningWorkflows = append(desc.Info.RunningWorkflows,
			client.ScheduleWorkflowExecution{WorkflowID: id, FirstExecutionRunID: "first-run"})
	}
	return desc, nil
}

func (h *fakeScheduleHandle) Delete(context.Context) error {
	h.f.calls = append(h.f.calls, "delete "+h.id)
	if h.f.deleteErr != nil {
		return h.f.deleteErr
	}
	delete(h.f.schedules, h.id)
	return nil
}

func Test_retiredSchedules_NotDesired(t *testing.T) {
	desired := make(map[string]bool)
	for _, s := range desiredSchedules(testOptions) {
		desired[s.ID] = true
	}
	seen := make(map[string]bool)
	for _, r := range retiredSchedules() {
		assert.False(t, desired[r.ID], "schedule %s is both desired and retired: startup would create it and then delete it", r.ID)
		assert.False(t, seen[r.ID], "duplicate retired schedule ID: %s", r.ID)
		seen[r.ID] = true
		assert.NotEmpty(t, r.Reason, "retired schedule %s needs a reason", r.ID)
	}
	// The schedule whose workflow type no longer exists: its runs cannot
	// complete, so they must be terminated with it.
	var sync retiredSchedule
	for _, r := range retiredSchedules() {
		if r.ID == "sync-registrars" {
			sync = r
		}
	}
	require.Equal(t, "sync-registrars", sync.ID, "sync-registrars must stay on the retired list (ADR 0028)")
	assert.True(t, sync.TerminateRuns)

	// Every retired schedule whose workflow type no worker registers any more.
	// dominos-restore-workflow fired "RestoreWorkflow", now registered as
	// workflows.RestoreTypeName only.
	for _, r := range retiredSchedules() {
		switch r.ID {
		case "sync-registrars", "dominos-sync-registrars", "dominos-restore-workflow":
			assert.True(t, r.TerminateRuns, "%s starts a type that is no longer registered", r.ID)
		default:
			assert.False(t, r.TerminateRuns, "%s starts a type that still runs; decide deliberately", r.ID)
		}
	}
}

func Test_retireSchedule(t *testing.T) {
	ctx := context.Background()
	gone := retiredSchedule{ID: "sync-registrars", TerminateRuns: true, Reason: "type removed"}
	renamed := retiredSchedule{ID: "dominos-expiry-loop", Reason: "renamed"}
	const run = "sync-registrars-run-2026-12-25T02:00:00Z"

	t.Run("absent schedule is left alone", func(t *testing.T) {
		f := &fakeTemporal{schedules: map[string][]string{}}
		deleted, err := retireSchedule(ctx, f, gone)
		require.NoError(t, err)
		assert.False(t, deleted)
		assert.Empty(t, f.calls)
	})

	t.Run("terminates the stuck run, then deletes", func(t *testing.T) {
		f := &fakeTemporal{schedules: map[string][]string{"sync-registrars": {run}}}
		deleted, err := retireSchedule(ctx, f, gone)
		require.NoError(t, err)
		assert.True(t, deleted)
		// Empty run ID: the current run, whichever it is.
		// Paused first: nothing may start between reading the runs and the delete.
		assert.Equal(t, []string{"pause sync-registrars", "terminate " + run + " run=", "delete sync-registrars"}, f.calls)
		assert.NotContains(t, f.schedules, "sync-registrars")
	})

	t.Run("a runnable type keeps its run in flight", func(t *testing.T) {
		f := &fakeTemporal{schedules: map[string][]string{"dominos-expiry-loop": {"dominos-expiry-loop-run-x"}}}
		deleted, err := retireSchedule(ctx, f, renamed)
		require.NoError(t, err)
		assert.True(t, deleted)
		assert.Equal(t, []string{"delete dominos-expiry-loop"}, f.calls)
	})

	t.Run("a run that already ended does not block the delete", func(t *testing.T) {
		f := &fakeTemporal{
			schedules:    map[string][]string{"sync-registrars": {run}},
			terminateErr: serviceerror.NewNotFound("workflow execution already completed"),
		}
		deleted, err := retireSchedule(ctx, f, gone)
		require.NoError(t, err)
		assert.True(t, deleted)
		assert.Contains(t, f.calls, "delete sync-registrars")
	})

	t.Run("a failed termination keeps the schedule for the next startup", func(t *testing.T) {
		f := &fakeTemporal{
			schedules:    map[string][]string{"sync-registrars": {run}},
			terminateErr: errors.New("unavailable"),
		}
		deleted, err := retireSchedule(ctx, f, gone)
		require.Error(t, err)
		assert.False(t, deleted)
		assert.NotContains(t, f.calls, "delete sync-registrars")
		assert.Contains(t, f.schedules, "sync-registrars")
	})

	t.Run("a failed pause stops before anything is terminated", func(t *testing.T) {
		f := &fakeTemporal{schedules: map[string][]string{"sync-registrars": {run}}, pauseErr: errors.New("unavailable")}
		deleted, err := retireSchedule(ctx, f, gone)
		require.Error(t, err)
		assert.False(t, deleted)
		assert.Empty(t, f.calls)
	})

	t.Run("describe and delete failures are reported", func(t *testing.T) {
		f := &fakeTemporal{schedules: map[string][]string{"sync-registrars": nil}, describeErr: errors.New("unavailable")}
		deleted, err := retireSchedule(ctx, f, gone)
		require.Error(t, err)
		assert.False(t, deleted)
		assert.Equal(t, []string{"pause sync-registrars"}, f.calls)

		f = &fakeTemporal{schedules: map[string][]string{"sync-registrars": nil}, deleteErr: errors.New("unavailable")}
		deleted, err = retireSchedule(ctx, f, gone)
		require.Error(t, err)
		assert.False(t, deleted)
	})
}
