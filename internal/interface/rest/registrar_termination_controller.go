package rest

import (
	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarTerminationController serves the termination cases the
// reconcile job opens (ADR 0028, decision 8). It only reads: a case is
// opened by the job, and recording where its domains go comes with the
// destination.
type RegistrarTerminationController struct {
	svc interfaces.RegistrarReconcileService
}

// NewRegistrarTerminationController registers the endpoints.
func NewRegistrarTerminationController(e *gin.Engine, svc interfaces.RegistrarReconcileService, handler gin.HandlerFunc) *RegistrarTerminationController {
	controller := &RegistrarTerminationController{svc: svc}
	e.Group("/registrar-termination-cases", handler).GET("", controller.List)
	return controller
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
