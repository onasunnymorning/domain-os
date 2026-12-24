package rest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"

	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// fakeWorkflowRun is a started run: only its IDs are read.
type fakeWorkflowRun struct {
	client.WorkflowRun
	id, runID string
}

func (r fakeWorkflowRun) GetID() string    { return r.id }
func (r fakeWorkflowRun) GetRunID() string { return r.runID }

// fakeWorkflowStarter records what it was asked to start.
type fakeWorkflowStarter struct {
	options  client.StartWorkflowOptions
	workflow interface{}
	args     []interface{}
	err      error
	closed   bool
}

func (f *fakeWorkflowStarter) ExecuteWorkflow(_ context.Context, options client.StartWorkflowOptions, workflow interface{}, args ...interface{}) (client.WorkflowRun, error) {
	f.options, f.workflow, f.args = options, workflow, args
	if f.err != nil {
		return nil, f.err
	}
	return fakeWorkflowRun{id: options.ID, runID: "run-1"}, nil
}

func (f *fakeWorkflowStarter) Close() { f.closed = true }

func lookupStarter(cli *fakeWorkflowStarter, connectErr error) *RegistrarLookupStarter {
	s := NewRegistrarLookupStarter(temporal.TemporalClientconfig{HostPort: "temporal.internal:7233", Namespace: "default", WorkerQueue: temporal.QueueScheduled})
	s.connect = func(temporal.TemporalClientconfig) (workflowStarter, error) {
		if connectErr != nil {
			return nil, connectErr
		}
		return cli, nil
	}
	return s
}

func TestRegistrarLookupStarter(t *testing.T) {
	ctx := context.Background()

	t.Run("starts the workflow by its type name, under the registrar's ID, on the scheduled queue", func(t *testing.T) {
		cli := &fakeWorkflowStarter{}
		got, err := lookupStarter(cli, nil).StartRegistrarLookup(ctx, 81, true)
		require.NoError(t, err)
		assert.Equal(t, "lookup-registrar-81", got.WorkflowID)
		assert.Equal(t, "run-1", got.RunID)
		assert.False(t, got.Running)
		assert.Equal(t, "lookup-registrar-81", cli.options.ID)
		assert.Equal(t, temporal.QueueScheduled, cli.options.TaskQueue)
		assert.True(t, cli.options.WorkflowExecutionErrorWhenAlreadyStarted, "a second request must hear that one is running")
		assert.Equal(t, registrarLookupRunTimeout, cli.options.WorkflowExecutionTimeout)
		assert.Equal(t, "LookupRegistrarReference", cli.workflow, "the API registers no workflows: it starts this one by name")
		assert.Equal(t, []interface{}{workflows.LookupRegistrarReferenceParams{GurID: 81, Force: true}}, cli.args)
		assert.True(t, cli.closed)
	})

	t.Run("a lookup already running is joined, not an error", func(t *testing.T) {
		cli := &fakeWorkflowStarter{err: serviceerror.NewWorkflowExecutionAlreadyStarted("already started", "req-1", "run-0")}
		got, err := lookupStarter(cli, nil).StartRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.True(t, got.Running)
		assert.Equal(t, "lookup-registrar-81", got.WorkflowID)
		assert.Equal(t, "run-0", got.RunID)
		assert.True(t, cli.closed)
	})

	t.Run("no connection, or a start that fails, is ErrRegistrarLookupNotStarted", func(t *testing.T) {
		_, err := lookupStarter(nil, errors.New("dial tcp: connection refused")).StartRegistrarLookup(ctx, 81, false)
		require.ErrorIs(t, err, entities.ErrRegistrarLookupNotStarted)

		_, err = lookupStarter(&fakeWorkflowStarter{err: errors.New("namespace not found")}, nil).StartRegistrarLookup(ctx, 81, false)
		require.ErrorIs(t, err, entities.ErrRegistrarLookupNotStarted)
	})
}
