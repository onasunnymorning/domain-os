package rest

import (
	"io"
	"strconv"
	"time"

	"errors"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"

	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RegistrarController is the controller for TLD endpoints
type RegistrarController struct {
	ianaRegistrarService interfaces.IANARegistrarService
	rarService           interfaces.RegistrarService
}

// NewRegistrarController creates a new RegistrarController
func NewRegistrarController(e *gin.Engine, rarService interfaces.RegistrarService, ianaRegistrarService interfaces.IANARegistrarService, handler gin.HandlerFunc) *RegistrarController {
	controller := &RegistrarController{
		ianaRegistrarService: ianaRegistrarService,
		rarService:           rarService,
	}

	rarGroup := e.Group("/registrars", handler)
	{
		rarGroup.GET(":clid", controller.GetByClID)
		rarGroup.GET("gurid/:gurid", controller.GetByGurID)
		rarGroup.GET("", controller.List)
		rarGroup.GET("count", controller.GetRegistrarCount)
		rarGroup.POST("", controller.Create)
		rarGroup.POST("/bulk", controller.BulkCreate)
		// Provision a registrar from the directory of IANA registrars (ADR 0028)
		rarGroup.POST("/provision", controller.Provision)
		rarGroup.PUT(":clid", controller.UpdateRegistrar)
		rarGroup.PUT(":clid/status/:status", controller.SetRegistrarStatus)
		// The connection state decides whether any of the registrar's
		// logins is admitted over EPP (ADR 0028), so it takes the
		// permission that manages those logins: without it, this route
		// would lock a registrar out, or let one in, for less than
		// disabling or enabling a login takes.
		eppAdmin := func(ctx *gin.Context) {
			if requireAuthScope(ctx, ScopeEPPCredentialsAdmin) {
				ctx.Next()
			}
		}
		rarGroup.PUT(":clid/connection/:connection", eppAdmin, controller.SetRegistrarConnection)
		// Set IANA status for a registrar
		rarGroup.PUT(":clid/iana_status/:status", controller.SetRegistrarIANAStatus)
		// Whether the registrar passed TMCH integration testing decides
		// whether its registrations under claims are accepted, on every
		// TLD: a platform permission, the one that refreshes the TMCH data.
		tmchAdmin := func(ctx *gin.Context) {
			if requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
				ctx.Next()
			}
		}
		rarGroup.PUT(":clid/tmch-tested", tmchAdmin, controller.SetRegistrarTMCHTested)
		rarGroup.DELETE(":clid/tmch-tested", tmchAdmin, controller.ClearRegistrarTMCHTested)
		// REQUEST REMOVAL rarGroup.POST(":gurid", controller.CreateRegistrarByGurID)
		rarGroup.DELETE(":clid", controller.DeleteRegistrarByClID)
	}

	e.POST("/registrars-bulk", handler, controller.BulkCreate)

	return controller
}

// GetByClID godoc
// @Summary Get a Registrar by name
// @Description Get a Registrar by name
// @Tags Registrars
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Success 200 {object} entities.Registrar
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /registrars/{clid} [get]
func (ctrl *RegistrarController) GetByClID(ctx *gin.Context) {
	clid := ctx.Param("clid")

	rar, err := ctrl.rarService.GetByClID(ctx.Request.Context(), clid, true)
	if err != nil {
		if errors.Is(err, entities.ErrRegistrarNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, rar)
}

// GetByGurID godoc
// @Summary Get a Registrar by GurID
// @Description Get a Registrar by GurID
// @Tags Registrars
// @Produce json
// @Param gurid path int true "Registrar GurID"
// @Success 200 {object} entities.Registrar
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /registrars/gurid/{gurid} [get]
func (ctrl *RegistrarController) GetByGurID(ctx *gin.Context) {
	guridString := ctx.Param("gurid")
	gurid, err := strconv.Atoi(guridString)
	if err != nil {
		ctx.JSON(400, gin.H{"error": ErrInvalidGurID.Error()})
		return
	}

	rar, err := ctrl.rarService.GetByGurID(ctx.Request.Context(), gurid)
	if err != nil {
		if errors.Is(err, entities.ErrRegistrarNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, rar)
}

// List godoc
// @Summary Returns paginated list of Registrars optinally filtered
// @Description Returns paginated list of Registrars optinally filtered.
// @Tags Registrars
// @Produce json
// @Param pagesize query int false "Page size"
// @Param cursor query string false "Cursor"
// @Param clid_like query string false "ClID like"
// @Param name_like query string false "Name like"
// @Param nick_name_like query string false "NickName like"
// @Param gurid_equals query int false "GurID equals"
// @Param email_like query string false "Email like"
// @Param status_equals query string false "Status equals"
// @Param iana_status_equals query string false "IANAStatus equals"
// @Param connection_equals query string false "Connection state equals" Enums(provisioned, onboarding, connected)
// @Param autorenew_equals query string false "Autorenew equals"
// @Param family_equals query string false "Members of the named registrar family"
// @Param no_family query bool false "Registrars in no family"
// @Success 200 {array} entities.RegistrarListItem
// @Failure 400
// @Failure 500
// @Router /registrars [get]
func (ctrl *RegistrarController) List(ctx *gin.Context) {
	query := queries.ListItemsQuery{}
	var err error
	// Prepare the response
	response := response.ListItemResult{}
	// Get the pagesize from the query string
	query.PageSize, err = GetPageSize(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	// Get the cursor from the query string
	query.PageCursor, err = GetAndDecodeCursor(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Apply filters
	filter, err := getRegistrarListFilterFromContext(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	query.Filter = *filter

	// List the Registrars
	rars, cursor, err := ctrl.rarService.List(ctx.Request.Context(), query)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// Set the response Data and Meta
	response.Data = rars
	response.SetMeta(ctx, cursor, len(rars), query.PageSize, query.Filter)

	ctx.JSON(200, response)
}

// Create godoc
// @Summary Create a new Registrar, will be created with the status 'readonly'
// @Description Create a new Registrar using CreateRegistrarCommand. ClID, email,
// @Description name and at least one postal info is required. A new Registrar will be created with the status 'readonly'.
// @Description A RegistrarLifecycleEvent will be created with the status 'created'.
// @Description This should trigger the Registrar onboarding process.
// @Tags Registrars
// @Accept json
// @Produce json
// @Param registrar body commands.CreateRegistrarCommand true "Registrar"
// @Success 200 {object} entities.Registrar
// @Failure 400
// @Failure 500
// @Router /registrars [post]
func (ctrl *RegistrarController) Create(ctx *gin.Context) {
	var cmd commands.CreateRegistrarCommand
	if err := ctx.ShouldBindJSON(&cmd); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	result, err := ctrl.rarService.Create(ctx.Request.Context(), &cmd)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidRegistrar) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return

	}

	ctx.JSON(201, result)
}

// Provision godoc
// @Summary Provision a Registrar from the directory of IANA registrars
// @Description Makes the registrar with this IANA ID exist on the platform, from its entry in the directory (ADR 0028). The entry supplies the name, the ClID, the IANA status and the RDAP base URL; the body supplies the abuse email and at least one postal info, which the directory does not hold. The registrar is created 'provisioned' (a sponsor of record), or 'onboarding' if Connection says so; it cannot log in over EPP until it is connected. The call is idempotent: a registrar that already has the IANA ID is returned untouched with 200.
// @Tags Registrars
// @Accept json
// @Produce json
// @Param registrar body commands.ProvisionRegistrarCommand true "IANA ID and the details the directory does not hold"
// @Success 200 {object} entities.Registrar "The registrar already existed"
// @Success 201 {object} entities.Registrar "The registrar was created"
// @Failure 400
// @Failure 404 "No registrar with this IANA ID in the directory"
// @Failure 409 "The IANA ID is reserved"
// @Failure 500
// @Router /registrars/provision [post]
func (ctrl *RegistrarController) Provision(ctx *gin.Context) {
	var cmd commands.ProvisionRegistrarCommand
	if err := ctx.ShouldBindJSON(&cmd); err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	rar, created, err := ctrl.rarService.ProvisionFromDirectory(ctx.Request.Context(), &cmd)
	switch {
	case errors.Is(err, entities.ErrDirectoryRegistrarNotFound):
		ctx.JSON(404, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrDirectoryRegistrarReserved):
		ctx.JSON(409, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrInvalidRegistrar):
		ctx.JSON(400, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(500, gin.H{"error": err.Error()})
	case created:
		ctx.JSON(201, rar)
	default:
		ctx.JSON(200, rar)
	}
}

// BulkCreate godoc
// @Summary Bulk create Registrars
// @Description Bulk create Registrars can create up to 1000 registrars at a time. Registrars that collide on a unique constraint (e.g. a name that is already taken) are skipped rather than failing the batch; the response lists the ClIDs that were created and those that were skipped.
// @Tags Registrars
// @Accept json
// @Produce json
// @Param registrars body []commands.CreateRegistrarCommand true "Registrars"
// @Success 201 {object} response.BulkCreateRegistrarsResult
// @Failure 400
// @Failure 500
// @Router /registrars/bulk [post]
func (ctrl *RegistrarController) BulkCreate(ctx *gin.Context) {
	var cmd []*commands.CreateRegistrarCommand
	if err := ctx.ShouldBindJSON(&cmd); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	created, err := ctrl.rarService.BulkCreate(ctx.Request.Context(), cmd)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidRegistrar) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return

	}

	// Rows that collide on a unique constraint are skipped rather than failing the
	// batch, so tell the caller which ones did not make it.
	createdSet := make(map[string]struct{}, len(created))
	for _, clid := range created {
		createdSet[clid] = struct{}{}
	}
	skipped := []string{}
	for _, c := range cmd {
		clid := entities.NormalizeString(c.ClID)
		if _, ok := createdSet[clid]; !ok {
			skipped = append(skipped, clid)
		}
	}

	ctx.JSON(201, response.BulkCreateRegistrarsResult{Created: created, Skipped: skipped})
}

// DeleteRegistrarByClID godoc
// @Summary Delete a Registrar by ClID
// @Description Delete a Registrar by ClID
// @Tags Registrars
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Success 204
// @Failure 400
// @Failure 500
// @Router /registrars/{clid} [delete]
func (ctrl *RegistrarController) DeleteRegistrarByClID(ctx *gin.Context) {
	clid := ctx.Param("clid")

	err := ctrl.rarService.Delete(ctx.Request.Context(), clid)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)
}

// UpdateRegistrar godoc
// @Summary Update a Registrar
// @Description Update a Registrar
// @Tags Registrars
// @Accept json
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Param registrar body entities.Registrar true "Registrar"
// @Success 200 {object} entities.Registrar
// @Failure 400
// @Failure 500
// @Router /registrars/{clid} [put]
func (ctrl *RegistrarController) UpdateRegistrar(ctx *gin.Context) {
	var rar entities.Registrar
	if err := ctx.ShouldBindJSON(&rar); err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// We don't allow changing the ClID since it is the main identifier that links to all other objects
	if rar.ClID.String() != ctx.Param("clid") {
		ctx.JSON(400, gin.H{"error": "ClID cannot be changed"})
		return
	}

	// Make sure we are saving a valid registrar
	if err := rar.Validate(); err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	result, err := ctrl.rarService.Update(ctx.Request.Context(), &rar)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, result)
}

// SetRegistrarStatus godoc
// @Summary Set the status of a Registrar
// @Description Set the status of a Registrar. Allowed values are: 'terminated', 'accredited', 'readonly' see https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml
// @Description Status will always be set in lowecase, if you provide an uppercase status, it will be converted to lowercase but won't thow an error.
// @Tags Registrars
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Param status path string true "Registrar Status"
// @Success 200
// @Failure 400
// @Failure 500
// @Router /registrars/{clid}/status/{status} [put]
func (ctrl *RegistrarController) SetRegistrarStatus(ctx *gin.Context) {
	clid := ctx.Param("clid")
	status := entities.RegistrarStatus(ctx.Param("status"))

	err := ctrl.rarService.SetStatus(ctx.Request.Context(), clid, status)
	if err != nil {
		if errors.Is(err, entities.ErrRegistrarNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)
}

// SetRegistrarConnection godoc
// @Summary Set the connection state of a Registrar
// @Description Moves the registrar to another connection state (ADR 0028): 'provisioned' (a sponsor of record only), 'onboarding' (being set up) or 'connected' (onboarding complete). Only a connected registrar can log in over EPP; taking one out of connected refuses its next login and does not end the sessions it has open. The value is read whatever its case. Needs the epp:credentials:admin permission.
// @Tags Registrars
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Param connection path string true "Connection state" Enums(provisioned, onboarding, connected)
// @Success 200 {object} entities.Registrar
// @Failure 400
// @Failure 403
// @Failure 404
// @Failure 500
// @Router /registrars/{clid}/connection/{connection} [put]
func (ctrl *RegistrarController) SetRegistrarConnection(ctx *gin.Context) {
	connection, err := entities.ParseRegistrarConnection(ctx.Param("connection"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	rar, err := ctrl.rarService.SetConnection(ctx.Request.Context(), ctx.Param("clid"), connection)
	switch {
	case errors.Is(err, entities.ErrRegistrarNotFound):
		ctx.JSON(404, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrInvalidRegistrarConnection):
		ctx.JSON(400, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(500, gin.H{"error": err.Error()})
	default:
		ctx.JSON(200, rar)
	}
}

// SetRegistrarIANAStatus godoc
// @Summary Set the IANA status of a Registrar
// @Description Set the IANA status of a Registrar. Allowed values are: 'Accredited', 'Reserved', 'Terminated', 'Unknown'.
// @Tags Registrars
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Param status path string true "IANA Status"
// @Success 200
// @Failure 400
// @Failure 500
// @Router /registrars/{clid}/iana_status/{status} [put]
func (ctrl *RegistrarController) SetRegistrarIANAStatus(ctx *gin.Context) {
	clid := ctx.Param("clid")
	status := entities.IANARegistrarStatus(ctx.Param("status"))

	if !status.IsValid() {
		ctx.JSON(400, gin.H{"error": entities.ErrInvalidRegistrarIANAStatus.Error()})
		return
	}

	err := ctrl.rarService.SetIANAStatus(ctx.Request.Context(), clid, status)
	if err != nil {
		if errors.Is(err, entities.ErrRegistrarNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)
}

// setTMCHTestedRequest is the body of PUT /registrars/{clid}/tmch-tested.
type setTMCHTestedRequest struct {
	// TestedAt is when the registrar completed TMCH integration testing;
	// now when left out. It may not lie in the future.
	TestedAt *time.Time `json:"testedAt" example:"2026-11-03T00:00:00Z"`
}

// SetRegistrarTMCHTested godoc
// @Summary Record that a Registrar completed TMCH integration testing
// @Description Records when the registrar completed integration testing with the Trademark Clearinghouse (TMCH Requirements §1.4, ADR 0026). A registration under claims from a registrar without this date is refused. The body is optional: without testedAt the date is now. Needs the registry:policy:admin permission.
// @Tags Registrars
// @Accept json
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Param body body setTMCHTestedRequest false "When testing was completed"
// @Success 200 {object} entities.Registrar
// @Failure 400
// @Failure 403
// @Failure 404
// @Failure 500
// @Router /registrars/{clid}/tmch-tested [put]
func (ctrl *RegistrarController) SetRegistrarTMCHTested(ctx *gin.Context) {
	var req setTMCHTestedRequest
	// An empty body means now; anything else has to be the request.
	if err := ctx.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	testedAt := time.Now().UTC()
	if req.TestedAt != nil {
		testedAt = *req.TestedAt
	}
	ctrl.setTMCHTested(ctx, &testedAt)
}

// ClearRegistrarTMCHTested godoc
// @Summary Record that a Registrar has not completed TMCH integration testing
// @Description Removes the date the registrar completed TMCH integration testing. Its registrations under claims are refused from then on. Needs the registry:policy:admin permission.
// @Tags Registrars
// @Produce json
// @Param clid path string true "Registrar Client ID"
// @Success 200 {object} entities.Registrar
// @Failure 403
// @Failure 404
// @Failure 500
// @Router /registrars/{clid}/tmch-tested [delete]
func (ctrl *RegistrarController) ClearRegistrarTMCHTested(ctx *gin.Context) {
	ctrl.setTMCHTested(ctx, nil)
}

func (ctrl *RegistrarController) setTMCHTested(ctx *gin.Context, testedAt *time.Time) {
	rar, err := ctrl.rarService.SetTMCHTested(ctx.Request.Context(), ctx.Param("clid"), testedAt)
	switch {
	case errors.Is(err, entities.ErrRegistrarNotFound):
		ctx.JSON(404, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrInvalidTMCHTestedAt):
		ctx.JSON(400, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(500, gin.H{"error": err.Error()})
	default:
		ctx.JSON(200, rar)
	}
}

// GetRegistrarCount godoc
// @Summary Get the number of registrars
// @Description Get the number of registrars
// @Tags Registrars
// @Produce json
// @Success 200 {object} response.CountResult
// @Failure 500
// @Router /registrars/count [get]
func (ctrl *RegistrarController) GetRegistrarCount(ctx *gin.Context) {
	count, err := ctrl.rarService.Count(ctx.Request.Context())
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, response.CountResult{
		ObjectType: "Registrar",
		Count:      count,
		Timestamp:  time.Now().UTC(),
	})
}

func getRegistrarListFilterFromContext(ctx *gin.Context) (*queries.ListRegistrarsFilter, error) {
	var err error
	filter := &queries.ListRegistrarsFilter{}
	filter.ClidLike = ctx.Query("clid_like")
	filter.NameLike = ctx.Query("name_like")
	filter.NickNameLike = ctx.Query("nick_name_like")

	if ctx.Query("gurid_equals") != "" {
		filter.GuridEquals, err = strconv.Atoi(ctx.Query("gurid_equals"))
		if err != nil {
			return nil, err
		}
	}

	filter.EmailLike = ctx.Query("email_like")
	filter.StatusEquals = ctx.Query("status_equals")
	filter.IANAStatusEquals = ctx.Query("iana_status_equals")
	if v := ctx.Query("connection_equals"); v != "" {
		connection, err := entities.ParseRegistrarConnection(v)
		if err != nil {
			return nil, err
		}
		filter.ConnectionEquals = connection.String()
	}
	filter.AutorenewEquals = ctx.Query("autorenew_equals")
	filter.TLD = ctx.Query("tld")
	filter.FamilyEquals = ctx.Query("family_equals")
	if v := ctx.Query("no_family"); v != "" {
		if filter.NoFamily, err = strconv.ParseBool(v); err != nil {
			return nil, errors.New("no_family must be true or false")
		}
	}
	filter.SortBy = ctx.Query("sort_by")
	filter.SortOrder = ctx.Query("sort_order")

	return filter, nil
}
