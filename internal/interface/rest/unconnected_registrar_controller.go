package rest

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// UnconnectedRegistrarController serves the rules for registrars that are
// not connected (ADR 0028, decision 5): reading them and where registrars
// stand is open to any authenticated caller; changing them is a platform
// action under registry:policy:admin.
type UnconnectedRegistrarController struct {
	svc interfaces.UnconnectedRegistrarService
}

// NewUnconnectedRegistrarController registers the routes.
func NewUnconnectedRegistrarController(e *gin.Engine, svc interfaces.UnconnectedRegistrarService, handler gin.HandlerFunc) *UnconnectedRegistrarController {
	ctrl := &UnconnectedRegistrarController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
			ctx.Next()
		}
	}
	g := e.Group("/unconnected-registrar-rules", handler)
	{
		g.GET("", ctrl.Get)
		g.PUT("", permitted, ctrl.Set)
		g.GET("/standing", ctrl.Standing)
	}
	return ctrl
}

// unconnectedRegistrarRulesRequest is the body of PUT
// /unconnected-registrar-rules. Every field is required, so that a
// forgotten one is not read as zero, which holds at once.
type unconnectedRegistrarRulesRequest struct {
	AutoRenewDays    *int `json:"autoRenewDays" binding:"required"`
	AutoRenewLimit   *int `json:"autoRenewLimit" binding:"required"`
	PollQueueWarning *int `json:"pollQueueWarning" binding:"required"`
}

// Get godoc
// @Summary The rules for registrars that are not connected
// @Description The bounds within which a registrar that is provisioned or onboarding has its domains auto-renewed (days since it was created, and a number of renewals), and the number of queued poll messages at which it is reported (ADR 0028). The defaults (90 days, 500 renewals, 1000 messages) until they are set; updatedAt is then the zero time.
// @Tags Registrars
// @Produce json
// @Success 200 {object} entities.UnconnectedRegistrarRules
// @Failure 500
// @Router /unconnected-registrar-rules [get]
func (ctrl *UnconnectedRegistrarController) Get(ctx *gin.Context) {
	rules, err := ctrl.svc.Rules(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, rules)
}

// Set godoc
// @Summary Set the rules for registrars that are not connected
// @Description Sets the three bounds; all are required. autoRenewDays (0 to 730) and autoRenewLimit (0 to 1000000): 0 holds at once. pollQueueWarning: 1 to 10000000. Setting the rules releases every auto-renew hold, so the next expiry run decides each registrar again under the new bounds: a registrar still past a bound is held again and its event raised again. Needs the registry:policy:admin permission.
// @Tags Registrars
// @Accept json
// @Produce json
// @Param rules body unconnectedRegistrarRulesRequest true "The bounds"
// @Success 200 {object} entities.UnconnectedRegistrarRules
// @Failure 400
// @Failure 403
// @Failure 500
// @Router /unconnected-registrar-rules [put]
func (ctrl *UnconnectedRegistrarController) Set(ctx *gin.Context) {
	var req unconnectedRegistrarRulesRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rules, err := ctrl.svc.SetRules(ctx.Request.Context(), entities.UnconnectedRegistrarRules{
		AutoRenewDays: *req.AutoRenewDays, AutoRenewLimit: *req.AutoRenewLimit, PollQueueWarning: *req.PollQueueWarning,
	})
	switch {
	case errors.Is(err, entities.ErrInvalidUnconnectedRegistrarRules):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, rules)
	}
}

// Standing godoc
// @Summary Where registrars that are not connected stand against the rules
// @Description The registrars whose expiry processing is held (their domains are neither renewed nor expired), with when and why, and the poll queue of every registrar that is not connected and has messages waiting, deepest first, with the warning threshold in force.
// @Tags Registrars
// @Produce json
// @Success 200 {object} queries.UnconnectedRegistrarStanding
// @Failure 500
// @Router /unconnected-registrar-rules/standing [get]
func (ctrl *UnconnectedRegistrarController) Standing(ctx *gin.Context) {
	standing, err := ctrl.svc.Standing(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, standing)
}
