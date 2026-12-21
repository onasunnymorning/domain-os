package rest

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceController serves the ecosystem reference data (ADR 0027): what
// ICANN and IANA publish about TLDs and operators, for suggestions only.
// Reading is open to any authenticated caller (the data is public);
// refreshing is a platform action under registry:policy:admin.
type ReferenceController struct {
	svc interfaces.ReferenceService
}

// NewReferenceController registers the reference routes.
func NewReferenceController(e *gin.Engine, svc interfaces.ReferenceService, handler gin.HandlerFunc) *ReferenceController {
	ctrl := &ReferenceController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
			ctx.Next()
		}
	}
	g := e.Group("/reference", handler)
	{
		g.GET("", ctrl.Status)
		g.GET("/tlds/:name", ctrl.LookupTLD)
		g.GET("/operators", ctrl.SearchOperators)
		g.POST("/refresh", permitted, ctrl.Refresh)
	}
	return ctrl
}

// referenceStatusResponse lists every source this version knows.
type referenceStatusResponse struct {
	Sources []entities.ReferenceSourceStatus `json:"sources"`
}

// Status godoc
// @Summary The freshness of the reference sources
// @Description Every reference source this version knows (ADR 0027: icann-gtlds, iana-tlds, iana-rdap-bootstrap, iana-rdap): whether the installation fetches it, when its publisher generated what is stored, when this registry last fetched it, from where, and how many entries it holds. A source never fetched has a null stored status.
// @Tags Reference
// @Produce json
// @Success 200 {object} referenceStatusResponse
// @Failure 500 {object} map[string]string
// @Router /reference [get]
func (ctrl *ReferenceController) Status(ctx *gin.Context) {
	sources, err := ctrl.svc.Status(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, referenceStatusResponse{Sources: sources})
}

// LookupTLD godoc
// @Summary What the reference sources say about a TLD
// @Description Looks a TLD up (A-label or Unicode, with or without a dot) in the stored reference sources: its Registry Agreement from ICANN's gtlds.json (gtldContract) and what IANA publishes about it in the root (rootTld: U-label, RDAP base URL, and IANA's RDAP record with the manager, the administrative and technical contacts, name servers, DS records and the registry's URL). Each fact comes with the freshness of its source, and the RDAP record with its own fetch time. It answers from what is stored and never asks a publisher. A TLD a source does not list is not an error: that fact is null, and a source never fetched has a null status too. suggestedType is generic for a TLD with a Registry Agreement and country-code for a root TLD without one that is two letters or an IDN. The contacts are the TLD's, often its back-end provider's and not its operator's. Suggestions only: nothing here changes or restricts what the registry does.
// @Tags Reference
// @Produce json
// @Param name path string true "TLD name"
// @Success 200 {object} entities.TLDReference
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/tlds/{name} [get]
func (ctrl *ReferenceController) LookupTLD(ctx *gin.Context) {
	ref, err := ctrl.svc.LookupTLD(ctx.Request.Context(), ctx.Param("name"))
	switch {
	case errors.Is(err, entities.ErrReferenceEntryInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, ref)
	}
}

// SearchOperators godoc
// @Summary Registry operators known from the reference sources
// @Description The operators holding a Registry Agreement in force according to ICANN's gtlds.json, by name, each with its contracted gTLDs. search matches anywhere in the name, case-insensitively. Paged by cursor.
// @Tags Reference
// @Produce json
// @Param search query string false "Part of the operator's name"
// @Param pagesize query int false "Page size"
// @Param cursor query string false "Cursor"
// @Success 200 {object} response.ListItemResult
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/operators [get]
func (ctrl *ReferenceController) SearchOperators(ctx *gin.Context) {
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
	query := queries.ListReferenceOperatorsQuery{Search: ctx.Query("search"), PageSize: pageSize, PageCursor: cursor}
	operators, err := ctrl.svc.SearchOperators(ctx.Request.Context(), query)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// The service returns one item past the page size when there is a next
	// page; the cursor is the last name of this one.
	next := ""
	if pageSize > 0 && len(operators) > pageSize {
		operators = operators[:pageSize]
		next = operators[pageSize-1].Name
	}
	result := response.ListItemResult{Data: operators}
	result.SetMeta(ctx, next, len(operators), pageSize, query)
	ctx.JSON(http.StatusOK, result)
}

// Refresh godoc
// @Summary Refresh the reference sources now
// @Description Fetches every enabled reference source that is published as a file (gtlds.json, IANA's root list, the RDAP bootstrap file) and stores each one its publisher has regenerated, as the refresh-reference-data schedule does. IANA's RDAP records are one request per TLD at one a second, so they are fetched only by the schedule: that source is reported as deferred, with what is stored. Needs the registry:policy:admin permission. 502 when a source could not be fetched or stored (the result says which); the sources that succeeded in the same run are stored.
// @Tags Reference
// @Produce json
// @Success 200 {object} queries.ReferenceRefreshResult
// @Failure 403 {object} map[string]string
// @Failure 502 {object} map[string]interface{}
// @Router /reference/refresh [post]
func (ctrl *ReferenceController) Refresh(ctx *gin.Context) {
	result, err := ctrl.svc.Refresh(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "result": result})
		return
	}
	ctx.JSON(http.StatusOK, result)
}
