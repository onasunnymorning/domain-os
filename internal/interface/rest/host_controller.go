package rest

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// HostController is the controller for the HostService
type HostController struct {
	hostService interfaces.HostService
	hostNames   interfaces.HostNameService
}

// NewHostController creates a new instance of HostController
func NewHostController(e *gin.Engine, hostService interfaces.HostService, hostNames interfaces.HostNameService, handler gin.HandlerFunc) *HostController {
	c := &HostController{
		hostService: hostService,
		hostNames:   hostNames,
	}

	hostGroup := e.Group("/hosts", handler)

	{
		hostGroup.GET(":roid", c.GetHostByRoID)
		hostGroup.GET("", c.ListHosts)
		hostGroup.GET("count", c.CountHosts)
		hostGroup.GET("names", c.ListHostNames)
		hostGroup.GET("names/:name", c.GetHostName)
		hostGroup.GET(":roid/usage", c.GetHostUsage)
		hostGroup.DELETE(":roid", c.DeleteHostByRoID)
		hostGroup.POST("", c.CreateHost)
		hostGroup.POST("/bulk", c.BulkCreate)
		hostGroup.POST(":roid/addresses/:ip", c.AddAddressToHost)
		hostGroup.DELETE(":roid/addresses/:ip", c.RemoveAddressFromHost)
	}

	e.GET("/hostname/:name/:clid", handler, c.GetHostByNameAndClid)

	return c
}

// GetHostByRoID godoc
// @Summary Get a host by its RoID
// @Description Get a host by its RoID
// @Tags Hosts
// @Produce json
// @Param roid path int true "RoID"
// @Success 200 {object} entities.Host
// @Failure 404
// @Failure 500
// @Router /hosts/{roid} [get]
func (ctrl *HostController) GetHostByRoID(ctx *gin.Context) {
	roidString := ctx.Param("roid")

	host, err := ctrl.hostService.GetHostByRoID(ctx.Request.Context(), roidString)
	if err != nil {
		if errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, host)
}

// DeleteHostByRoID godoc
// @Summary Delete a host by its RoID
// @Description Delete a host by its RoID
// @Tags Hosts
// @Param roid path int true "RoID"
// @Success 204
// @Failure 500
// @Router /hosts/{roid} [delete]
func (ctrl *HostController) DeleteHostByRoID(ctx *gin.Context) {
	roidString := ctx.Param("roid")

	err := ctrl.hostService.DeleteHostByRoID(ctx.Request.Context(), roidString)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidRoid) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusNoContent, nil)
}

// CreateHost godoc
// @Summary Create a host
// @Description Create a host
// @Tags Hosts
// @Accept json
// @Produce json
// @Param host body commands.CreateHostCommand true "Host"
// @Success 201 {object} entities.Host
// @Failure 400
// @Failure 500
// @Router /hosts [post]
func (ctrl *HostController) CreateHost(ctx *gin.Context) {
	var req commands.CreateHostCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	host, err := ctrl.hostService.CreateHost(ctx.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidHost) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusCreated, host)
}

// ListHosts godoc
// @Summary List hosts
// @Description One page of the hosts the filters match, by ROID. Every filter given must hold. A row says whose the host is, its addresses, and how many domains use it (counted to 1,000; DomainsCapped past that).
// @Tags Hosts
// @Produce json
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Param q query string false "Name contains this text (at least 3 characters)"
// @Param name_equals query string false "Host name: one host for each registrar that made it"
// @Param clid_equals query string false "Sponsoring registrar"
// @Param address query string false "An IP address of the host"
// @Param status query string false "Statuses the host must carry, comma-separated (not linked: see usage)"
// @Param usage query string false "used or unused: whether a domain or an open launch application uses the host"
// @Param created_after query string false "Created after (RFC 3339)"
// @Param created_before query string false "Created before (RFC 3339)"
// @Param roid_greater_than query string false "ROID greater than"
// @Param roid_less_than query string false "ROID less than"
// @Param sort_order query string false "asc (default) or desc, by ROID"
// @Success 200 {array} response.ListItemResult
// @Failure 400
// @Failure 500
// @Failure 503
// @Router /hosts [get]
func (ctrl *HostController) ListHosts(ctx *gin.Context) {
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

	filter, err := getHostListFilterFromContext(ctx)
	if err != nil {
		hostSearchError(ctx, err)
		return
	}
	query.Filter = filter

	hosts, cursor, err := ctrl.hostService.ListHosts(ctx.Request.Context(), query)
	if err != nil {
		hostSearchError(ctx, err)
		return
	}

	response.Data = hosts
	response.SetMeta(ctx, cursor, len(hosts), query.PageSize, query.Filter)

	// Return the response
	ctx.JSON(200, response)
}

// GetHostUsage godoc
// @Summary Where a host is used
// @Description How many domains have the host as a nameserver, how many of them another registrar sponsors, how many open launch applications name it, and how many host objects carry its name (one for each registrar that made it). At most 100,000 domains are read (Capped). The domains themselves are GET /domains?nameserver=.
// @Tags Hosts
// @Produce json
// @Param roid path string true "Host ROID"
// @Success 200 {object} entities.HostUsage
// @Failure 400
// @Failure 404
// @Failure 500
// @Failure 503
// @Router /hosts/{roid}/usage [get]
func (ctrl *HostController) GetHostUsage(ctx *gin.Context) {
	usage, err := ctrl.hostService.HostUsage(ctx.Request.Context(), ctx.Param("roid"))
	if err != nil {
		if errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		hostSearchError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, usage)
}

// HostNameList is one page of the host names list.
type HostNameList struct {
	response.ListItemResult
	// Counted is the last complete count the figures come from; absent
	// when none has finished.
	Counted *entities.HostNameCount `json:"Counted,omitempty"`
}

// ListHostNames godoc
// @Summary List host names
// @Description The names hosts carry, whichever registrars hold them: for each, how many registrars hold a host of that name and how many domains use them. From the highest figure down. The figures are counted by the refresh-host-names schedule, so they are as old as Counted says; the hosts of a name are GET /hosts?name_equals=.
// @Tags Hosts
// @Produce json
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Param q query string false "Name contains this text (at least 3 characters)"
// @Param shared query bool false "Only names more than one registrar holds a host of"
// @Param usage query string false "used or unused: whether any domain uses the name"
// @Param sort_by query string false "domains (default) or hosts"
// @Success 200 {object} HostNameList
// @Failure 400
// @Failure 500
// @Failure 503
// @Router /hosts/names [get]
func (ctrl *HostController) ListHostNames(ctx *gin.Context) {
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
	filter := queries.ListHostNamesFilter{
		Search: strings.TrimSpace(ctx.Query("q")),
		Usage:  entities.HostUsageFilter(ctx.Query("usage")),
		SortBy: entities.HostNameSort(ctx.Query("sort_by")),
	}
	if v := ctx.Query("shared"); v != "" {
		shared, err := strconv.ParseBool(v)
		if err != nil {
			hostSearchError(ctx, fmt.Errorf("%w: shared is true or false", entities.ErrInvalidHostFilter))
			return
		}
		filter.Shared = shared
	}
	if err := filter.Validate(); err != nil {
		hostSearchError(ctx, err)
		return
	}

	page, err := ctrl.hostNames.ListHostNames(ctx.Request.Context(), filter, pageSize, cursor)
	if err != nil {
		hostSearchError(ctx, err)
		return
	}
	result := HostNameList{Counted: page.Counted}
	result.Data = page.Names
	result.SetMeta(ctx, page.Cursor, len(page.Names), pageSize, filter)
	ctx.JSON(http.StatusOK, result)
}

// GetHostName godoc
// @Summary The figures kept for one host name
// @Description How many registrars hold a host of this name and how many domains use them, as last counted. 404 when no figures are kept: no host has the name, or its hosts were made since the last count.
// @Tags Hosts
// @Produce json
// @Param name path string true "Host name"
// @Success 200 {object} entities.HostNameUsage
// @Failure 404
// @Failure 500
// @Router /hosts/names/{name} [get]
func (ctrl *HostController) GetHostName(ctx *gin.Context) {
	usage, err := ctrl.hostNames.GetHostName(ctx.Request.Context(), ctx.Param("name"))
	if err != nil {
		if errors.Is(err, entities.ErrHostNameNotCounted) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, usage)
}

// getHostListFilterFromContext reads the hosts list's filters from the
// query string. What it refuses is entities.ErrInvalidHostFilter.
func getHostListFilterFromContext(ctx *gin.Context) (queries.ListHostsFilter, error) {
	filter := queries.ListHostsFilter{
		RoidGreaterThan: ctx.Query("roid_greater_than"),
		RoidLessThan:    ctx.Query("roid_less_than"),
		Search:          strings.TrimSpace(ctx.Query("q")),
		NameEquals:      strings.TrimSpace(ctx.Query("name_equals")),
		ClidEquals:      ctx.Query("clid_equals"),
		Address:         strings.TrimSpace(ctx.Query("address")),
		Usage:           entities.HostUsageFilter(ctx.Query("usage")),
		SortOrder:       ctx.Query("sort_order"),
	}
	// status takes several, comma-separated or repeated: all must hold.
	for _, v := range ctx.QueryArray("status") {
		for _, status := range strings.Split(v, ",") {
			if status = strings.TrimSpace(status); status != "" {
				filter.Statuses = append(filter.Statuses, status)
			}
		}
	}
	for _, at := range []struct {
		param string
		to    *time.Time
	}{{"created_after", &filter.CreatedAfter}, {"created_before", &filter.CreatedBefore}} {
		if v := ctx.Query(at.param); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return filter, fmt.Errorf("%w: %s is not an RFC 3339 time", entities.ErrInvalidHostFilter, at.param)
			}
			*at.to = t
		}
	}
	return filter, filter.Validate()
}

// hostSearchError answers a failed list, count or usage of hosts: 400 for a
// filter or cursor the list cannot take, 503 for a search stopped by its
// timeout, 500 otherwise.
func hostSearchError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrInvalidRoid), errors.Is(err, entities.ErrInvalidHostFilter):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrHostSearchTimeout):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// AddAddressToHost godoc
// @Summary adds an IP address to an existing host
// @Description adds an IP address to an existing host
// @Tags Hosts
// @Param        roid path string true "Host ROID"
// @Param        ip path string true "Host Address"
// @Produce json
// @Success 201 {object} entities.Host
// @Failure      400
// @Failure      404
// @Failure      500
// @Failure 500
// @Router /hosts/{roid}/addresses/{ip}  [post]
func (ctrl *HostController) AddAddressToHost(ctx *gin.Context) {
	// Try and add the address
	updatedHost, err := ctrl.hostService.AddHostAddress(ctx.Request.Context(), ctx.Param("roid"), ctx.Param("ip"))
	if err != nil {
		if errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrHostUpdateProhibited) {
			ctx.JSON(403, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Return the response
	ctx.JSON(200, updatedHost)

}

// RemoveAddressFromHost godoc
// @Summary removes an IP address from an existing host
// @Description removes an IP address to from existing host
// @Tags Hosts
// @Param        roid path string true "Host ROID"
// @Param        ip path string true "Host Address"
// @Produce json
// @Success 201 {object} entities.Host
// @Failure      400
// @Failure      404
// @Failure      500
// @Failure 500
// @Router /hosts/{roid}/addresses/{ip}  [delete]
func (ctrl *HostController) RemoveAddressFromHost(ctx *gin.Context) {
	// Try and remove the address
	updatedHost, err := ctrl.hostService.RemoveHostAddress(ctx.Request.Context(), ctx.Param("roid"), ctx.Param("ip"))
	if err != nil {
		if errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Return the response
	ctx.JSON(200, updatedHost)

}

// GetHostByNameAndClid godoc
// @Summary Get a host by its name and clid
// @Description Get a host by its name and clid
// @Tags Hosts
// @Produce json
// @Param name path string true "Name"
// @Param clid path string true "Clid"
// @Success 200 {object} entities.Host
// @Failure 404
// @Failure 500
// @Router /hostname/{name}/{clid} [get]
func (ctrl *HostController) GetHostByNameAndClid(ctx *gin.Context) {
	name := ctx.Param("name")
	clid := ctx.Param("clid")

	host, err := ctrl.hostService.GetHostByNameAndClID(ctx.Request.Context(), name, clid)
	if err != nil {
		if errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, host)
}

// BulkCreate godoc
// @Summary Create multiple hosts
// @Description Create multiple hosts
// @Tags Hosts
// @Accept json
// @Produce json
// @Param hosts body []commands.CreateHostCommand true "Hosts"
// @Success 201
// @Failure 400
// @Failure 500
// @Router /hosts/bulk [post]
func (ctrl *HostController) BulkCreate(ctx *gin.Context) {
	var req []*commands.CreateHostCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := ctrl.hostService.BulkCreate(ctx.Request.Context(), req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidHost) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusCreated, nil)
}

// CountHosts godoc
// @Summary Count hosts
// @Description How many hosts the list's filters match. It is exact up to 100,000. Past that it is the database's estimate (Estimated), or 100,000 with Capped where there is no estimate.
// @Tags Hosts
// @Produce json
// @Param q query string false "Name contains this text (at least 3 characters)"
// @Param name_equals query string false "Host name"
// @Param clid_equals query string false "Sponsoring registrar"
// @Param address query string false "An IP address of the host"
// @Param status query string false "Statuses the host must carry, comma-separated"
// @Param usage query string false "used or unused"
// @Param created_after query string false "Created after (RFC 3339)"
// @Param created_before query string false "Created before (RFC 3339)"
// @Success 200 {object} response.CountResult
// @Failure 400
// @Failure 500
// @Failure 503
// @Router /hosts/count [get]
func (ctrl *HostController) CountHosts(ctx *gin.Context) {
	filter, err := getHostListFilterFromContext(ctx)
	if err != nil {
		hostSearchError(ctx, err)
		return
	}

	count, err := ctrl.hostService.CountMatching(ctx.Request.Context(), filter)
	if err != nil {
		hostSearchError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response.CountResult{
		Count:      count.Count,
		Capped:     count.Capped,
		Estimated:  count.Estimated,
		ObjectType: "Host",
		Timestamp:  time.Now().UTC(),
		Filter:     filter,
	})
}
