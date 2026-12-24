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
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// registrarLookupRunTimeout bounds one lookup, retries included: three
// services, each asked once, a second apart.
const registrarLookupRunTimeout = 10 * time.Minute

// RegistrarLookupStarter starts the LookupRegistrarReference workflow on
// the worker (interfaces.RegistrarLookupStarter). A registrar's lookup runs
// under one workflow ID, so a request made while one runs joins it.
type RegistrarLookupStarter struct {
	cfg temporal.TemporalClientconfig
	// connect opens a Temporal client; a test puts a fake in its place.
	connect func(temporal.TemporalClientconfig) (workflowStarter, error)
}

// workflowStarter is what the starter uses of a Temporal client.
type workflowStarter interface {
	ExecuteWorkflow(ctx context.Context, options client.StartWorkflowOptions, workflow interface{}, args ...interface{}) (client.WorkflowRun, error)
	Close()
}

// NewRegistrarLookupStarter builds the starter for the Temporal service and
// task queue cfg names. It connects when a lookup is asked for, not before:
// the API starts without Temporal.
func NewRegistrarLookupStarter(cfg temporal.TemporalClientconfig) *RegistrarLookupStarter {
	return &RegistrarLookupStarter{cfg: cfg, connect: func(cfg temporal.TemporalClientconfig) (workflowStarter, error) {
		return temporal.GetTemporalClient(cfg)
	}}
}

// StartRegistrarLookup starts the workflow, or joins the one running.
func (s *RegistrarLookupStarter) StartRegistrarLookup(ctx context.Context, gurID int, force bool) (queries.RegistrarLookupRun, error) {
	cli, err := s.connect(s.cfg)
	if err != nil {
		return queries.RegistrarLookupRun{}, fmt.Errorf("%w: %w", entities.ErrRegistrarLookupNotStarted, err)
	}
	defer cli.Close()
	id := workflows.LookupRegistrarReferenceWorkflowID(gurID)
	run, err := cli.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: id, TaskQueue: s.cfg.WorkerQueue,
		WorkflowExecutionTimeout:                 registrarLookupRunTimeout,
		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}, workflows.LookupRegistrarReferenceTypeName, workflows.LookupRegistrarReferenceParams{GurID: gurID, Force: force})
	var running *serviceerror.WorkflowExecutionAlreadyStarted
	switch {
	case errors.As(err, &running):
		return queries.RegistrarLookupRun{WorkflowID: id, RunID: running.RunId, Running: true}, nil
	case err != nil:
		return queries.RegistrarLookupRun{}, fmt.Errorf("%w: %w", entities.ErrRegistrarLookupNotStarted, err)
	}
	return queries.RegistrarLookupRun{WorkflowID: run.GetID(), RunID: run.GetRunID()}, nil
}
