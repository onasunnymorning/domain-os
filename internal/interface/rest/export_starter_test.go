package rest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/api/serviceerror"

	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
)

func exportStarter(cli *fakeWorkflowStarter, connectErr error) *ExportStarter {
	s := NewExportStarter(temporal.TemporalClientconfig{HostPort: "temporal.internal:7233", Namespace: "default", WorkerQueue: temporal.QueueScheduled})
	s.connect = func(temporal.TemporalClientconfig) (workflowStarter, error) {
		if connectErr != nil {
			return nil, connectErr
		}
		return cli, nil
	}
	return s
}

func TestExportStarter(t *testing.T) {
	ctx := context.Background()

	t.Run("starts the workflow by its type name, under the export's ID, on the scheduled queue", func(t *testing.T) {
		cli := &fakeWorkflowStarter{}
		require.NoError(t, exportStarter(cli, nil).StartExport(ctx, "e-1"))
		assert.Equal(t, "export-e-1", cli.options.ID)
		assert.Equal(t, temporal.QueueScheduled, cli.options.TaskQueue)
		assert.Equal(t, exportRunTimeout, cli.options.WorkflowExecutionTimeout)
		assert.Equal(t, "ExportList", cli.workflow, "the API registers no workflows: it starts this one by name")
		assert.Equal(t, []interface{}{workflows.ExportListParams{ExportID: "e-1"}}, cli.args)
		assert.True(t, cli.closed)
	})

	t.Run("an export already running is joined, not an error", func(t *testing.T) {
		cli := &fakeWorkflowStarter{err: serviceerror.NewWorkflowExecutionAlreadyStarted("already started", "req-1", "run-0")}
		require.NoError(t, exportStarter(cli, nil).StartExport(ctx, "e-1"))
	})

	t.Run("no connection, or a start that fails, is an error", func(t *testing.T) {
		require.Error(t, exportStarter(nil, errors.New("dial tcp: connection refused")).StartExport(ctx, "e-1"))
		require.Error(t, exportStarter(&fakeWorkflowStarter{err: errors.New("namespace not found")}, nil).StartExport(ctx, "e-1"))
	})
}
