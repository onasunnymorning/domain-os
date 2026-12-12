package rest

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// EPPPoliciesController manages the EPP policies and their assignment to
// registrars and registrar families (ADR 0019,
// docs/epp/POLICY_REFERENCE.md § Policies). Every endpoint needs the
// epp:policy:admin permission. Changes reach running EPP servers within
// their credential refresh interval.
type EPPPoliciesController struct {
	svc interfaces.EPPPolicyService
}

// NewEPPPoliciesController registers the routes under /epp/policies,
// /registrars/:clid/epp/policy and /registrar-families/:name/epp/policy.
func NewEPPPoliciesController(e *gin.Engine, svc interfaces.EPPPolicyService, handler gin.HandlerFunc) *EPPPoliciesController {
	ctrl := &EPPPoliciesController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeEPPPolicyAdmin) {
			ctx.Next()
		}
	}
	p := e.Group("/epp/policies", handler, permitted)
	{
		p.GET("", ctrl.ListPolicies)
		p.GET(":name", ctrl.GetPolicy)
		p.PUT(":name", ctrl.SavePolicy)
		p.DELETE(":name", ctrl.DeletePolicy)
	}
	e.PUT("/registrar-families/:name/epp/policy", handler, permitted, ctrl.AssignFamilyPolicy)
	r := e.Group("/registrars/:clid/epp/policy", handler, permitted)
	{
		r.GET("", ctrl.GetRegistrarPolicy)
		r.PUT("", ctrl.AssignPolicy)
	}
	e.GET("/registrars/:clid/epp/create-outcomes", handler, permitted, ctrl.CreateOutcomes)
	return ctrl
}

// ListPolicies godoc
// @Summary List EPP policies
// @Description Every EPP policy, the built-in "default" and "probation" included.
// @Tags EPP
// @Produce json
// @Success 200 {array} entities.EPPPolicy
// @Failure 403
// @Router /epp/policies [get]
func (ctrl *EPPPoliciesController) ListPolicies(ctx *gin.Context) {
	ps, err := ctrl.svc.ListPolicies(ctx.Request.Context())
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, ps)
}

// GetPolicy godoc
// @Summary Get an EPP policy
// @Tags EPP
// @Produce json
// @Param name path string true "Policy name"
// @Success 200 {object} entities.EPPPolicy
// @Failure 404
// @Router /epp/policies/{name} [get]
func (ctrl *EPPPoliciesController) GetPolicy(ctx *gin.Context) {
	p, err := ctrl.svc.GetPolicy(ctx.Request.Context(), ctx.Param("name"))
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, p)
}

// SavePolicy godoc
// @Summary Create or replace an EPP policy
// @Description Every limit must be given: at least 1, except creates_per_day (0 is no cap), and each check burst at least check_names. The built-in policies can be changed this way too. With the header If-None-Match: * the save is create-only and an existing policy is 412, checked in the same transaction
// @Tags EPP
// @Accept json
// @Produce json
// @Param name path string true "Policy name: lower-case letters, digits and hyphens"
// @Param policy body commands.SaveEPPPolicyCommand true "The policy"
// @Success 200 {object} entities.EPPPolicy
// @Failure 400
// @Router /epp/policies/{name} [put]
func (ctrl *EPPPoliciesController) SavePolicy(ctx *gin.Context) {
	var cmd commands.SaveEPPPolicyCommand
	var err error
	if err = ctx.ShouldBindJSON(&cmd); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cmd.CreateOnly = createOnly(ctx)
	if cmd.ExpectedUpdatedAt, err = expectedVersion(ctx); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p, err := ctrl.svc.SavePolicy(ctx.Request.Context(), ctx.Param("name"), cmd)
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, p)
}

// DeletePolicy godoc
// @Summary Delete an EPP policy
// @Description A custom policy no registrar or family is assigned. The built-in policies cannot be deleted.
// @Tags EPP
// @Param name path string true "Policy name"
// @Success 204
// @Failure 404
// @Failure 409
// @Router /epp/policies/{name} [delete]
func (ctrl *EPPPoliciesController) DeletePolicy(ctx *gin.Context) {
	if err := ctrl.svc.DeletePolicy(ctx.Request.Context(), ctx.Param("name")); err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// GetRegistrarPolicy godoc
// @Summary What EPP policy applies to a registrar
// @Description The registrar's policy, and its family with the family's policy, if it is in one.
// @Tags EPP
// @Produce json
// @Param clid path string true "Registrar ClID"
// @Success 200 {object} entities.EPPRegistrarPolicy
// @Failure 404
// @Router /registrars/{clid}/epp/policy [get]
func (ctrl *EPPPoliciesController) GetRegistrarPolicy(ctx *gin.Context) {
	rp, err := ctrl.svc.RegistrarPolicy(ctx.Request.Context(), ctx.Param("clid"))
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, rp)
}

// AssignPolicy godoc
// @Summary Assign a registrar its EPP policy
// @Description "default", or an empty policy, removes the assignment.
// @Tags EPP
// @Accept json
// @Produce json
// @Param clid path string true "Registrar ClID"
// @Param assignment body commands.AssignEPPPolicyCommand true "The policy"
// @Success 200 {object} entities.EPPRegistrarPolicy
// @Failure 404
// @Router /registrars/{clid}/epp/policy [put]
func (ctrl *EPPPoliciesController) AssignPolicy(ctx *gin.Context) {
	var cmd commands.AssignEPPPolicyCommand
	if err := ctx.ShouldBindJSON(&cmd); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rp, err := ctrl.svc.AssignPolicy(ctx.Request.Context(), ctx.Param("clid"), cmd)
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, rp)
}

// CreateOutcomes godoc
// @Summary A registrar's daily domain create outcomes
// @Description For each UTC day: domain creates that created a domain, and those refused because the name is registered (2302), the basis for a fee on failed creates. Days with neither are left out. from and to default to the last 30 days, and may be at most 366 days apart.
// @Tags EPP
// @Produce json
// @Param clid path string true "Registrar ClID"
// @Param from query string false "First UTC day, YYYY-MM-DD"
// @Param to query string false "Last UTC day, YYYY-MM-DD"
// @Success 200 {array} entities.EPPCreateOutcomes
// @Failure 400
// @Failure 404
// @Router /registrars/{clid}/epp/create-outcomes [get]
func (ctrl *EPPPoliciesController) CreateOutcomes(ctx *gin.Context) {
	to := time.Now().UTC()
	from := to.AddDate(0, 0, -29)
	for _, q := range []struct {
		name string
		into *time.Time
	}{{"from", &from}, {"to", &to}} {
		if v := ctx.Query(q.name); v != "" {
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				ctx.JSON(http.StatusBadRequest, gin.H{"error": q.name + " must be a date, YYYY-MM-DD"})
				return
			}
			*q.into = t
		}
	}
	out, err := ctrl.svc.CreateOutcomes(ctx.Request.Context(), ctx.Param("clid"), from, to)
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, out)
}

// AssignFamilyPolicy godoc
// @Summary Assign a registrar family its EPP policy
// @Description The policy whose family limits cap the family's members together. An empty policy removes it: the family then only groups, and its members are not limited together. "default" is a policy like any other here.
// @Tags EPP
// @Accept json
// @Produce json
// @Param name path string true "Family name"
// @Param assignment body commands.AssignFamilyEPPPolicyCommand true "The policy"
// @Success 200 {object} entities.RegistrarFamily
// @Failure 404
// @Router /registrar-families/{name}/epp/policy [put]
func (ctrl *EPPPoliciesController) AssignFamilyPolicy(ctx *gin.Context) {
	var cmd commands.AssignFamilyEPPPolicyCommand
	if err := ctx.ShouldBindJSON(&cmd); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	f, err := ctrl.svc.AssignFamilyPolicy(ctx.Request.Context(), ctx.Param("name"), cmd)
	if err != nil {
		eppPolicyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, f)
}

// createOnly is the RFC 9110 way to say "do not replace": PUT with
// If-None-Match: * succeeds only if nothing is there yet.
func createOnly(ctx *gin.Context) bool {
	return ctx.GetHeader("If-None-Match") == "*"
}

// expectedVersion reads If-Match as the updated_at the client loaded (RFC
// 3339, optionally quoted as an entity tag), so a save made from a version
// since replaced is refused (412) rather than silently winning.
func expectedVersion(ctx *gin.Context) (*time.Time, error) {
	v := strings.Trim(strings.TrimSpace(ctx.GetHeader("If-Match")), `"`)
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return nil, fmt.Errorf("If-Match must be the updated_at that was read, in RFC 3339: %w", err)
	}
	return &t, nil
}

func eppPolicyError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrEPPPolicyNotFound), errors.Is(err, entities.ErrRegistrarFamilyNotFound),
		errors.Is(err, entities.ErrRegistrarNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrEPPPolicyBuiltIn), errors.Is(err, entities.ErrEPPPolicyInUse):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	// A failed If-None-Match or If-Match precondition is 412 (RFC 9110 §13.1),
	// so standard conditional-write clients recognise it; 409 is kept for
	// conflicts of state (in use).
	case errors.Is(err, entities.ErrEPPPolicyExists), errors.Is(err, entities.ErrEPPPolicyChanged):
		ctx.JSON(http.StatusPreconditionFailed, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrInvalidEPPPolicy), errors.Is(err, entities.ErrInvalidCreateOutcomeRange):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "the EPP policy request failed"})
	}
}
