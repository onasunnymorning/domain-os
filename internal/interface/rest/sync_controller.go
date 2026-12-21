package rest

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// SyncController is the controller for Sync endpoints
type SyncController struct {
	syncService interfaces.SyncService
}

// SyncResult is the successful result of a sync endpoint
type SyncResult struct {
	Message string `json:"Message"`
}

// NewSyncController creates a new SyncController and registers the endpoints
func NewSyncController(e *gin.Engine, syncService interfaces.SyncService, handler gin.HandlerFunc) *SyncController {
	controller := &SyncController{
		syncService: syncService,
	}

	syncGroup := e.Group("/sync", handler)

	{

		syncGroup.PUT("icann-spec5", controller.SyncSpec5)
		syncGroup.PUT("iana-registrars", controller.SyncRegistrars)
		syncGroup.PUT("fx/:currency", controller.SyncFX)

	}
	return controller
}

// forcedReplace reads force from the query. Forcing a replace overrides
// the guard against a truncated list, so it is a platform action under
// registry:policy:admin; ok is false when the request was refused.
func forcedReplace(ctx *gin.Context) (force, ok bool) {
	if ctx.Query("force") != "true" {
		return false, true
	}
	if !requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
		return false, false
	}
	return true, true
}

// syncError answers a failed sync: 409 when the fetched list was refused
// and nothing changed, 500 otherwise.
func syncError(ctx *gin.Context, err error) {
	if errors.Is(err, entities.ErrReferenceShrunk) {
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error(), "hint": "nothing was changed; repeat with force=true to replace the stored list with a shorter one"})
		return
	}
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

// SyncSpec5 godoc
// @Summary Sync Spec5 labels from ICANN XML and replace current entries with the new ones
// @Description Reads in the spec5 labels from ICANN XML repository (https://www.icann.org/sites/default/files/packages/reserved-names/ReservedNames.xml) and refreshes the database.
// @Description This will replace all spec5Labels in the database. Its recommended to first backup the current spec5Labels.
// @Description Use this endpoint when there is an update to the spec5 policy by ICANN. See this webpage for reference (https://www.icann.org/reserved-names-en).
// @Description Expect this endpoint to be slow, as it downloads and processes the XML file from another server and then updates the database.
// @Tags Sync
// @Produce json
// @Success 200 {object} SyncResult
// @Description The replace is one transaction. A fetched list that is empty, or more than a tenth shorter than the stored one, is refused with 409 and nothing changes: it is far likelier a truncated file than a real change. force=true replaces with a shorter (never an empty) list, and needs the registry:policy:admin permission.
// @Param force query bool false "Replace even when the fetched list is much shorter than the stored one"
// @Failure 403
// @Failure 409
// @Failure 500
// @Router /sync/icann-spec5 [put]
func (ctrl *SyncController) SyncSpec5(ctx *gin.Context) {
	force, ok := forcedReplace(ctx)
	if !ok {
		return
	}
	if err := ctrl.syncService.RefreshSpec5Labels(ctx.Request.Context(), force); err != nil {
		syncError(ctx, err)
		return
	}

	result := &SyncResult{Message: "Successfully synced spec5 labels"}

	ctx.JSON(200, result)
}

// SyncRegistrars godoc
// @Summary Sync Registrars from IANA repository and replace the existing ones with the new ones
// @Description Reads in the registrars from IANA XML repository (https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml) and refreshes the database.
// @Description This will replace all IANARegistrars in the database. Its recommended to first backup the current IANARegistrars.
// @Description Use this endpoint when there is an update to the IANA registrar list or you are notified by ICANN of a termination of a registrar.
// @Description Expect this endpoint to be slow, as it downloads and processes the XML file from another server and then updates the database.
// @Tags Sync
// @Produce json
// @Success 200 {object} SyncResult
// @Description The replace is one transaction. A fetched list that is empty, or more than a tenth shorter than the stored one, is refused with 409 and nothing changes: it is far likelier a truncated file than a real change. force=true replaces with a shorter (never an empty) list, and needs the registry:policy:admin permission.
// @Param force query bool false "Replace even when the fetched list is much shorter than the stored one"
// @Failure 403
// @Failure 409
// @Failure 500
// @Router /sync/iana-registrars [put]
func (ctrl *SyncController) SyncRegistrars(ctx *gin.Context) {
	force, ok := forcedReplace(ctx)
	if !ok {
		return
	}
	if err := ctrl.syncService.RefreshIANARegistrars(ctx.Request.Context(), force); err != nil {
		syncError(ctx, err)
		return
	}

	result := &SyncResult{Message: "Successfully synced IANA registrars"}

	ctx.JSON(200, result)
}

// SyncFX godoc
// @Summary Sync FX rates from Frankfurter to the database
// @Description Reads in the latest exchange rates from the Frankfurter API (https://frankfurter.dev/) and refreshes the database.
// @Description This atomically replaces all FX rates for the given base currency. No API key is required.
// @Description The scheduled update-fx workflow does this daily for every phase base currency; use this endpoint for ad-hoc refreshes.
// @Description Expect this endpoint to be slower than a local read, as it queries an external API before updating the database.
// @Tags Sync
// @Produce json
// @Param currency path string true "The base currency to sync"
// @Success 200 {object} SyncResult
// @Failure 500
// @Router /sync/fx/{currency} [put]
func (ctrl *SyncController) SyncFX(ctx *gin.Context) {
	baseCurrency := ctx.Param("currency")
	err := ctrl.syncService.RefreshFXRates(ctx.Request.Context(), baseCurrency)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	result := &SyncResult{Message: "Successfully synced FX rates"}

	ctx.JSON(200, result)
}
