package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
)

// SyncController serves the FX refresh. The IANA registrar list and the
// Specification 5 labels are refreshed under /reference (ReferenceController).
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

		syncGroup.PUT("fx/:currency", controller.SyncFX)

	}
	return controller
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
