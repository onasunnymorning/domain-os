package rest

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistryReportController serves what is stored of ICANN's monthly
// registry reports on the admin API (ADR 0029 decision 4): the TLDs that
// have reports, the versions of each month, what was read from a version,
// its original bytes, and the withdrawal of a published version. All of it
// is a platform action under registry:policy:admin: it shows quarantined
// and withdrawn versions, every column of the originals and the activity
// report, none of which is on the public list of ADR 0029 decision 2.
// Nothing here is public, and the public binary has none of these routes.
type RegistryReportController struct {
	svc interfaces.RegistryReportAdminService
}

// NewRegistryReportController registers the routes under /reference.
func NewRegistryReportController(e *gin.Engine, svc interfaces.RegistryReportAdminService, handler gin.HandlerFunc) *RegistryReportController {
	ctrl := &RegistryReportController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
			ctx.Next()
		}
	}
	g := e.Group("/reference/registry-reports", handler, permitted)
	{
		g.GET("", ctrl.Series)
		g.GET("/tlds/:tld", ctrl.Coverage)
		g.GET("/files/:id", ctrl.File)
		g.GET("/files/:id/original", ctrl.Original)
		g.POST("/files/:id/withdraw", ctrl.Withdraw)
	}
	return ctrl
}

type registryReportSeriesResponse struct {
	Series []entities.RegistryReportSeries `json:"series"`
}

type registryReportCoverageResponse struct {
	TLD      string                            `json:"tld"`
	Coverage []entities.RegistryReportCoverage `json:"coverage"`
}

// registryReportFileID reads the :id of a route, answering 400 itself when
// it is not a positive number.
func registryReportFileID(ctx *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil || id < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "the file ID must be a positive number"})
		return 0, false
	}
	return id, true
}

// registryReportError answers for the refusals every route shares.
func registryReportError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrRegistryReportFileNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrRegistryReportFileTransition):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrReferenceEntryInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// Series godoc
// @Summary The registry reports stored, by TLD and kind
// @Description Sums up what is stored of ICANN's monthly registry reports (ADR 0029): one line per TLD and kind of report (transactions, activity) with the number of months, the first and the latest month, how many versions are published, quarantined, superseded and withdrawn, and when the newest was fetched. A TLD is listed once a report is stored for it, which is also what makes the refresh-registry-reports schedule follow it. Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce json
// @Success 200 {object} registryReportSeriesResponse
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registry-reports [get]
func (ctrl *RegistryReportController) Series(ctx *gin.Context) {
	series, err := ctrl.svc.Series(ctx.Request.Context())
	if err != nil {
		registryReportError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, registryReportSeriesResponse{Series: series})
}

// Coverage godoc
// @Summary The versions stored of one TLD's registry reports
// @Description Lists what is stored of one TLD's monthly registry reports (ADR 0029 decision 4), per month and kind, oldest month first: every version received with its state (published, quarantined, superseded, withdrawn), its problems when quarantined, where and when it was fetched, its digest and its totals, and which version is published. A month ICANN had no report for, or whose file was refused, has no version and is not listed. A TLD with nothing stored is an empty list. Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce json
// @Param tld path string true "The TLD, as an A-label or in Unicode"
// @Success 200 {object} registryReportCoverageResponse
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registry-reports/tlds/{tld} [get]
func (ctrl *RegistryReportController) Coverage(ctx *gin.Context) {
	coverage, err := ctrl.svc.Coverage(ctx.Request.Context(), ctx.Param("tld"))
	if err != nil {
		registryReportError(ctx, err)
		return
	}
	tld := ctx.Param("tld")
	if len(coverage) > 0 {
		tld = coverage[0].TLD
	}
	ctx.JSON(http.StatusOK, registryReportCoverageResponse{TLD: tld, Coverage: coverage})
}

// File godoc
// @Summary One version of a registry report, with what was read from it
// @Description Returns one stored version of a registry report (ADR 0029 decision 4), in whatever state it is, with what was read from it: for a transactions report the registrars' rows (IANA ID, the name as the registry wrote it, total-domains and the class the row was given), for an activity report its fields in the order of the file's header (a count, or the text CZDS under zfa-passwords). Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce json
// @Param id path int true "The version's ID"
// @Success 200 {object} entities.RegistryReportFileDetail
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registry-reports/files/{id} [get]
func (ctrl *RegistryReportController) File(ctx *gin.Context) {
	id, ok := registryReportFileID(ctx)
	if !ok {
		return
	}
	detail, err := ctrl.svc.File(ctx.Request.Context(), id)
	if err != nil {
		registryReportError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, detail)
}

// Original godoc
// @Summary The bytes of one version of a registry report, as received
// @Description Returns the file of one stored version exactly as ICANN served it (ADR 0029 decision 4), as a CSV download named after the TLD, kind, month and version. Its SHA-256 is the version's sha256. Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce text/csv
// @Param id path int true "The version's ID"
// @Success 200 {file} binary
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registry-reports/files/{id}/original [get]
func (ctrl *RegistryReportController) Original(ctx *gin.Context) {
	id, ok := registryReportFileID(ctx)
	if !ok {
		return
	}
	file, body, err := ctrl.svc.Original(ctx.Request.Context(), id)
	if err != nil {
		registryReportError(ctx, err)
		return
	}
	// Every part of the name is the domain's: an A-label, a kind, digits.
	name := fmt.Sprintf("%s-%s-%s-en.v%d.csv", file.TLD, file.Kind, file.Month.Compact(), file.Version)
	ctx.Header("Content-Disposition", "attachment; filename=\""+name+"\"")
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Data(http.StatusOK, "text/csv; charset=utf-8", body)
}

// Withdraw godoc
// @Summary Withdraw a published version of a registry report
// @Description Takes back the published version with this ID (ADR 0029 decision 4): it becomes withdrawn, and the version it had superseded is published again, with the time of the withdrawal as its publication time; with no predecessor the month is left without a published version. The withdrawn version and its bytes are kept, and fetching the same bytes again does not publish them again. Only a published version can be withdrawn (409 otherwise). Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce json
// @Param id path int true "The version's ID"
// @Success 200 {object} entities.RegistryReportWithdrawn
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registry-reports/files/{id}/withdraw [post]
func (ctrl *RegistryReportController) Withdraw(ctx *gin.Context) {
	id, ok := registryReportFileID(ctx)
	if !ok {
		return
	}
	withdrawn, err := ctrl.svc.Withdraw(ctx.Request.Context(), id)
	if err != nil {
		registryReportError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, withdrawn)
}
