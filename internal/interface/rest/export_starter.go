package rest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"

	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
)

// exportRunTimeout bounds one export, retries included.
const exportRunTimeout = 6 * time.Hour

// ExportStarter starts the ExportList workflow on the worker
// (interfaces.ExportStarter). An export runs under one workflow ID, so
// starting it twice joins the run.
type ExportStarter struct {
	cfg temporal.TemporalClientconfig
	// connect opens a Temporal client; a test puts a fake in its place.
	connect func(temporal.TemporalClientconfig) (workflowStarter, error)
}

// NewExportStarter builds the starter for the Temporal service and task
// queue cfg names. It connects when an export is started, not before: the
// API starts without Temporal.
func NewExportStarter(cfg temporal.TemporalClientconfig) *ExportStarter {
	return &ExportStarter{cfg: cfg, connect: func(cfg temporal.TemporalClientconfig) (workflowStarter, error) {
		return temporal.GetTemporalClient(cfg)
	}}
}

// StartExport starts the workflow, or joins the one running.
func (s *ExportStarter) StartExport(ctx context.Context, exportID string) error {
	cli, err := s.connect(s.cfg)
	if err != nil {
		return fmt.Errorf("connecting to the workflow service: %w", err)
	}
	defer cli.Close()
	_, err = cli.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: workflows.ExportListWorkflowID(exportID), TaskQueue: s.cfg.WorkerQueue,
		WorkflowExecutionTimeout:                 exportRunTimeout,
		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}, workflows.ExportListTypeName, workflows.ExportListParams{ExportID: exportID})
	var running *serviceerror.WorkflowExecutionAlreadyStarted
	if err != nil && !errors.As(err, &running) {
		return fmt.Errorf("starting the export workflow: %w", err)
	}
	return nil
}
