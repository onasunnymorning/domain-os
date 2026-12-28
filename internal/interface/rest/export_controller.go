package rest

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ExportController exports the admin lists as CSV (ADR 0031). An export
// takes the list's own filter parameters. One that fits under the cutoff is
// the response; a larger one is handed to the worker, and its record and
// file are read back from /exports. Whoever may read a list may export it;
// only whoever asked for an export may read it.
type ExportController struct {
	svc interfaces.ExportService
}

// NewExportController registers the export routes.
func NewExportController(e *gin.Engine, svc interfaces.ExportService, handler gin.HandlerFunc) *ExportController {
	ctrl := &ExportController{svc: svc}
	e.POST("/domains/exports", handler, ctrl.ExportDomains)
	e.POST("/registrars/exports", handler, ctrl.ExportRegistrars)
	e.POST("/contacts/exports", handler, ctrl.ExportContacts)
	e.POST("/hosts/exports", handler, ctrl.ExportHosts)
	g := e.Group("/exports", handler)
	{
		g.GET("", ctrl.List)
		g.GET("/:id", ctrl.Get)
		g.GET("/:id/file", ctrl.File)
	}
	return ctrl
}

// exportRequester is who is asking: empty where requests carry no identity.
func exportRequester(ctx *gin.Context) string {
	id, _ := appcontext.UserID(ctx.Request.Context())
	return id
}

func exportError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrExportNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrExportNotReady):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrExportExpired):
		ctx.JSON(http.StatusGone, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrExportNotStarted), errors.Is(err, entities.ErrDomainSearchTimeout),
		errors.Is(err, entities.ErrContactSearchTimeout), errors.Is(err, entities.ErrHostSearchTimeout):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrExportKindUnknown), errors.Is(err, entities.ErrExportInvalid),
		errors.Is(err, entities.ErrInvalidRoid), errors.Is(err, entities.ErrInvalidDomainFilter),
		errors.Is(err, entities.ErrInvalidContactFilter), errors.Is(err, entities.ErrInvalidHostFilter):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

func exportFileHeaders(ctx *gin.Context, name string) {
	// The name is the framework's: a list's kind and digits.
	ctx.Header("Content-Disposition", "attachment; filename=\""+name+"\"")
	ctx.Header("X-Content-Type-Options", "nosniff")
}

// request runs an export of kind for filter and answers with the file or
// with the record of the background export.
func (ctrl *ExportController) request(ctx *gin.Context, kind entities.ExportKind, filter interfaces.ExportFilter) {
	answer, err := ctrl.svc.Request(ctx.Request.Context(), kind, filter, exportRequester(ctx))
	if err != nil {
		exportError(ctx, err)
		return
	}
	if answer.File != nil {
		exportFileHeaders(ctx, answer.File.Name)
		ctx.Header("X-Export-Rows", strconv.Itoa(answer.File.Rows))
		ctx.Data(http.StatusOK, "text/csv; charset=utf-8", answer.File.Body)
		return
	}
	ctx.JSON(http.StatusAccepted, answer.Export)
}

// ExportDomains godoc
// @Summary Export the domains a filter matches as CSV
// @Description Exports the domains list (ADR 0031) with the filter parameters of GET /domains. The first line of the file is a comment (it starts with #) naming the list, when it was asked for and the filters it was made with. Up to the cutoff (EXPORT_DIRECT_ROWS, 10,000 rows by default) the response is the CSV itself (200). Above it the export is handed to the worker and the response is its record (202): read it from GET /exports/{id} until it is completed, then fetch GET /exports/{id}/file.
// @Tags Exports
// @Produce text/csv
// @Produce json
// @Param name_like query string false "Domain name contains"
// @Param name_equals query string false "Domain name is"
// @Param clid_equals query string false "Sponsoring registrar"
// @Param tld_equals query string false "TLD"
// @Success 200 {file} binary
// @Success 202 {object} entities.Export
// @Failure 400 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /domains/exports [post]
func (ctrl *ExportController) ExportDomains(ctx *gin.Context) {
	filter, err := getDomainListFilterFromContext(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctrl.request(ctx, entities.ExportKindDomains, *filter)
}

// ExportContacts godoc
// @Summary Export the contacts a filter matches as CSV
// @Description Exports the contacts list (ADR 0031, ADR 0033) with the filter parameters of GET /contacts. A row is what the list shows: no authorisation code and no postal detail. The response is the CSV (200) up to the cutoff, and the record of a background export (202) above it; see POST /domains/exports.
// @Tags Exports
// @Produce text/csv
// @Produce json
// @Success 200 {file} binary
// @Success 202 {object} entities.Export
// @Failure 400 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /contacts/exports [post]
func (ctrl *ExportController) ExportContacts(ctx *gin.Context) {
	filter, err := getContactListFilterFromContext(ctx)
	if err != nil {
		contactSearchError(ctx, err)
		return
	}
	ctrl.request(ctx, entities.ExportKindContacts, filter)
}

// ExportHosts godoc
// @Summary Export the hosts a filter matches as CSV
// @Description Exports the hosts list (ADR 0031, ADR 0034) with the filter parameters of GET /hosts. A row is what the list shows; its count of domains stops at 1,000 and then reads "1000+". The response is the CSV (200) up to the cutoff, and the record of a background export (202) above it; see POST /domains/exports.
// @Tags Exports
// @Produce text/csv
// @Produce json
// @Success 200 {file} binary
// @Success 202 {object} entities.Export
// @Failure 400 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /hosts/exports [post]
func (ctrl *ExportController) ExportHosts(ctx *gin.Context) {
	filter, err := getHostListFilterFromContext(ctx)
	if err != nil {
		exportError(ctx, err)
		return
	}
	ctrl.request(ctx, entities.ExportKindHosts, filter)
}

// ExportRegistrars godoc
// @Summary Export the registrars a filter matches as CSV
// @Description Exports the system registrars list (ADR 0031) with the filter and sort parameters of GET /registrars. The response is the CSV (200) up to the cutoff, and the record of a background export (202) above it; see POST /domains/exports.
// @Tags Exports
// @Produce text/csv
// @Produce json
// @Success 200 {file} binary
// @Success 202 {object} entities.Export
// @Failure 400 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /registrars/exports [post]
func (ctrl *ExportController) ExportRegistrars(ctx *gin.Context) {
	filter, err := getRegistrarListFilterFromContext(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctrl.request(ctx, entities.ExportKindRegistrars, *filter)
}

// exportListFilter is the filter of the exports list: there is none, the
// list is the caller's own exports.
type exportListFilter struct{}

func (exportListFilter) ToQueryParams() string { return "" }

// List godoc
// @Summary List your background exports
// @Description Lists the background exports the caller asked for (ADR 0031), newest first, a page at a time. An export small enough to be answered at once leaves no record and is not listed.
// @Tags Exports
// @Produce json
// @Param pagesize query int false "Page size"
// @Param cursor query string false "Cursor"
// @Success 200 {object} response.ListItemResult
// @Failure 400 {object} map[string]string
// @Router /exports [get]
func (ctrl *ExportController) List(ctx *gin.Context) {
	pageSize, err := GetPageSize(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cursor, err := GetAndDecodeCursor(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	exports, next, err := ctrl.svc.List(ctx.Request.Context(), exportRequester(ctx), cursor, pageSize)
	if err != nil {
		exportError(ctx, err)
		return
	}
	if exports == nil {
		exports = []*entities.Export{}
	}
	result := response.ListItemResult{Data: exports}
	result.SetMeta(ctx, next, len(exports), pageSize, exportListFilter{})
	ctx.JSON(http.StatusOK, result)
}

// Get godoc
// @Summary Read a background export
// @Description Reads the record of a background export (ADR 0031): its state (pending, running, completed, failed), the rows written so far, and until when its file can be fetched. Only whoever asked for the export can read it; to anyone else it does not exist (404).
// @Tags Exports
// @Produce json
// @Param id path string true "The export's ID"
// @Success 200 {object} entities.Export
// @Failure 404 {object} map[string]string
// @Router /exports/{id} [get]
func (ctrl *ExportController) Get(ctx *gin.Context) {
	export, err := ctrl.svc.Get(ctx.Request.Context(), ctx.Param("id"), exportRequester(ctx))
	if err != nil {
		exportError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, export)
}

// File godoc
// @Summary Fetch a completed export's file
// @Description Streams the CSV of a completed background export (ADR 0031). 409 until the export has completed, 410 once its file has expired (seven days after it completed), 404 to anyone but whoever asked for it.
// @Tags Exports
// @Produce text/csv
// @Param id path string true "The export's ID"
// @Success 200 {file} binary
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Failure 410 {object} map[string]string
// @Router /exports/{id}/file [get]
func (ctrl *ExportController) File(ctx *gin.Context) {
	requester := exportRequester(ctx)
	export, err := ctrl.svc.Get(ctx.Request.Context(), ctx.Param("id"), requester)
	if err != nil {
		exportError(ctx, err)
		return
	}
	// Checked before the first byte: once the body has started, a refusal
	// can no longer be told from a file.
	if err := export.Fetchable(time.Now().UTC()); err != nil {
		exportError(ctx, err)
		return
	}
	exportFileHeaders(ctx, export.FileName())
	ctx.Header("Content-Type", "text/csv; charset=utf-8")
	// The length is declared: if the stream breaks off, the status is
	// already sent, and a body shorter than its length is what tells the
	// caller the file is not whole.
	ctx.Header("Content-Length", strconv.FormatInt(export.Bytes, 10))
	ctx.Status(http.StatusOK)
	if err := ctrl.svc.WriteFile(ctx.Request.Context(), export.ID, requester, ctx.Writer); err != nil {
		_ = ctx.Error(err)
		ctx.Abort()
	}
}
