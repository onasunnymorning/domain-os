package rest

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarTerminationController serves the termination cases the
// reconcile job opens (ADR 0028, decision 8). A case is opened by the job;
// here it is read, and an operator records where its domains are to land.
// Recording that is a platform action (registry:platform:admin): it
// decides the sponsor of a registrar's whole gTLD portfolio, across every
// operator's TLDs.
type RegistrarTerminationController struct {
	svc          interfaces.RegistrarReconcileService
	destinations interfaces.RegistrarTerminationService
}

// NewRegistrarTerminationController registers the endpoints.
func NewRegistrarTerminationController(e *gin.Engine, svc interfaces.RegistrarReconcileService, destinations interfaces.RegistrarTerminationService, handler gin.HandlerFunc) *RegistrarTerminationController {
	controller := &RegistrarTerminationController{svc: svc, destinations: destinations}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistryPlatformAdmin) {
			ctx.Next()
		}
	}
	g := e.Group("/registrar-termination-cases", handler)
	{
		g.GET("", controller.List)
		g.PUT("/:id/destination", permitted, controller.SetDestination)
	}
	return controller
}

// SetDestination godoc
// @Summary Record where a terminated registrar's gTLD domains are to land
// @Description Records the gaining registrar, by IANA ID, for an open termination case (ADR 0028): one registrar for every gTLD of the case, or one per set of TLDs where ICANN split them. A single destination that lists no TLD gains them all. Between them the destinations must cover every gTLD of the case exactly once. A gaining registrar that is not on the platform yet is provisioned from the directory when Provision carries its abuse contact email and an address, and refused (409) otherwise. Recording a destination again replaces the earlier one. It moves no domain: it raises registrar.termination_destination_set, and the case stays open until the bulk transfer has run. Needs the registry:platform:admin permission.
// @Tags Registrars
// @Accept json
// @Produce json
// @Param id path int true "Case ID"
// @Param destination body commands.SetTerminationDestinationCommand true "The gaining registrar or registrars"
// @Success 200 {object} entities.RegistrarTerminationCase
// @Failure 400
// @Failure 403
// @Failure 404
// @Failure 409
// @Failure 500
// @Router /registrar-termination-cases/{id}/destination [put]
func (ctrl *RegistrarTerminationController) SetDestination(ctx *gin.Context) {
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "the case ID is a positive number"})
		return
	}
	var cmd commands.SetTerminationDestinationCommand
	if err := ctx.ShouldBindJSON(&cmd); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c, err := ctrl.destinations.SetDestination(ctx.Request.Context(), id, &cmd)
	switch {
	case err == nil:
		ctx.JSON(http.StatusOK, c)
	case errors.Is(err, entities.ErrTerminationCaseNotFound), errors.Is(err, entities.ErrDirectoryRegistrarNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrTerminationCaseClosed), errors.Is(err, entities.ErrTerminationDestinationNotOnPlatform),
		errors.Is(err, entities.ErrDirectoryRegistrarReserved):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrInvalidTerminationDestination), errors.Is(err, entities.ErrInvalidRegistrar):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// List godoc
// @Summary List registrar termination cases
// @Description Lists the cases opened for registrars whose accreditation IANA lists as terminated (ADR 0028), newest first, each with the gTLD domains the registrar sponsored when the case was opened. Open cases only, unless all=true. A case locks nothing and moves nothing: it tracks a termination until the registrar's domains have landed with a gaining registrar.
// @Tags Registrars
// @Param all query bool false "Include closed cases"
// @Produce json
// @Success 200 {array} entities.RegistrarTerminationCase
// @Failure 500
// @Router /registrar-termination-cases [get]
func (ctrl *RegistrarTerminationController) List(ctx *gin.Context) {
	cases, err := ctrl.svc.ListTerminationCases(ctx.Request.Context(), ctx.Query("all") != "true")
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}
	if cases == nil {
		cases = []*entities.RegistrarTerminationCase{}
	}
	ctx.JSON(200, cases)
}
