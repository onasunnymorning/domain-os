package rest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/serialdrift"
	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/storage"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
)

type WorkflowController struct {
	// reportPlanner checks a registry reports backfill before a workflow is
	// started for it; nil leaves that to the workflow's own plan.
	reportPlanner interfaces.RegistryReportPlanner
}

// WorkflowControllerOption changes how the controller is built.
type WorkflowControllerOption func(*WorkflowController)

// WithRegistryReportPlanner has a launch of refresh-registry-reports
// checked against the plan first: a backfill from the earliest report
// depends on stored reference data, which only the plan reads.
func WithRegistryReportPlanner(planner interfaces.RegistryReportPlanner) WorkflowControllerOption {
	return func(c *WorkflowController) { c.reportPlanner = planner }
}

type startWorkflowResponse struct {
	WorkflowID string `json:"workflowId"`
	RunID      string `json:"runId"`
	Status     string `json:"status"`
	URL        string `json:"url"`
}

type workflowRegistryResponse struct {
	Items []workflows.WorkflowMeta `json:"items"`
	Count int                      `json:"count"`
}

type launchWorkflowRequest struct {
	WorkflowType string                 `json:"workflowType" binding:"required"`
	Params       map[string]interface{} `json:"params"`
}

type launchWorkflowResponse struct {
	WorkflowID string                   `json:"workflowId"`
	RunID      string                   `json:"runId"`
	Status     string                   `json:"status"`
	URL        string                   `json:"url"`
	Steps      []workflows.WorkflowStep `json:"steps"`
}

type activeWorkflowItem struct {
	WorkflowID   string `json:"workflowId"`
	RunID        string `json:"runId"`
	WorkflowType string `json:"workflowType"`
	Status       string `json:"status"`
	StartTime    string `json:"startTime"`
	URL          string `json:"url"`
}

type activeWorkflowsResponse struct {
	Items []activeWorkflowItem `json:"items"`
	Count int                  `json:"count"`
}

type workflowStatusResponse struct {
	WorkflowID string `json:"workflowId"`
	RunID      string `json:"runId"`
	Status     string `json:"status"`
	StartTime  string `json:"startTime,omitempty"`
	CloseTime  string `json:"closeTime,omitempty"`
	URL        string `json:"url"`
}

type signalWorkflowRequest struct {
	SignalName string      `json:"signalName" binding:"required"`
	Payload    interface{} `json:"payload"`
}

// buildTemporalUILink constructs a clickable Temporal UI link for a workflow execution.
func buildTemporalUILink(namespace, workflowID, runID string) string {
	base := os.Getenv("TEMPORAL_UI_URL")
	base = strings.Trim(base, "\"'")
	if base == "" {
		base = "http://localhost:8233"
	}
	link := base + "/namespaces/" + namespace + "/workflows/" + workflowID
	if runID != "" {
		link += "/" + runID
	}
	return link
}

// normalizeStatus converts Temporal's protobuf status strings
// (e.g., "WORKFLOW_EXECUTION_STATUS_RUNNING") to our short form ("RUNNING").
func normalizeStatus(raw string) string {
	const prefix = "WORKFLOW_EXECUTION_STATUS_"
	if strings.HasPrefix(raw, prefix) {
		return raw[len(prefix):]
	}
	return strings.ToUpper(raw)
}

func NewWorkflowController(e *gin.Engine, handler gin.HandlerFunc, opts ...WorkflowControllerOption) *WorkflowController {
	controller := &WorkflowController{}
	for _, opt := range opts {
		opt(controller)
	}
	grp := e.Group("/workflows", handler)
	{
		grp.POST("/registrars/reconcile", controller.StartRegistrarReconcile)
		grp.POST("/tlds/:tldName/cleanup", controller.StartTLDCleanup)
		grp.POST("/tlds/:tldName/cleanup/confirm", controller.ConfirmTLDCleanup)
		grp.GET("/registry", controller.GetRegistry)
		grp.POST("/launch", controller.LaunchWorkflow)
		grp.GET("/active", controller.ListActiveWorkflows)
		grp.GET("/:workflowId/status", controller.GetWorkflowStatus)
		grp.GET("/:workflowId/result", controller.GetWorkflowResult)
		grp.POST("/:workflowId/signal", controller.SignalWorkflow)
		grp.DELETE("/:workflowId", controller.TerminateWorkflow)
		grp.GET("/storage/download", controller.GetDownloadURL)
	}
	return controller
}

// StartRegistrarReconcile starts the ReconcileRegistrars workflow in Temporal
// @Summary Start the registrar reconcile workflow
// @Description Starts the workflow that refreshes the directory of IANA registrars and reconciles the registrars that have an IANA ID against it (ADR 0028). It records IANA's status, reports changed names as proposals and opens a termination case for a new termination. It creates no registrar and changes no registrar's status.
// @Tags Workflows
// @Produce json
// @Success 202 {object} startWorkflowResponse
// @Failure 500 {object} map[string]string
// @Router /workflows/registrars/reconcile [post]
func (c *WorkflowController) StartRegistrarReconcile(ctx *gin.Context) {
	cfg := temporal.NewClientConfigFromEnv(temporal.QueueScheduled)

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer cli.Close()

	we, err := cli.ExecuteWorkflow(ctx.Request.Context(), client.StartWorkflowOptions{
		ID:        "reconcile-registrars-" + time.Now().UTC().Format("20060102-150405"),
		TaskQueue: cfg.WorkerQueue,
	}, workflows.ReconcileRegistrars, workflows.ReconcileRegistrarsParams{})
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusAccepted, startWorkflowResponse{
		WorkflowID: we.GetID(),
		RunID:      we.GetRunID(),
		Status:     "started",
		URL:        buildTemporalUILink(cfg.Namespace, we.GetID(), we.GetRunID()),
	})
}

type startTLDCleanupRequest struct {
	KeepTLDAndPhases bool `json:"keepTLDAndPhases"`
}

// StartTLDCleanup starts the TLDCleanupWorkflow in Temporal
// @Summary Start TLD cleanup workflow
// @Description Triggers a background Temporal workflow to safely delete a TLD and its assets
// @Tags Workflows
// @Produce json
// @Param tldName path string true "TLD Name"
// @Param request body startTLDCleanupRequest true "Options"
// @Success 202 {object} startWorkflowResponse
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /workflows/tlds/{tldName}/cleanup [post]
func (c *WorkflowController) StartTLDCleanup(ctx *gin.Context) {
	name := ctx.Param("tldName")

	var req startTLDCleanupRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		// If empty body is sent, default should be false anyway
		req.KeepTLDAndPhases = false
	}

	cfg := temporal.NewClientConfigFromEnv(temporal.QueueHeavyBatch)

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to workflow service: " + err.Error()})
		return
	}
	defer cli.Close()

	wfID := fmt.Sprintf("tld-cleanup-%s-%s", name, time.Now().UTC().Format("20060102-150405"))

	params := workflows.TLDCleanupParams{
		TLD:              name,
		KeepTLDAndPhases: req.KeepTLDAndPhases,
	}

	we, err := cli.ExecuteWorkflow(ctx.Request.Context(), client.StartWorkflowOptions{
		ID:        wfID,
		TaskQueue: cfg.WorkerQueue,
	}, workflows.TLDCleanupTypeName, params)

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start cleanup workflow: " + err.Error()})
		return
	}

	ctx.JSON(http.StatusAccepted, startWorkflowResponse{
		WorkflowID: we.GetID(),
		RunID:      we.GetRunID(),
		Status:     "started",
		URL:        buildTemporalUILink(cfg.Namespace, we.GetID(), we.GetRunID()),
	})
}

type confirmTLDCleanupRequest struct {
	WorkflowID string `json:"workflowId" binding:"required"`
	Confirm    bool   `json:"confirm"`
}

// ConfirmTLDCleanup sends the ConfirmTLDCleanup signal to a running TLDCleanupWorkflow
// @Summary Confirm or reject TLD cleanup
// @Description Sends the ConfirmTLDCleanup signal to a running TLD cleanup workflow
// @Tags Workflows
// @Accept json
// @Produce json
// @Param tldName path string true "TLD Name"
// @Param request body confirmTLDCleanupRequest true "Confirmation"
// @Success 200 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /workflows/tlds/{tldName}/cleanup/confirm [post]
func (c *WorkflowController) ConfirmTLDCleanup(ctx *gin.Context) {
	var req confirmTLDCleanupRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "workflowId is required"})
		return
	}

	cfg := temporal.NewClientConfigFromEnv("")

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to workflow service: " + err.Error()})
		return
	}
	defer cli.Close()

	err = cli.SignalWorkflow(ctx.Request.Context(), req.WorkflowID, "", "ConfirmTLDCleanup", req.Confirm)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to send signal: " + err.Error()})
		return
	}

	action := "confirmed"
	if !req.Confirm {
		action = "rejected"
	}

	ctx.JSON(http.StatusOK, gin.H{
		"status":     action,
		"workflowId": req.WorkflowID,
	})
}

// GetRegistry returns the workflow type registry
// @Summary Get workflow registry
// @Description Returns metadata for all available workflow types including steps, tags, and configuration
// @Tags Workflows
// @Produce json
// @Success 200 {object} workflowRegistryResponse
// @Router /workflows/registry [get]
func (c *WorkflowController) GetRegistry(ctx *gin.Context) {
	items := workflows.GetWorkflowRegistry()
	ctx.JSON(http.StatusOK, workflowRegistryResponse{
		Items: items,
		Count: len(items),
	})
}

// LaunchWorkflow starts a workflow by type
// @Summary Launch a workflow
// @Description Starts a Temporal workflow of the specified type with the given parameters
// @Tags Workflows
// @Accept json
// @Produce json
// @Param request body launchWorkflowRequest true "Launch parameters"
// @Success 202 {object} launchWorkflowResponse
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /workflows/launch [post]
func (c *WorkflowController) LaunchWorkflow(ctx *gin.Context) {
	var req launchWorkflowRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "workflowType is required"})
		return
	}

	meta, ok := workflows.GetWorkflowMeta(req.WorkflowType)
	if !ok {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("unknown workflow type: %s", req.WorkflowType)})
		return
	}

	cfg := temporal.NewClientConfigFromEnv(meta.Queue)

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to workflow service: " + err.Error()})
		return
	}
	defer cli.Close()

	ts := time.Now().UTC().Format("20060102-150405")
	var wfID string
	var workflow interface{}
	var args []interface{}

	switch req.WorkflowType {
	case "escrow-import":
		tld, _ := req.Params["tld"].(string)
		objectKey, _ := req.Params["objectKey"].(string)
		options, _ := req.Params["options"].(map[string]interface{})
		if tld == "" || objectKey == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "tld and objectKey are required for escrow-import"})
			return
		}
		wfID = fmt.Sprintf("escrow-import-%s-%s", tld, ts)
		workflow = workflows.EscrowImportTypeName
		args = []interface{}{workflows.EscrowImportParams{TLD: tld, ObjectKey: objectKey, Options: options}}

	case "tld-cleanup":
		tld, _ := req.Params["tld"].(string)
		if tld == "" {
			tld, _ = req.Params["tldName"].(string)
		}
		if tld == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "tld is required for tld-cleanup"})
			return
		}
		keepTLDAndPhases, _ := req.Params["keepTLDAndPhases"].(bool)
		wfID = fmt.Sprintf("tld-cleanup-%s-%s", tld, ts)
		workflow = workflows.TLDCleanupTypeName
		args = []interface{}{workflows.TLDCleanupParams{TLD: tld, KeepTLDAndPhases: keepTLDAndPhases}}

	case "reconcile-registrars":
		wfID = fmt.Sprintf("reconcile-registrars-%s", ts)
		workflow = "ReconcileRegistrars"
		args = []interface{}{workflows.ReconcileRegistrarsParams{}}

	case "refresh-host-names":
		wfID = fmt.Sprintf("refresh-host-names-%s", ts)
		workflow = workflows.RefreshHostNames
		args = []interface{}{workflows.RefreshHostNamesParams{}}

	case "update-fx":
		var fxParams workflows.UpdateFXParams
		if req.Params != nil {
			if bcs, ok := req.Params["baseCurrencies"].([]interface{}); ok {
				for _, v := range bcs {
					if c, ok := v.(string); ok {
						fxParams.BaseCurrencies = append(fxParams.BaseCurrencies, c)
					}
				}
			}
		}
		wfID = fmt.Sprintf("update-fx-%s", ts)
		workflow = workflows.UpdateFX
		args = []interface{}{fxParams}

	case "sync-spec5":
		wfID = fmt.Sprintf("sync-spec5-%s", ts)
		workflow = workflows.SyncSpec5TypeName
		args = nil

	case "spec5-sweep":
		var sweepParams workflows.Spec5SweepParams
		if req.Params != nil {
			if tld, ok := req.Params["tld"].(string); ok {
				sweepParams.TLD = tld
			}
			if tldsVal, ok := req.Params["tlds"].([]interface{}); ok {
				for _, v := range tldsVal {
					if t, ok := v.(string); ok {
						sweepParams.TLDs = append(sweepParams.TLDs, t)
					}
				}
			}
			if allTlds, ok := req.Params["allTlds"].(bool); ok {
				sweepParams.AllTLDs = allTlds
			}
		}
		wfID = fmt.Sprintf("spec5-sweep-%s", ts)
		workflow = workflows.Spec5SweepTypeName
		args = []interface{}{sweepParams}

	case "expiry-loop":
		var loopParams workflows.ExpiryLoopParams
		if req.Params != nil {
			if bs, ok := req.Params["batchSize"].(float64); ok && bs > 0 {
				loopParams.BatchSize = int(bs)
			}
			if dr, ok := req.Params["dryRun"].(bool); ok {
				loopParams.DryRun = dr
			}
			if rto, ok := req.Params["referenceTimeOverride"].(string); ok && rto != "" {
				if parsedTime, err := time.Parse(time.RFC3339, rto); err == nil {
					loopParams.ReferenceTimeOverride = &parsedTime
				}
			}
		}
		wfID = fmt.Sprintf("expiry-loop-%s", ts)
		workflow = workflows.ExpiryLoop
		args = []interface{}{loopParams}

	case "purge-loop":
		// A run launched by hand is an operator purging now: it waits no
		// release offset unless it asks for a window. Scheduled runs keep
		// the default window.
		none := 0
		loopParams := workflows.PurgeLoopParams{ReleaseWindowMinutes: &none}
		if req.Params != nil {
			if bs, ok := req.Params["batchSize"].(float64); ok && bs > 0 {
				loopParams.BatchSize = int(bs)
			}
			if dr, ok := req.Params["dryRun"].(bool); ok {
				loopParams.DryRun = dr
			}
			if rto, ok := req.Params["referenceTimeOverride"].(string); ok && rto != "" {
				if parsedTime, err := time.Parse(time.RFC3339, rto); err == nil {
					loopParams.ReferenceTimeOverride = &parsedTime
				}
			}
			if rw, ok := req.Params["releaseWindowMinutes"].(float64); ok && rw >= 0 {
				minutes := int(rw)
				loopParams.ReleaseWindowMinutes = &minutes
			}
		}
		wfID = fmt.Sprintf("purge-loop-%s", ts)
		workflow = workflows.PurgeLoop
		args = []interface{}{loopParams}

	case "restore-workflow":
		var loopParams workflows.RestoreLoopParams
		if req.Params != nil {
			if bs, ok := req.Params["batchSize"].(float64); ok && bs > 0 {
				loopParams.BatchSize = int(bs)
			}
		}
		wfID = fmt.Sprintf("restore-workflow-%s", ts)
		workflow = workflows.RestoreTypeName
		args = []interface{}{loopParams}

	case "tombstone-backfill":
		var backfillParams workflows.TombstoneBackfillParams
		if req.Params != nil {
			if bs, ok := req.Params["batchSize"].(float64); ok && bs > 0 {
				backfillParams.BatchSize = int(bs)
			}
			if mb, ok := req.Params["maxBatches"].(float64); ok && mb > 0 {
				backfillParams.MaxBatches = int(mb)
			}
		}
		wfID = fmt.Sprintf("tombstone-backfill-%s", ts)
		workflow = workflows.TombstoneBackfill
		args = []interface{}{backfillParams}

	case "refresh-registry-reports":
		// With no parameters this is the scheduled run, started by hand:
		// the months due for the TLDs that are followed. With TLDs and a
		// month range it is the backfill (ADR 0029 decision 8).
		reportParams, err := registryReportsParams(req.Params, time.Now().UTC())
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if status, err := c.checkRegistryReportsPlan(ctx.Request.Context(), reportParams); err != nil {
			ctx.JSON(status, gin.H{"error": err.Error()})
			return
		}
		wfID = fmt.Sprintf("refresh-registry-reports-%s", ts)
		workflow = workflows.RefreshRegistryReports
		args = []interface{}{reportParams}

	case "serial-drift":
		rawTenantID, _ := req.Params["tenantId"].(string)
		slavingID, _ := req.Params["slavingId"].(string)
		zone, _ := req.Params["zone"].(string)
		if rawTenantID == "" || zone == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "tenantId and zone are required for serial-drift"})
			return
		}
		// The launchpad supplies the operator scope as a launch parameter rather
		// than deriving it from the caller — a second self-asserted source that
		// ADR-0006 records as a known gap, to be closed with the Auth0 tenant
		// claim. Typing it here at least means an unusable scope is rejected
		// before a schedule is created against it.
		operatorScope, err := entities.NewOperatorID(rawTenantID)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid tenantId for serial-drift: " + err.Error()})
			return
		}

		// Extract nameserver lists (required for ad-hoc runs when slavingId is empty)
		var masterNS, slaveNS []string
		if rawMaster, ok := req.Params["masterNS"].([]interface{}); ok {
			for _, v := range rawMaster {
				if s, ok := v.(string); ok && s != "" {
					masterNS = append(masterNS, s)
				}
			}
		}
		if rawSlave, ok := req.Params["slaveNS"].([]interface{}); ok {
			for _, v := range rawSlave {
				if s, ok := v.(string); ok && s != "" {
					slaveNS = append(slaveNS, s)
				}
			}
		}

		// For ad-hoc runs (no slavingId), nameservers are required
		if slavingID == "" && (len(masterNS) == 0 || len(slaveNS) == 0) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "masterNS and slaveNS are required when no slavingId is provided"})
			return
		}

		wfID = fmt.Sprintf("serial-drift-%s-%s", zone, ts)
		workflow = workflows.CheckSerialDriftTypeName
		args = []interface{}{serialdrift.Params{
			TenantID:  operatorScope,
			SlavingID: slavingID,
			Zone:      zone,
			MasterNS:  masterNS,
			SlaveNS:   slaveNS,
		}}

	case "escrow-validation":
		// Scope is the caller's (ADR-0006 guardrail 5), never a launch parameter.
		// TLD ownership is enforced again inside BindDeposit (R3), so a launch
		// against a foreign TLD fails before any record exists.
		scope, err := OperatorScopeFromRequest(ctx)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		rawTLD, _ := req.Params["tld"].(string)
		tld, err := entities.NormalizeEscrowTLD(rawTLD)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "a valid tld is required for escrow-validation"})
			return
		}
		artifactKey, _ := req.Params["artifactObjectKey"].(string)
		sigKey, _ := req.Params["signatureObjectKey"].(string)
		intakeRef, _ := req.Params["intakeRef"].(string)
		profile, _ := req.Params["profile"].(string)
		if profile == "" {
			profile = entities.EscrowProfileRydeSig
		}
		if !entities.IsEscrowProfile(profile) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "profile must be \"ryde+sig\" or \"xml\" for escrow-validation"})
			return
		}
		if artifactKey == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "artifactObjectKey is required for escrow-validation"})
			return
		}
		if entities.EscrowProfileIsSigned(profile) != (sigKey != "") {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "signatureObjectKey is required for ryde+sig and must be omitted otherwise"})
			return
		}
		submittedBy := scope.String()
		if uid, ok := appcontext.UserID(ctx.Request.Context()); ok && uid != "" {
			submittedBy = uid
		}
		wfID = escrowValidationWorkflowID(tld, time.Now())
		workflow = workflows.EscrowValidationTypeName
		args = []interface{}{workflows.EscrowValidationParams{
			Scope: scope.String(), TLD: tld, Profile: profile,
			ArtifactObjectKey: artifactKey, SignatureObjectKey: sigKey,
			SubmittedBy: submittedBy, IntakeRef: intakeRef, ReceivedAt: time.Now().UTC(),
		}}

	case "escrow-sanitize":
		// Scope is the caller's; the TLD is not a parameter at all, because the
		// derivative inherits it from the bound source deposit.
		scope, err := OperatorScopeFromRequest(ctx)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		sourceRunID, _ := req.Params["sourceValidationRunId"].(string)
		if strings.TrimSpace(sourceRunID) == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "sourceValidationRunId is required for escrow-sanitize"})
			return
		}
		suffix, _ := req.Params["syntheticSuffix"].(string)
		requestedBy := scope.String()
		if uid, ok := appcontext.UserID(ctx.Request.Context()); ok && uid != "" {
			requestedBy = uid
		}
		wfID = fmt.Sprintf("escrow-sanitize-%s", sourceRunID)
		workflow = workflows.EscrowSanitizeTypeName
		args = []interface{}{workflows.EscrowSanitizeParams{
			Scope: scope.String(), SourceValidationRunID: sourceRunID,
			SyntheticSuffix: suffix, RequestedBy: requestedBy,
		}}

	default:
		ctx.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("unsupported workflow type: %s", req.WorkflowType)})
		return
	}

	we, err := cli.ExecuteWorkflow(ctx.Request.Context(), client.StartWorkflowOptions{
		ID:        wfID,
		TaskQueue: cfg.WorkerQueue,
	}, workflow, args...)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start workflow: " + err.Error()})
		return
	}

	ctx.JSON(http.StatusAccepted, launchWorkflowResponse{
		WorkflowID: we.GetID(),
		RunID:      we.GetRunID(),
		Status:     "started",
		URL:        buildTemporalUILink(cfg.Namespace, we.GetID(), we.GetRunID()),
		Steps:      meta.Steps,
	})
}

// ListActiveWorkflows lists currently running workflows
// @Summary List active workflows
// @Description Returns all currently running Temporal workflow executions
// @Tags Workflows
// @Produce json
// @Success 200 {object} activeWorkflowsResponse
// @Failure 500 {object} map[string]string
// @Router /workflows/active [get]
func (c *WorkflowController) ListActiveWorkflows(ctx *gin.Context) {
	cfg := temporal.NewClientConfigFromEnv("")

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to workflow service: " + err.Error()})
		return
	}
	defer cli.Close()

	namespace := strings.TrimSpace(os.Getenv("TEMPORAL_NAMESPACE"))
	if namespace == "" {
		namespace = "default"
	}

	resp, err := cli.WorkflowService().ListOpenWorkflowExecutions(ctx.Request.Context(), &workflowservice.ListOpenWorkflowExecutionsRequest{
		Namespace:       namespace,
		MaximumPageSize: 100,
	})
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list workflows: " + err.Error()})
		return
	}

	items := make([]activeWorkflowItem, 0, len(resp.GetExecutions()))
	for _, exec := range resp.GetExecutions() {
		info := exec.GetExecution()
		wfType := deriveWorkflowType(info.GetWorkflowId())

		startTime := ""
		if exec.GetStartTime() != nil {
			startTime = exec.GetStartTime().AsTime().Format(time.RFC3339)
		}

		item := activeWorkflowItem{
			WorkflowID:   info.GetWorkflowId(),
			RunID:        info.GetRunId(),
			WorkflowType: wfType,
			Status:       normalizeStatus(exec.GetStatus().String()),
			StartTime:    startTime,
			URL:          buildTemporalUILink(namespace, info.GetWorkflowId(), info.GetRunId()),
		}

		items = append(items, item)
	}

	ctx.JSON(http.StatusOK, activeWorkflowsResponse{
		Items: items,
		Count: len(items),
	})
}

// GetWorkflowStatus describes a single workflow execution
// @Summary Get workflow status
// @Description Returns the current status and metadata of a specific workflow execution
// @Tags Workflows
// @Produce json
// @Param workflowId path string true "Workflow ID"
// @Success 200 {object} workflowStatusResponse
// @Failure 404 {object} map[string]string "No workflow has this ID"
// @Failure 500 {object} map[string]string
// @Failure 503 {object} map[string]string "The workflow service cannot be reached"
// @Router /workflows/{workflowId}/status [get]
func (c *WorkflowController) GetWorkflowStatus(ctx *gin.Context) {
	workflowID := ctx.Param("workflowId")

	cfg := temporal.NewClientConfigFromEnv("")

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		respondWorkflowServiceUnreachable(ctx, workflowID, err)
		return
	}
	defer cli.Close()

	namespace := strings.TrimSpace(os.Getenv("TEMPORAL_NAMESPACE"))
	if namespace == "" {
		namespace = "default"
	}

	resp, err := cli.DescribeWorkflowExecution(ctx.Request.Context(), workflowID, "")
	if err != nil {
		respondWorkflowLookupFailure(ctx, workflowID, err)
		return
	}

	info := resp.GetWorkflowExecutionInfo()
	runID := info.GetExecution().GetRunId()

	startTime := ""
	if info.GetStartTime() != nil {
		startTime = info.GetStartTime().AsTime().Format(time.RFC3339)
	}
	closeTime := ""
	if info.GetCloseTime() != nil {
		closeTime = info.GetCloseTime().AsTime().Format(time.RFC3339)
	}

	ctx.JSON(http.StatusOK, workflowStatusResponse{
		WorkflowID: workflowID,
		RunID:      runID,
		Status:     normalizeStatus(info.GetStatus().String()),
		StartTime:  startTime,
		CloseTime:  closeTime,
		URL:        buildTemporalUILink(namespace, workflowID, runID),
	})
}

// SignalWorkflow sends a signal to a running workflow
// @Summary Signal a workflow
// @Description Sends a named signal with payload to a running workflow (used for human-in-the-loop confirmations)
// @Tags Workflows
// @Accept json
// @Produce json
// @Param workflowId path string true "Workflow ID"
// @Param request body signalWorkflowRequest true "Signal details"
// @Success 200 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /workflows/{workflowId}/signal [post]
func (c *WorkflowController) SignalWorkflow(ctx *gin.Context) {
	workflowID := ctx.Param("workflowId")

	var req signalWorkflowRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "signalName is required"})
		return
	}

	cfg := temporal.NewClientConfigFromEnv("")

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to workflow service: " + err.Error()})
		return
	}
	defer cli.Close()

	err = cli.SignalWorkflow(ctx.Request.Context(), workflowID, "", req.SignalName, req.Payload)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to send signal: " + err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"status":     "signaled",
		"workflowId": workflowID,
		"signalName": req.SignalName,
	})
}

// TerminateWorkflow hard-stops a running workflow execution
// @Summary Terminate a workflow
// @Description Forcefully terminates a running Temporal workflow execution with an optional reason
// @Tags Workflows
// @Produce json
// @Param workflowId path string true "Workflow ID"
// @Param reason query string false "Termination reason"
// @Success 200 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /workflows/{workflowId} [delete]
func (c *WorkflowController) TerminateWorkflow(ctx *gin.Context) {
	workflowID := ctx.Param("workflowId")
	reason := ctx.Query("reason")
	if reason == "" {
		reason = "terminated by operator"
	}

	cfg := temporal.NewClientConfigFromEnv("")

	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to workflow service: " + err.Error()})
		return
	}
	defer cli.Close()

	if err := cli.TerminateWorkflow(ctx.Request.Context(), workflowID, "", reason); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to terminate workflow: " + err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"status":     "terminated",
		"workflowId": workflowID,
		"reason":     reason,
	})
}

// deriveWorkflowType extracts the workflow type from a workflow ID by matching
// known prefixes from the registry.
func deriveWorkflowType(workflowID string) string {
	// Match against known workflow type keys from the registry
	for _, meta := range workflows.GetWorkflowRegistry() {
		if strings.HasPrefix(workflowID, meta.Key+"-") {
			return meta.Key
		}
	}
	return "unknown"
}

// GetWorkflowResult returns the result of a completed workflow execution
// @Summary Get workflow result
// @Description Returns the result of a completed workflow, or status if still running
// @Tags Workflows
// @Produce json
// @Param workflowId path string true "Workflow ID"
// @Success 200 {object} map[string]interface{}
// @Failure 404 {object} map[string]string "No workflow has this ID"
// @Failure 500 {object} map[string]string
// @Failure 503 {object} map[string]string "The workflow service cannot be reached"
// @Router /workflows/{workflowId}/result [get]
func (c *WorkflowController) GetWorkflowResult(ctx *gin.Context) {
	workflowID := ctx.Param("workflowId")

	cfg := temporal.NewClientConfigFromEnv("")
	cli, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		respondWorkflowServiceUnreachable(ctx, workflowID, err)
		return
	}
	defer cli.Close()

	// Check if workflow is closed
	desc, err := cli.DescribeWorkflowExecution(ctx.Request.Context(), workflowID, "")
	if err != nil {
		respondWorkflowLookupFailure(ctx, workflowID, err)
		return
	}

	status := normalizeStatus(desc.GetWorkflowExecutionInfo().GetStatus().String())
	if status == "RUNNING" {
		var queryResult interface{}
		queryResp, err := cli.QueryWorkflow(ctx.Request.Context(), workflowID, "", "state")
		if err == nil {
			if err = queryResp.Get(&queryResult); err == nil {
				ctx.JSON(http.StatusOK, gin.H{
					"status": "RUNNING",
					"state":  queryResult,
				})
				return
			}
		}

		queryResp, err = cli.QueryWorkflow(ctx.Request.Context(), workflowID, "", "progress")
		if err == nil {
			if err = queryResp.Get(&queryResult); err == nil {
				ctx.JSON(http.StatusOK, gin.H{
					"status": "RUNNING",
					"state":  queryResult,
				})
				return
			}
		}

		ctx.JSON(http.StatusOK, gin.H{"status": "RUNNING"})
		return
	}

	// Workflow is closed, get result
	run := cli.GetWorkflow(ctx.Request.Context(), workflowID, "")
	var result map[string]interface{}
	err = run.Get(ctx.Request.Context(), &result)
	if err != nil {
		ctx.JSON(http.StatusOK, gin.H{
			"status": status,
			"error":  err.Error(),
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"status": status,
		"result": result,
	})
}

// workflowLookupFailure says how to answer a request for a workflow that could
// not be looked up. A workflow that does not exist (never started, or past the
// namespace's retention) is a 404, and a workflow service that did not answer
// is a 503: neither is this server failing, and a client that sees a 500
// retries a lookup that cannot succeed. The message is fixed text; the cause
// carries hostnames and namespace names and stays in the log.
func workflowLookupFailure(err error) (int, string) {
	var notFound *serviceerror.NotFound
	var namespaceNotFound *serviceerror.NamespaceNotFound
	var unavailable *serviceerror.Unavailable
	var deadline *serviceerror.DeadlineExceeded
	switch {
	case errors.As(err, &namespaceNotFound):
		// The namespace is this server's configuration, not the caller's
		// input, so it is not the caller's 404.
		return http.StatusInternalServerError, "failed to look up workflow"
	case errors.As(err, &notFound):
		return http.StatusNotFound, "workflow not found"
	case errors.As(err, &unavailable), errors.As(err, &deadline), errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, "workflow service unavailable"
	default:
		return http.StatusInternalServerError, "failed to look up workflow"
	}
}

// respondWorkflowLookupFailure answers a failed lookup of workflowID and logs
// the cause. A missing workflow is an ordinary answer and is not logged.
func respondWorkflowLookupFailure(ctx *gin.Context, workflowID string, err error) {
	status, message := workflowLookupFailure(err)
	if status != http.StatusNotFound {
		slog.ErrorContext(ctx.Request.Context(), "workflow lookup failed",
			slog.String("workflow_id", workflowID), slog.Int("status", status), slog.String("error", err.Error()))
	}
	ctx.JSON(status, gin.H{"error": message})
}

// respondWorkflowServiceUnreachable answers a request that could not get a
// workflow client at all.
func respondWorkflowServiceUnreachable(ctx *gin.Context, workflowID string, err error) {
	slog.ErrorContext(ctx.Request.Context(), "workflow service unreachable",
		slog.String("workflow_id", workflowID), slog.String("error", err.Error()))
	ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "workflow service unavailable"})
}

// GetDownloadURL returns a presigned GET URL for downloading a file from S3 storage
// @Summary Get download URL
// @Description Returns a presigned GET URL for the specified storage key
// @Tags Workflows
// @Produce json
// @Param key query string true "Storage key"
// @Success 200 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /workflows/storage/download [get]
func (c *WorkflowController) GetDownloadURL(ctx *gin.Context) {
	key := ctx.Query("key")
	if key == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "key query parameter is required"})
		return
	}

	// Storage keys are spread across multiple buckets (escrow, event logs,
	// reports, temp artifacts) and this endpoint serves generic workflow
	// result keys without knowing which bucket produced them. Check each
	// bucket for the key and presign against whichever one has it, falling
	// back to escrow (the historical default) if none report a match.
	s3, err := findBucketForKey(ctx.Request.Context(), key)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create storage client: " + err.Error()})
		return
	}

	url, err := s3.PresignGet(ctx.Request.Context(), key, 15*time.Minute)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate download URL: " + err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"url": url})
}

// findBucketForKey returns an S3 client for whichever storage bucket
// actually contains key, checking escrow, event logs, reports, and temp
// artifacts in that order. Falls back to the escrow client (the historical
// single-bucket default) if the key isn't found in any of them, so a
// missing-key error still surfaces from PresignGet/Exists rather than here.
func findBucketForKey(ctx context.Context, key string) (*storage.S3Client, error) {
	constructors := []func() (*storage.S3Client, error){
		storage.NewS3ClientFromEnv,
		storage.NewEventLogsS3Client,
		storage.NewReportsS3Client,
		storage.NewTempS3Client,
	}
	var fallback *storage.S3Client
	for i, newClient := range constructors {
		s3c, err := newClient()
		if err != nil {
			continue
		}
		if i == 0 {
			fallback = s3c
		}
		if exists, err := s3c.Exists(ctx, key); err == nil && exists {
			return s3c, nil
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return storage.NewS3ClientFromEnv()
}

// registryReportsParams reads the parameters of a refresh-registry-reports
// launch: tlds (a list, or one string with commas), kinds (the same; both
// kinds of report when left out), from and to (months, "2026-07"; to is
// from when left out). from may be "earliest": each TLD is then asked for
// from the month it was delegated, which the worker reads from the stored
// reference data, up to to or the last month that has ended. None at all
// asks for what is due. A selection that
// cannot be asked for is refused here, with the domain's own reason, before
// a workflow is started for it.
func registryReportsParams(params map[string]interface{}, now time.Time) (workflows.RefreshRegistryReportsParams, error) {
	var (
		out workflows.RefreshRegistryReportsParams
		err error
	)
	if out.TLDs, err = registryReportsList(params, "tlds"); err != nil {
		return out, err
	}
	if out.Kinds, err = registryReportsList(params, "kinds"); err != nil {
		return out, err
	}
	out.From, _ = params["from"].(string)
	out.To, _ = params["to"].(string)
	out.From, out.To = strings.TrimSpace(out.From), strings.TrimSpace(out.To)
	if len(out.TLDs) == 0 && len(out.Kinds) == 0 && out.From == "" && out.To == "" {
		return out, nil
	}
	if out.From == "" {
		return out, fmt.Errorf("%w: from is required with tlds", entities.ErrRegistryReportSelectionInvalid)
	}
	earliest := entities.IsRegistryReportFromEarliest(out.From)
	from := entities.LastEndedReportMonth(now)
	if earliest {
		// The first month is each TLD's own and is worked out by the
		// worker. What can be checked here is the rest: the TLDs, the
		// kinds and the last month, as a selection of that one month.
		out.From = entities.RegistryReportFromEarliest
	} else if from, err = entities.ParseReportMonth(out.From); err != nil {
		return out, err
	}
	to := from
	if out.To != "" {
		if to, err = entities.ParseReportMonth(out.To); err != nil {
			return out, err
		}
	}
	if earliest {
		from = to
	}
	if _, err := entities.NewRegistryReportRefs(out.TLDs, out.Kinds, from, to, now); err != nil {
		return out, err
	}
	return out, nil
}

// checkRegistryReportsPlan has a backfill from the earliest report planned
// before a workflow is started for it: what the plan would refuse (a TLD
// with no delegation date stored, more reports than one run asks for) is
// then answered here as a 400 with the domain's reason, and not found out
// from a run that failed. Other selections were checked in full by
// registryReportsParams. It returns the status to answer with.
func (ctrl *WorkflowController) checkRegistryReportsPlan(ctx context.Context, params workflows.RefreshRegistryReportsParams) (int, error) {
	if ctrl.reportPlanner == nil || !entities.IsRegistryReportFromEarliest(params.From) {
		return http.StatusOK, nil
	}
	_, err := ctrl.reportPlanner.Plan(ctx, queries.RegistryReportSelection{TLDs: params.TLDs, Kinds: params.Kinds, From: params.From, To: params.To})
	switch {
	case err == nil:
		return http.StatusOK, nil
	case errors.Is(err, entities.ErrRegistryReportSelectionInvalid), errors.Is(err, entities.ErrRegistryReportKindInvalid),
		errors.Is(err, entities.ErrReportMonthInvalid), errors.Is(err, entities.ErrReferenceEntryInvalid):
		return http.StatusBadRequest, err
	default:
		return http.StatusInternalServerError, err
	}
}

// registryReportsList reads a parameter that is a list of strings, or one
// string with commas, without its blanks.
func registryReportsList(params map[string]interface{}, key string) ([]string, error) {
	var out []string
	switch v := params[key].(type) {
	case string:
		for _, item := range strings.Split(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	case []interface{}:
		for _, raw := range v {
			item, ok := raw.(string)
			if !ok {
				return nil, fmt.Errorf("%w: %s must be a list of strings", entities.ErrRegistryReportSelectionInvalid, key)
			}
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	case nil:
	default:
		return nil, fmt.Errorf("%w: %s must be a list of strings", entities.ErrRegistryReportSelectionInvalid, key)
	}
	return out, nil
}
