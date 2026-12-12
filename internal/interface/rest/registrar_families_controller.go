package rest

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarFamiliesController manages registrar families (ADR 0025). Any
// authenticated caller may read them: which family a registrar is in is
// shown wherever registrars are. Changing one needs the
// registrar:families:admin permission: a family is platform-wide, so tenant
// membership cannot scope a change to it. A family's EPP policy is assigned
// under epp:policy:admin (EPPPoliciesController), and that permission is
// needed as well to change the members of a family that has one, or to
// delete it: either changes who is limited.
type RegistrarFamiliesController struct {
	svc interfaces.RegistrarFamilyService
}

// NewRegistrarFamiliesController registers the routes under
// /registrar-families, and /registrars/:clid/family.
func NewRegistrarFamiliesController(e *gin.Engine, svc interfaces.RegistrarFamilyService, handler gin.HandlerFunc) *RegistrarFamiliesController {
	ctrl := &RegistrarFamiliesController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistrarFamiliesAdmin) {
			ctx.Next()
		}
	}
	f := e.Group("/registrar-families", handler)
	{
		f.GET("", ctrl.ListFamilies)
		f.GET(":name", ctrl.GetFamily)
		f.PUT(":name", permitted, ctrl.SaveFamily)
		f.DELETE(":name", permitted, ctrl.DeleteFamily)
	}
	e.GET("/registrars/:clid/family", handler, ctrl.GetRegistrarFamily)
	return ctrl
}

// ListFamilies godoc
// @Summary List registrar families
// @Description Every registrar family with its members. Any authenticated caller may read them; changing one needs registrar:families:admin.
// @Tags Registrar Families
// @Produce json
// @Success 200 {array} entities.RegistrarFamily
// @Router /registrar-families [get]
func (ctrl *RegistrarFamiliesController) ListFamilies(ctx *gin.Context) {
	fs, err := ctrl.svc.ListFamilies(ctx.Request.Context())
	if err != nil {
		registrarFamilyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, fs)
}

// GetFamily godoc
// @Summary Get a registrar family
// @Tags Registrar Families
// @Produce json
// @Param name path string true "Family name"
// @Success 200 {object} entities.RegistrarFamily
// @Failure 404
// @Router /registrar-families/{name} [get]
func (ctrl *RegistrarFamiliesController) GetFamily(ctx *gin.Context) {
	f, err := ctrl.svc.GetFamily(ctx.Request.Context(), ctx.Param("name"))
	if err != nil {
		registrarFamilyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, f)
}

// GetRegistrarFamily godoc
// @Summary The registrar family a registrar is in
// @Description The family the registrar is a member of; 204 when it is in none.
// @Tags Registrar Families
// @Produce json
// @Param clid path string true "Registrar ClID"
// @Success 200 {object} entities.RegistrarFamily
// @Success 204
// @Failure 404
// @Router /registrars/{clid}/family [get]
func (ctrl *RegistrarFamiliesController) GetRegistrarFamily(ctx *gin.Context) {
	f, err := ctrl.svc.FamilyOf(ctx.Request.Context(), ctx.Param("clid"))
	if err != nil {
		registrarFamilyError(ctx, err)
		return
	}
	if f == nil {
		ctx.Status(http.StatusNoContent)
		return
	}
	ctx.JSON(http.StatusOK, f)
}

// SaveFamily godoc
// @Summary Create or replace a registrar family
// @Description Needs the registrar:families:admin permission. Its members are replaced. A registrar is in at most one family. The family's EPP policy is kept: assign it with PUT /registrar-families/{name}/epp/policy; a field the family does not have, policy included, is 400. Changing the members of a family that has an EPP policy also needs epp:policy:admin (403). With the header If-None-Match: * the save is create-only and an existing family is 412; with If-Match set to the updated_at that was read, a family saved since is 412. Both are checked in the same transaction as the save.
// @Tags Registrar Families
// @Accept json
// @Produce json
// @Param name path string true "Family name: lower-case letters, digits and hyphens"
// @Param family body commands.SaveRegistrarFamilyCommand true "The family"
// @Success 200 {object} entities.RegistrarFamily
// @Failure 400
// @Failure 403
// @Failure 404
// @Failure 409
// @Failure 412
// @Router /registrar-families/{name} [put]
func (ctrl *RegistrarFamiliesController) SaveFamily(ctx *gin.Context) {
	var cmd commands.SaveRegistrarFamilyCommand
	// Unknown fields are refused, so a body that names a policy, as this
	// endpoint's predecessor took one, is not accepted and then ignored.
	dec := json.NewDecoder(ctx.Request.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(&cmd)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cmd.MayChangeEPPLimits = hasAuthScope(ctx, ScopeEPPPolicyAdmin)
	cmd.CreateOnly = createOnly(ctx)
	if cmd.ExpectedUpdatedAt, err = expectedVersion(ctx); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	f, err := ctrl.svc.SaveFamily(ctx.Request.Context(), ctx.Param("name"), cmd)
	if err != nil {
		registrarFamilyError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, f)
}

// DeleteFamily godoc
// @Summary Delete a registrar family
// @Description Needs the registrar:families:admin permission, and epp:policy:admin as well for a family that has an EPP policy. Its members belong to no family afterwards.
// @Tags Registrar Families
// @Param name path string true "Family name"
// @Success 204
// @Failure 403
// @Failure 404
// @Router /registrar-families/{name} [delete]
func (ctrl *RegistrarFamiliesController) DeleteFamily(ctx *gin.Context) {
	cmd := commands.DeleteRegistrarFamilyCommand{MayChangeEPPLimits: hasAuthScope(ctx, ScopeEPPPolicyAdmin)}
	if err := ctrl.svc.DeleteFamily(ctx.Request.Context(), ctx.Param("name"), cmd); err != nil {
		registrarFamilyError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func registrarFamilyError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrRegistrarFamilyNotFound), errors.Is(err, entities.ErrRegistrarNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrRegistrarInFamily):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrRegistrarFamilyLimited):
		ctx.JSON(http.StatusForbidden, gin.H{"error": err.Error() + "; this also requires the " + ScopeEPPPolicyAdmin + " permission"})
	// A failed If-None-Match or If-Match precondition is 412 (RFC 9110
	// §13.1); 409 is kept for a conflict of state (in another family).
	case errors.Is(err, entities.ErrRegistrarFamilyExists), errors.Is(err, entities.ErrRegistrarFamilyChanged):
		ctx.JSON(http.StatusPreconditionFailed, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrInvalidRegistrarFamily):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "the registrar family request failed"})
	}
}
