package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	"net"
)

// DomainController
type DomainController struct {
	domainService interfaces.DomainService
}

func NewDomainController(e *gin.Engine, domService interfaces.DomainService, handler gin.HandlerFunc) *DomainController {
	controller := &DomainController{
		domainService: domService,
	}

	domainGroup := e.Group("/domains", handler)

	{

		// Admin endpoints
		domainGroup.POST("", controller.CreateDomain)   // use this when importing or creating a domain as an admin with full control
		domainGroup.POST("bulk", controller.BulkCreate) // use this when importing or creating multiple domains as an admin with full control
		domainGroup.GET(":name", controller.GetDomainByName)
		domainGroup.PUT(":name", controller.UpdateDomain)
		domainGroup.DELETE(":name", controller.DeleteDomainByName)
		domainGroup.GET("", controller.ListDomains)
		domainGroup.GET("count", controller.CountDomains)
		domainGroup.POST("quote", controller.GetQuote)
		domainGroup.GET(":name/dns", controller.GetDomainDNS)
		domainGroup.GET(":name/events", controller.ListDomainEvents)
		// Add and remove hosts
		domainGroup.POST(":name/hosts/:roid", controller.AddHostToDomain)
		domainGroup.POST(":name/hostname/:hostName", controller.AddHostToDomainByHostName)
		domainGroup.DELETE(":name/hosts/:roid", controller.RemoveHostFromDomain)
		domainGroup.DELETE(":name/hostname/:hostName", controller.RemoveHostFromDomainByHostName)

		// Set domain to dropcatch (will be blocked when deleted)
		domainGroup.POST(":name/dropcatch", controller.SetDropCatch)
		domainGroup.DELETE(":name/dropcatch", controller.UnSetDropCatch)

		// Set/Unset domain status
		domainGroup.POST(":name/status/:status", controller.SetStatus)
		domainGroup.DELETE(":name/status/:status", controller.UnSetStatus)

		// Registrar endpoints - These are similar to the EPP commands and are used by registrars, or if an admin wants to pretend to be a registrar
		domainGroup.GET(":name/available", controller.CheckDomainAvailability)
		domainGroup.POST(":name/register", controller.RegisterDomain)
		domainGroup.POST(":name/renew", controller.RenewDomain)
		domainGroup.POST(":name/renew/force", controller.ForceRenew)
		domainGroup.DELETE(":name/markdelete", controller.MarkDomainForDeletion)
		domainGroup.POST(":name/restore", controller.RestoreDomain)
		domainGroup.POST(":name/restore/report", controller.ReportRestore)

		// Lifecycle endpoints
		domainGroup.GET("expiring", controller.ListExpiringDomains)
		domainGroup.GET("expiring/count", controller.CountExpiringDomains)
		domainGroup.GET("purgeable", controller.ListPurgeableDomains)
		domainGroup.GET("purgeable/count", controller.CountPurgeableDomains)
		domainGroup.GET("restored", controller.ListRestoredDomains)
		domainGroup.GET("restored/count", controller.CountRestoredDomains)
		domainGroup.GET(":name/canautorenew", controller.CanAutoRenew)
		domainGroup.POST(":name/autorenew", controller.AutoRenewDomain)
		domainGroup.DELETE(":name/expire", controller.Expire)
		domainGroup.DELETE(":name/purge", controller.Purge)
	}

	return controller
}

// GetDomainByName godoc
// @Summary Get a domain by name
// @Description Get a domain by name
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Success 200 {object} entities.Domain
// @Failure 404
// @Failure 500
// @Router /domains/{name} [get]
func (ctrl *DomainController) GetDomainByName(ctx *gin.Context) {
	name := ctx.Param("name")

	domain, err := ctrl.domainService.GetDomainByName(ctx.Request.Context(), name, true)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, domain)
}

// CreateDomain godoc
// @Summary Create a domain as an ADMIN with full control
// @Description Do not use this for registrar activity or domain lifecycle activity. Use this to create/import domains as an admin with full control. For example during a migration IN. If you are looking to register a domain as a registrar, use the /register endpoint.
// @Description If you need this endpoint to enforce a current GA phase policy, enable thisby setting commands.CreateDomainCommand.EnforcePhasePolicy to true (defaults to false)
// @Tags Domains
// @Accept json
// @Produce json
// @Param domain body commands.CreateDomainCommand true "Domain"
// @Success 201 {object} entities.Domain
// @Failure 400
// @Failure 500
// @Router /domains [post]
func (ctrl *DomainController) CreateDomain(ctx *gin.Context) {
	var req commands.CreateDomainCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	domain, err := ctrl.domainService.Create(ctx.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidDomain) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(201, domain)
}

// BulkCreate godoc
// @Summary Bulk create domains when importing data
// @Description Bulk Create new domains, useful when importing data, not for normal domain operations.
// @Description If any of the domains fails to create, the operation is aborted (no domains are created) and the error is returned.
// @Description Hosts are not created or associated with the domains.
// @Description Hosts, Registrars and Contacts must exist before calling this method or the operation will fail if a reference is not found.
// @Description It returns a 201 status code if all domains are created successfully with no body.
// @Tags Domains
// @Accept json
// @Param domains body []commands.CreateDomainCommand true "Domains"
// @Success 201
// @Failure 400
// @Failure 500
// @Router /domains/bulk [post]
func (ctrl *DomainController) BulkCreate(ctx *gin.Context) {
	var req []*commands.CreateDomainCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req) > 0 {
		importStatusStr, _ := json.Marshal(req[0].Status)
		log.Printf("DEBUG BulkCreate Received: domain %s with status %s", req[0].Name, string(importStatusStr))
	}

	err := ctrl.domainService.BulkCreate(ctx.Request.Context(), req)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(201, nil)
}

// DeleteDomainByName godoc
// @Summary Delete a domain by name
// @Description Delete a domain by name
// @Tags Domains
// @Param name path string true "Domain Name"
// @Param drophosts query bool false "Delete all hosts associated with the domain prior to deleting the domain"
// @Success 204
// @Failure 404
// @Failure 500
// @Param X-Tenant-ID header string false "Operator scope (RegistryOperator RyID). Omit only with the registry:platform:admin permission."
// @Router /domains/{name} [delete]
func (ctrl *DomainController) DeleteDomainByName(ctx *gin.Context) {
	name := ctx.Param("name")

	scope, ok := RegistryScopeFromRequest(ctx)
	if !ok {
		return
	}

	// A domain that does not exist is still a 204 — the service stays
	// idempotent for that. ErrDomainNotFound from here means the domain exists
	// in a TLD outside the caller's scope, and that is not a success.
	err := ctrl.domainService.DeleteDomainByName(ctx.Request.Context(), scope, name, ctx.Query("drophosts") == "true")
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)
}

// ListDomains godoc
// @Summary List domains
// @Description List domains
// @Tags Domains
// @Produce json
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Param clid_equals query string false "ClID Equals"
// @Param tld_equals query string false "TLD Equals"
// @Param name_equals query string false "Name Equals"
// @Param name_like query string false "Name Like"
// @Param roid_greater_than query string false "RoID greater than: a domain ROID or its number"
// @Param roid_less_than query string false "RoID less than: a domain ROID or its number"
// @Param created_after query string false "Created After"
// @Param created_before query string false "Created Before"
// @Param expires_after query string false "Expires After"
// @Param expires_before query string false "Expires Before"
// @Param status query string false "EPP statuses the domain carries, comma-separated (all must hold), e.g. clientHold,serverHold"
// @Param lifecycle query string false "Lifecycle stage: expired, add_grace, renew_grace, auto_renew_grace, transfer_grace, redemption, pending_purge, pending_restore"
// @Param contact_id query string false "A contact the domain names in any role"
// @Param nameserver query string false "A host the domain is delegated to: a host name (any registrar's host of it) or a host ROID (that one host)"
// @Param no_nameservers query bool false "Only domains delegated to no host"
// @Param dnssec query string false "signed (has DS records) or unsigned"
// @Param registration_phase query string false "Name of the phase the domain was registered in"
// @Param transferred_after query string false "Last changed registrar after this time (RFC 3339)"
// @Param family_equals query string false "Registrar family of the sponsoring registrar"
// @Param idn query bool false "Only internationalised names"
// @Param sort_by query string false "Order: roid (default), name, expiry or created"
// @Param sort_order query string false "asc (default) or desc"
// @Success 200 {array} response.ListItemResult
// @Failure 400
// @Failure 500
// @Router /domains [get]
func (ctrl *DomainController) ListDomains(ctx *gin.Context) {
	var err error
	// Prepare the response
	response := response.ListItemResult{}
	// Prepare the query
	query := queries.ListItemsQuery{}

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

	// Set the Filters
	filter, err := getDomainListFilterFromContext(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	query.Filter = *filter

	// Get the list of domains
	domains, cursor, err := ctrl.domainService.ListDomains(ctx.Request.Context(), query)
	if err != nil {
		domainSearchError(ctx, err)
		return
	}

	// Set the response MetaData
	response.Data = domains
	response.SetMeta(ctx, cursor, len(domains), query.PageSize, query.Filter)

	// Return the Response
	ctx.JSON(200, response)
}

// GetDomainDNS godoc
// @Summary Get a domain's live DNS nameservers
// @Description Uses the Go net standard library to natively query the live NS records of the domain
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Success 200 {array} string
// @Failure 500
// @Router /domains/{name}/dns [get]
func (ctrl *DomainController) GetDomainDNS(ctx *gin.Context) {
	name := ctx.Param("name")

	nss, err := net.LookupNS(name)
	if err != nil {
		// Log the error but return empty array if domain doesn't resolve to avoid 500 crashes
		log.Printf("LookupNS error for %s: %v", name, err)
		ctx.JSON(200, []string{})
		return
	}

	var nsList []string
	for _, ns := range nss {
		// strip trailing dots from NS hostnames for output
		host := ns.Host
		if len(host) > 0 && host[len(host)-1] == '.' {
			host = host[:len(host)-1]
		}
		nsList = append(nsList, host)
	}

	ctx.JSON(200, nsList)
}

// UpdateDomain godoc
// @Summary Update a domain
// @Description Update a domain. UpdatedAt in the body is the domain's version as the caller read it (from GET /domains/{name}): the update is made only if the domain is still at that version, and 409 if it has changed since, so a stale copy never overwrites a change the caller did not see. Reload and retry.
// @Tags Domains
// @Accept json
// @Produce json
// @Param name path string true "Domain Name"
// @Param domain body commands.UpdateDomainCommand true "Domain"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 404
// @Failure 409
// @Failure 500
// @Router /domains/{name} [put]
func (ctrl *DomainController) UpdateDomain(ctx *gin.Context) {
	name := ctx.Param("name")

	var req commands.UpdateDomainCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	domain, err := ctrl.domainService.UpdateDomain(ctx.Request.Context(), name, &req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidDomain) || errors.Is(err, entities.ErrDomainVersionRequired) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrDomainChanged) {
			ctx.JSON(http.StatusConflict, gin.H{"error": "the domain has changed since you loaded it: reload it and try again"})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, domain)
}

// AddHostToDomain godoc
// @Summary Add a host to a domain
// @Description Add a host to a domain
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Param roid path string true "Host RoID"
// @Param force query bool false "Force the addition of the host"
// @Success 204
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/hosts/{roid} [post]
func (ctrl *DomainController) AddHostToDomain(ctx *gin.Context) {
	var force bool
	if ctx.Query("force") == "true" {
		force = true
	}
	// Use the service to add the host to the domain
	err := ctrl.domainService.AddHostToDomain(ctx.Request.Context(), ctx.Param("name"), ctx.Param("roid"), force)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) || errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrInBailiwickHostsMustHaveAddress) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// Return result
	ctx.JSON(204, nil)
}

// AddHostToDomainByHostName godoc
// @Summary Add a host to a domain by host name
// @Description Add a host to a domain by host name. Use this when you don't know the RoID of the host. The domain must not have an update prohibition. Use the force parameter to override this, but use it with care. For example when importing Escrows, you might create the domain object including its prohibitions, and link it to a host. In this case you would use the force parameter to add the host to the domain.
// @Tags Domains
// @Produce json
// @Param domainName path string true "Domain Name"
// @Param hostName path string true "Host Name"
// @Param force query bool false "Force the addition of the host"
// @Success 204
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/hostname/{hostName} [post]
func (ctrl *DomainController) AddHostToDomainByHostName(ctx *gin.Context) {
	var force bool
	if ctx.Query("force") == "true" {
		force = true
	}
	// Use the service to add the host to the domain
	err := ctrl.domainService.AddHostToDomainByHostName(ctx.Request.Context(), ctx.Param("name"), ctx.Param("hostName"), force)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) || errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrInBailiwickHostsMustHaveAddress) || errors.Is(err, entities.ErrDomainUpdateNotAllowed) {
			ctx.JSON(403, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// Return result
	ctx.JSON(204, nil)
}

// RemoveHostFromDomain godoc
// @Summary Remove a host from a domain
// @Description Remove a host from a domain
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Param roid path string true "Host RoID"
// @Success 204
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/hosts/{roid} [delete]
func (ctrl *DomainController) RemoveHostFromDomain(ctx *gin.Context) {
	// Use the service to remove the host from the domain
	err := ctrl.domainService.RemoveHostFromDomain(ctx.Request.Context(), ctx.Param("name"), ctx.Param("roid"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) || errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// Return result
	ctx.JSON(204, nil)
}

// RemoveHostFromDomainByHostName godoc
// @Summary Remove a host from a domain by host name
// @Description Remove a host from a domain by host name
// @Tags Domains
// @Produce json
// @Param domainName path string true "Domain Name"
// @Param hostName path string true "Host Name"
// @Success 204
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/hostname/{hostName} [delete]
func (ctrl *DomainController) RemoveHostFromDomainByHostName(ctx *gin.Context) {
	// Use the service to remove the host from the domain
	err := ctrl.domainService.RemoveHostFromDomainByHostName(ctx.Request.Context(), ctx.Param("name"), ctx.Param("hostName"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) || errors.Is(err, entities.ErrHostNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// Return result
	ctx.JSON(204, nil)
}

// RegisterDomain godoc
// @Summary EPP Style Domain registration, creates a domain and starts the lifecycle based on the applicable phase policy
// @Description This operation requires the Registrar to be accredited for the TLD.
// @Description Any references to Contact or Host objects must exist in the system prior to calling this endpoint.
// @Description The optional PhaseName names a launch phase to register in; it must be an active launch phase of the TLD (a GA phase, an ended or a future phase is a 400). Without it the domain is registered in the TLD's current GA phase.
// @Description If the Registrar is not accredited, the request will fail with a 403 status code.
// @Description If the domain is invalid in some way, the request will fail with a 400 status code with an error message.
// @Tags Domains
// @Accept json
// @Produce json
// @Param domain body commands.RegisterDomainCommand true "Domain"
// @Param correlation_id path string false "Correlation ID"
// @Success 201 {object} entities.Domain
// @Failure 400
// @Failure 403
// @Failure 409 "A sunrise of the TLD is not settled (ADR 0026), or a nameserver changed while the domain was being registered"
// @Failure 500
// @Router /domains/{name}/register [post]
func (ctrl *DomainController) RegisterDomain(ctx *gin.Context) {
	name := ctx.Param("name")
	var req commands.RegisterDomainCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != name {
		ctx.JSON(400, gin.H{"error": "name in body must match name in path"})
		return
	}

	domain, err := ctrl.domainService.RegisterDomain(ctx.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidDomain) ||
			errors.Is(err, entities.ErrContactDataPolicyViolation) ||
			errors.Is(err, entities.ErrPhaseNotFound) ||
			errors.Is(err, entities.ErrPhaseNotLaunch) ||
			errors.Is(err, entities.ErrPhaseNotActive) ||
			errors.Is(err, entities.ErrNoActivePhase) ||
			errors.Is(err, entities.ErrLaunchModeUnsupported) ||
			errors.Is(err, entities.ErrPhaseCollectsApplications) {

			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		// Sunrise settles first: the request is sound and the TLD's state
		// refuses it for now.
		if errors.Is(err, entities.ErrSunriseUnsettled) {
			ctx.JSON(409, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrRegistrarNotAccredited) {
			ctx.JSON(403, gin.H{"error": err.Error()})
			return
		}
		// A nameserver changed between the check and the write (an
		// approved transfer took it with its domain): nothing was
		// registered, and the same request can be sent again.
		if errors.Is(err, entities.ErrDomainChanged) {
			ctx.JSON(http.StatusConflict, gin.H{"error": "a nameserver changed while the domain was being registered: nothing was registered, try again"})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(201, domain)
}

// CheckDomainAvailability godoc
// @Summary Check if a domain is available
// @Description A Domain is available if:
// @Description - The domain does not exist
// @Description - No NNDN exists with the same name
// @Description - The domain label is valid in the TLDs current GA phase OR the provided phase name)
// @Description It will return a 400 error if the TLD is not found, the phase is not found, the phase is not active, or the label is not valid in the phase.
// @Description It will return a 500 error if an unexpected error occurs.
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Param phase query string false "Phase Name"
// @Success 200 {object} queries.DomainCheckResult
// @Failure 400
// @Failure 500
// @Router /domains/{name}/available [get]
func (ctrl *DomainController) CheckDomainAvailability(ctx *gin.Context) {
	// Call the service to check the domain
	result, err := ctrl.domainService.CheckDomainAvailability(ctx.Request.Context(), ctx.Param("name"), ctx.Query("phase"))
	if err != nil {
		// Return 400 if we encounter missing configuration to make a decision
		if errors.Is(
			err, entities.ErrTLDNotFound) ||
			errors.Is(err, entities.ErrPhaseNotFound) ||
			errors.Is(err, entities.ErrPhaseNotLaunch) ||
			errors.Is(err, entities.ErrPhaseNotActive) ||
			errors.Is(err, entities.ErrNoActivePhase) ||
			errors.Is(err, entities.ErrLabelNotValidInPhase) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, result)
}

// RenewDomain godoc
// @Summary EPP-style renew command will explicitly renew the domain for the specified number of years or the default 1 year.
// @Description Renew a domain as a Registrar.
// @Description Accepts an optional fee extension that must match the quote for the renewal or the request will fail.
// @Description If the domain is not in a state that can be renewed, the request will fail with a 400 status code.
// @Description If the domain is not found, the request will fail with a 404 status code.
// @Tags Domains
// @Accept json
// @Produce json
// @Param domain body commands.RenewDomainCommand true "Domain"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 500
// @Router /domains/{name}/renew [post]
func (ctrl *DomainController) RenewDomain(ctx *gin.Context) {
	name := ctx.Param("name")
	var req commands.RenewDomainCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != name {
		ctx.JSON(400, gin.H{"error": "name in body must match name in path"})
		return
	}

	domain, err := ctrl.domainService.RenewDomain(ctx.Request.Context(), &req, false)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidRenewal) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(200, domain)
}

// ForceRenew godoc
// @Summary Force renew a domain as a Registrar
// @Description Force renew a domain as a Registrar. Is convenience method that renews the domain regardless of it's state.
// @Tags Domains
// @Accept json
// @Produce json
// @Param domain body commands.RenewDomainCommand true "Domain"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 500
// @Router /domains/{name}/renew/force [post]
func (ctrl *DomainController) ForceRenew(ctx *gin.Context) {
	name := ctx.Param("name")
	var req commands.RenewDomainCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != name {
		ctx.JSON(400, gin.H{"error": "name in body must match name in path"})
		return
	}

	domain, err := ctrl.domainService.RenewDomain(ctx.Request.Context(), &req, true)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidRenewal) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, domain)
}

// CanAutoRenew godoc
// @Summary Check if a domain can be auto-renewed
// @Description CanAutoRenew handles the HTTP request to check if a domain can be auto-renewed.
// @Description It expects a domain name as a URL parameter and returns a JSON response indicating
// @Description whether the domain can be auto-renewed or not.
// @Tags Domains
// @Accept json
// @Produce json
// @Param name path string true "Domain Name"
// @Success 200 {object} response.CanAutoRenewResponse
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/canautorenew [get]
func (ctrl *DomainController) CanAutoRenew(ctx *gin.Context) {
	domainName := ctx.Param("name")
	if domainName == "" {
		ctx.JSON(400, gin.H{"error": "missing domain name"})
		return
	}

	canAutoRenew, err := ctrl.domainService.CanAutoRenew(ctx.Request.Context(), domainName)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	resp := response.CanAutoRenewResponse{
		CanAutoRenew: canAutoRenew,
		DomainName:   domainName,
		Timestamp:    time.Now().UTC(),
	}

	ctx.JSON(200, resp)
}

// AutoRenewDomain godoc
// @Summary Auto-renew a domain
// @Description Auto-renews a domain for the specified number of years (defaults to 1 if the 'years' query param is not provided or invalid).
// @Description This operation requires **both** `Registrar.AutoRenew` and `TLD.CurrentGAPhase.AllowAutoRenew` to be enabled.
// @Description If either is not enabled, the request will fail with a 403 status code.
// @Tags Domains
// @Accept  json
// @Produce json
// @Param name path string true "Domain Name"
// @Param years query int false "Number of years to renew, defaults to 1"
// @Success 200 {object} entities.Domain "Domain was successfully renewed"
// @Failure 400
// @Failure 403
// @Failure 404
// @Failure 500
// @Router /domains/{name}/autorenew [post]
func (ctrl *DomainController) AutoRenewDomain(ctx *gin.Context) {
	yearsStr := ctx.DefaultQuery("years", "1")
	years, err := strconv.Atoi(yearsStr)
	if err != nil {
		ctx.JSON(400, gin.H{"error": fmt.Sprintf("error converting years string to years int: %s", err.Error())})
		return
	}

	domain, err := ctrl.domainService.AutoRenewDomain(ctx.Request.Context(), ctx.Param("name"), years)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrAutoRenewNotEnabledRar) || errors.Is(err, entities.ErrAutoRenewNotEnabledTLD) || errors.Is(err, entities.ErrAutoRenewHeld) {
			ctx.JSON(403, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, domain)
}

// MarkDomainForDeletion godoc
// @Summary EPP-style delete command that starts the End-Of-Life cycle of the domain.
// @Description If successful it will mark the domain for deletion by setting PendingDelete to true and start the Redemption Grace Period and set a Purge Date.
// @Description It return the domain object with the appropriate properties set based on the current GA PhaseConfig.
// @Tags Domains
// @Produce json
// @Param domain path string true "Domain Name"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 500
// @Router /domains/{name}/markdelete [delete]
func (ctrl *DomainController) MarkDomainForDeletion(ctx *gin.Context) {
	dom, err := ctrl.domainService.MarkDomainForDeletion(ctx.Request.Context(), ctx.Param("name"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrDomainDeleteNotAllowed) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, dom)
}

// Expire godoc
// @Summary Expire handles the expiration of a domain by its name.
// @Description It retrieves the domain name from the request context, calls the domainService to expire the domain,
// @Description and returns the appropriate JSON response based on the outcome.
// @Description If the domain is not found, it returns a 404 status code with an error message.
// @Description If the domain is not allowed it returns a 403 status code with an error message.
// @Description If the domain has not expired yet, it returns a 425 status code with an error message.
// @Description If the the TLD does not have an active GA phase (Phase.Policy contains the applicable EOL policy), it returns a 403 status code with an error message.
// @Description For other errors, it returns a 500 status code with an error message.
// @Description On success, it returns a 200 status code with the expired domain information.
// @Tags Domains
// @Accept json
// @Produce json
// @Param name path string true "Domain Name"
// @Success 200 {object} entities.Domain
// @Failure 404
// @Failure 403
// @Failure 425
// @Failure 500
// @Router /domains/{name}/expire [post]
func (ctrl *DomainController) Expire(ctx *gin.Context) {
	domain, err := ctrl.domainService.ExpireDomain(ctx.Request.Context(), ctx.Param("name"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		// Return 403 if there is no active phase
		if errors.Is(err, entities.ErrDomainExpiryNotAllowed) || errors.Is(err, entities.ErrNoActivePhase) {
			ctx.JSON(403, gin.H{"error": err.Error()})
			return
		}
		// Return 425 is the domain has not expired yet
		if errors.Is(err, entities.ErrDomainExpiryTooEarly) {
			ctx.JSON(425, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, domain)
}

// RestoreDomain godoc
// @Summary Request a domain's restore
// @Description Requests the restore of a deleted domain in its redemption period, for its sponsor (RFC 3915). The domain becomes pendingRestore, still pendingDelete, until its restore report is sent (POST /domains/{name}/restore/report) or the phase's pending restore period ends, when the restore lapses. A phase that requires no report restores the domain at once.
// @Tags Domains
// @Produce json
// @Param domain path string true "Domain Name"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 404
// @Failure 409
// @Failure 500
// @Router /domains/{name}/restore [post]
func (ctrl *DomainController) RestoreDomain(ctx *gin.Context) {
	dom, err := ctrl.domainService.RestoreDomain(ctx.Request.Context(), ctx.Param("name"))
	if err != nil {
		restoreError(ctx, err)
		return
	}
	ctx.JSON(200, dom)
}

// ReportRestore godoc
// @Summary Send a domain's restore report
// @Description Sends the restore report of a domain whose restore was requested, for its sponsor (RFC 3915 §4.2.5), which completes the restore: the domain leaves pendingDelete and is renewed for a year, and further years while its expiry would be past. The report needs preData, postData, resReason, two statements, and delTime before resTime, neither in the future.
// @Tags Domains
// @Accept json
// @Produce json
// @Param domain path string true "Domain Name"
// @Param report body entities.RestoreReport true "The restore report"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 404
// @Failure 409
// @Failure 500
// @Router /domains/{name}/restore/report [post]
func (ctrl *DomainController) ReportRestore(ctx *gin.Context) {
	var report entities.RestoreReport
	if err := ctx.ShouldBindJSON(&report); err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	dom, err := ctrl.domainService.ReportRestore(ctx.Request.Context(), ctx.Param("name"), report)
	if err != nil {
		restoreError(ctx, err)
		return
	}
	ctx.JSON(200, dom)
}

// restoreError answers a refused restore step: 404 for a domain that does
// not exist, 400 for a report that is incomplete or impossible, 409 for a
// domain whose state does not allow the step, 500 otherwise.
func restoreError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrDomainNotFound):
		ctx.JSON(404, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrRestoreReportIncomplete), errors.Is(err, entities.ErrRestoreReportTimes):
		ctx.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrDomainRestoreNotAllowed), errors.Is(err, entities.ErrRestoreNotPending), errors.Is(err, entities.ErrDomainChanged):
		ctx.JSON(409, gin.H{"error": err.Error()})
	default:
		ctx.JSON(500, gin.H{"error": err.Error()})
	}
}

// SetDropCatch godoc
// @Summary Set a domain to dropcatch
// @Description Set a domain to dropcatch. When it gets deleted it will automatically create an NNDN with this name and set the category to dropcatched.
// @Tags Domains
// @Produce json
// @Param domain path string true "Domain Name"
// @Success 204
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/dropcatch [post]
func (ctrl *DomainController) SetDropCatch(ctx *gin.Context) {
	// use the service to set the domain.DropCatch flag
	err := ctrl.domainService.DropCatchDomain(ctx.Request.Context(), ctx.Param("name"), true)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)
}

// UnSetDropCatch godoc
// @Summary Removes the dropcatch flag from the domain
// @Description Removes the dropcatch flag from the domain
// @Tags Domains
// @Produce json
// @Param domain path string true "Domain Name"
// @Success 204
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/dropcatch [delete]
func (ctrl *DomainController) UnSetDropCatch(ctx *gin.Context) {
	// use the service to un set the domain.DropCatch flag
	err := ctrl.domainService.DropCatchDomain(ctx.Request.Context(), ctx.Param("name"), false)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)

}

// CountDomains godoc
// @Summary Count domains
// @Description Counts the domains a filter matches. Counting stops at 100,000 (Capped: there are more), and with no filter the count is the database's estimate of the table (Estimated).
// @Tags Domains
// @Param clid_equals query string false "ClID Equals"
// @Param tld_equals query string false "TLD Equals"
// @Param name_equals query string false "Name Equals"
// @Param name_like query string false "Name Like"
// @Param roid_greater_than query string false "RoID greater than: a domain ROID or its number"
// @Param roid_less_than query string false "RoID less than: a domain ROID or its number"
// @Param created_after query string false "Created After"
// @Param created_before query string false "Created Before"
// @Param expires_after query string false "Expires After"
// @Param expires_before query string false "Expires Before"
// @Param status query string false "EPP statuses the domain carries, comma-separated (all must hold), e.g. clientHold,serverHold"
// @Param lifecycle query string false "Lifecycle stage: expired, add_grace, renew_grace, auto_renew_grace, transfer_grace, redemption, pending_purge, pending_restore"
// @Param contact_id query string false "A contact the domain names in any role"
// @Param nameserver query string false "A host the domain is delegated to: a host name (any registrar's host of it) or a host ROID (that one host)"
// @Param no_nameservers query bool false "Only domains delegated to no host"
// @Param dnssec query string false "signed (has DS records) or unsigned"
// @Param registration_phase query string false "Name of the phase the domain was registered in"
// @Param transferred_after query string false "Last changed registrar after this time (RFC 3339)"
// @Param family_equals query string false "Registrar family of the sponsoring registrar"
// @Param idn query bool false "Only internationalised names"
// @Produce json
// @Success 200 {object} response.CountResult
// @Failure 500
// @Router /domains/count [get]
func (ctrl *DomainController) CountDomains(ctx *gin.Context) {
	filter, err := getDomainListFilterFromContext(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	count, err := ctrl.domainService.CountMatching(ctx.Request.Context(), *filter)
	if err != nil {
		domainSearchError(ctx, err)
		return
	}

	ctx.JSON(200, response.CountResult{
		Count:      count.Count,
		Capped:     count.Capped,
		Estimated:  count.Estimated,
		ObjectType: "Domain",
		Timestamp:  time.Now().UTC(),
		Filter:     filter,
	})
}

// ListExpiringDomains godoc
// @Summary List expiring domains
// @Description Lists domains that expire before now (if no date is provided) or before the provided time in RFC3339 format. You can optionally filter by registrar ClID and TLD.
// @Tags Domains
// @Produce json
// @Param before query int false "List domains that expire before the provided time in RFC3339 format (optional, default=current UTC time)"
// @Param clid query string false "Registrar ClID (optional, default=empty=all registrars)"
// @Param tld query string false "TLD Name (optional, default=empty=all TLDs)"
// @Param held query string false "Domains of a registrar whose expiry processing is held (not connected and past an auto-renew bound): include (default) lists them with the rest, exclude leaves them out as the expiry loop does, only lists them alone"
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Success 200 {array} response.ListItemResult
// @Failure 400
// @Failure 500
// @Router /domains/expiring [get]
func (ctrl *DomainController) ListExpiringDomains(ctx *gin.Context) {
	var err error
	// Prepare the response
	resp := response.ListItemResult{}

	q, err := queries.NewExpiringDomainsQuery(ctx.Query("clid"), ctx.Query("before"), ctx.Query("tld"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if q.Held, err = entities.ParseHeldFilter(ctx.Query("held")); err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the pagesize from the query string
	pageSize, err := GetPageSize(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	// Get the cursor from the query string
	pageCursor, err := GetAndDecodeCursor(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the list of domains
	domains, err := ctrl.domainService.ListExpiringDomains(ctx.Request.Context(), q, pageSize, pageCursor)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// Move the domains into a domain expiry item
	expiryItems := make([]response.DomainExpiryItem, len(domains))
	for i, d := range domains {
		expiryItems[i] = response.DomainExpiryItem{
			RoID:       d.RoID.String(),
			Name:       d.Name.String(),
			ExpiryDate: d.ExpiryDate,
		}
	}

	// Set the response MetaData
	resp.Data = expiryItems
	if len(domains) > 0 {
		resp.SetMeta(ctx, domains[len(domains)-1].RoID.String(), len(domains), pageSize, queries.ListDomainsFilter{})
	}

	// Return the Response
	ctx.JSON(200, resp)
}

// CountExpiringDomains godoc
// @Summary Count expiring domains
// @Description Counts domains that expire before the provided time in RFC3339 format. If no time is provided it will default to the current UTC time.
// @Tags Domains
// @Produce json
// @Param before query int false "List domains that expire before the provided time in RFC3339 format (optional, default=current UTC time)"
// @Param clid query string false "Registrar ClID (optional)"
// @Param tld query string false "TLD Name (optional, default=empty=all TLDs)"
// @Param held query string false "Domains of a registrar whose expiry processing is held: include (default), exclude or only"
// @Success 200 {object} response.CountResult
// @Failure 400
// @Failure 500
// @Router /domains/expiring/count [get]
func (ctrl *DomainController) CountExpiringDomains(ctx *gin.Context) {

	q, err := queries.NewExpiringDomainsQuery(ctx.Query("clid"), ctx.Query("before"), ctx.Query("tld"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if q.Held, err = entities.ParseHeldFilter(ctx.Query("held")); err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	count, err := ctrl.domainService.CountExpiringDomains(ctx.Request.Context(), q)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, response.CountResult{
		Count:      count,
		ObjectType: "Domain",
		Timestamp:  time.Now().UTC(),
	})
}

// purgeCutoffParam returns the purge cutoff time from the request. The
// canonical parameter is "before" (domains with purge_date <= before match);
// the legacy name "after" is still accepted for backwards compatibility — it
// always carried these exact semantics despite its misleading name.
func purgeCutoffParam(ctx *gin.Context) string {
	if v := ctx.Query("before"); v != "" {
		return v
	}
	return ctx.Query("after")
}

// CountPurgeableDomains godoc
// @Summary Count purgeable domains
// @Description Counts domains that are purgeable. This means they are pending delete and the applicable grace period has expired. You can optionally filter by registrar ClID and TLD.
// @Tags Domains
// @Produce json
// @Param before query string false "Count domains whose purge date falls on or before the provided time in RFC3339 format (optional, default=current UTC time). The legacy parameter name 'after' is also accepted."
// @Param clid query string false "Registrar ClID (optional, default=empty=all registrars)"
// @Param tld query string false "TLD Name (optional, default=empty=all TLDs)"
// @Success 200 {object} response.CountResult
// @Failure 500
// @Router /domains/purgeable/count [get]
func (ctrl *DomainController) CountPurgeableDomains(ctx *gin.Context) {

	q, err := queries.NewPurgeableDomainsQuery(ctx.Query("clid"), purgeCutoffParam(ctx), ctx.Query("tld"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	count, err := ctrl.domainService.CountPurgeableDomains(ctx.Request.Context(), q)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, response.CountResult{
		Count:      count,
		ObjectType: "Domain",
		Timestamp:  time.Now().UTC(),
	})
}

// CountRestoredDomains godoc
// @Summary Count restored domains
// @Description Counts domains that are restored. This means they are pending restore.  You can optionally filter by registrar ClID and TLD.
// @Tags Domains
// @Produce json
// @Param clid query string false "Registrar ClID (optional, default=empty=all registrars)"
// @Param tld query string false "TLD Name (optional, default=empty=all TLDs)"
// @Success 200 {object} response.CountResult
// @Failure 500
// @Router /domains/restored/count [get]
func (ctrl *DomainController) CountRestoredDomains(ctx *gin.Context) {
	q, err := queries.NewRestoredDomainsQuery(ctx.Query("clid"), ctx.Query("tld"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	count, err := ctrl.domainService.CountRestoredDomains(ctx.Request.Context(), q)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, response.CountResult{
		Count:      count,
		ObjectType: "Domain",
		Timestamp:  time.Now().UTC(),
	})
}

// ListRestoredDomains godoc
// @Summary List restored domains
// @Description Lists domains that are restored. This means they are pending restore. You can optionally filter by registrar ClID and TLD.
// @Tags Domains
// @Produce json
// @Param clid query string false "Registrar ClID (optional)"
// @Param tld query string false "TLD Name (optional, default=empty=all TLDs)"
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Success 200 {array} response.ListItemResult
// @Failure 400
// @Failure 500
// @Router /domains/restored [get]
func (ctrl *DomainController) ListRestoredDomains(ctx *gin.Context) {
	var err error
	// Prepare the response
	resp := response.ListItemResult{}

	q, err := queries.NewRestoredDomainsQuery(ctx.Query("clid"), ctx.Query("tld"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the pagesize from the query string
	pageSize, err := GetPageSize(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the cursor from the query string
	pageCursor, err := GetAndDecodeCursor(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the list of domains
	domains, err := ctrl.domainService.ListRestoredDomains(ctx.Request.Context(), q, pageSize, pageCursor)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// Move the domains into a domain expiry item
	restoredDomains := make([]response.DomainRestoredItem, len(domains))
	for i, d := range domains {
		restoredDomains[i] = response.DomainRestoredItem{
			RoID: d.RoID.String(),
			Name: d.Name.String(),
			ClID: d.ClID.String(),
		}
	}

	// Set the response MetaData
	resp.Data = restoredDomains
	if len(domains) > 0 {
		resp.SetMeta(ctx, domains[len(domains)-1].RoID.String(), len(domains), pageSize, queries.ListDomainsFilter{})
	}

	// Return the Response
	ctx.JSON(200, resp)
}

// ListPurgeableDomains godoc
// @Summary List purgeable domains
// @Description Lists domains that are purgeable. This means they are pending delete and the applicable grace period has expired. You can optionally filter by registrar ClID and TLD.
// @Tags Domains
// @Produce json
// @Param before query string false "List domains whose purge date falls on or before the provided time in RFC3339 format (optional, default=current UTC time). The legacy parameter name 'after' is also accepted."
// @Param clid query string false "Registrar ClID (optional)"
// @Param tld query string false "TLD Name (optional, default=empty=all TLDs)"
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Success 200 {array} response.ListItemResult
// @Failure 400
// @Failure 500
// @Router /domains/purgeable [get]
func (ctrl *DomainController) ListPurgeableDomains(ctx *gin.Context) {
	var err error
	// Prepare the response
	resp := response.ListItemResult{}

	q, err := queries.NewPurgeableDomainsQuery(ctx.Query("clid"), purgeCutoffParam(ctx), ctx.Query("tld"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the pagesize from the query string
	pageSize, err := GetPageSize(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}
	// Get the cursor from the query string
	pageCursor, err := GetAndDecodeCursor(ctx)
	if err != nil {
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Get the list of domains
	domains, err := ctrl.domainService.ListPurgeableDomains(ctx.Request.Context(), q, pageSize, pageCursor)
	if err != nil {
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// Move the domains into a domain expiry item
	expiryItems := make([]response.DomainExpiryItem, len(domains))
	for i, d := range domains {
		expiryItems[i] = response.DomainExpiryItem{
			RoID:       d.RoID.String(),
			Name:       d.Name.String(),
			ExpiryDate: d.ExpiryDate,
		}
	}

	// Set the response MetaData
	resp.Data = expiryItems
	if len(domains) > 0 {
		resp.SetMeta(ctx, domains[len(domains)-1].RoID.String(), len(domains), pageSize, queries.ListDomainsFilter{})
	}

	// Return the Response
	ctx.JSON(200, resp)
}

// GetQuote godoc
// @Summary returns a quote for a transaction
// @Description Takes a QuoteRequest and returns a Quote for the transaction including a breakdown of costs.
// @Description The QuoteRequest parameters are all required, except for phaseName. A phase may be named only for a registration, and must not have ended.
// @Description With no phase named, a registered domain is priced by the phase that governs it (the GA phase in force, else the phase it was registered in) and an unregistered name by the GA phase in force.
// @Description The resulting Quote contains a final price for the transaction as well as all the relevant configured pricepoints including currency conversion if applicable
// @Tags Domains
// @Accept  json
// @Produce  json
// @Param quoteRequest body queries.QuoteRequest true "QuoteRequest"
// @Success 200 {object} entities.Quote
// @Failure 400
// @Failure 500
// @Router /domains/quote [post]
func (ctrl *DomainController) GetQuote(ctx *gin.Context) {
	var qr queries.QuoteRequest
	if err := ctx.ShouldBindJSON(&qr); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
			return
		}
		ctx.JSON(400, gin.H{"error": err.Error()})
		return
	}

	quote, err := ctrl.domainService.GetQuote(ctx.Request.Context(), &qr)
	if err != nil {
		if errors.Is(err, entities.ErrPhaseNotFound) ||
			errors.Is(err, entities.ErrQuotePhaseNotApplicable) ||
			errors.Is(err, entities.ErrQuotePhaseEnded) ||
			errors.Is(err, entities.ErrInvalidQuoteRequest) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, quote)
}

// Purge godoc
// @Summary Purge a domain from the system after it's lifecycle has ended (PurgeData has passed)
// @Description The last step of the domain lifecycle is to purge the domain from the system after all grace periods have expired.
// @Description Conditions for successful deletion: The applicable grace period has expired (Domain.RGPStatus.PurgeDate is in the past) and serverDeleteProhibited is not set.
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Success 204
// @Failure 425
// @Failure 500
// @Param X-Tenant-ID header string false "Operator scope (RegistryOperator RyID). Omit only with the registry:platform:admin permission."
// @Router /domains/{name}/purge [delete]
func (ctrl *DomainController) Purge(ctx *gin.Context) {
	scope, ok := RegistryScopeFromRequest(ctx)
	if !ok {
		return
	}
	err := ctrl.domainService.PurgeDomain(ctx.Request.Context(), scope, ctx.Param("name"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainDeleteNotAllowed) {
			ctx.JSON(425, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(204, nil)
}

// SetStatus godoc
// @Summary Set the status of a domain
// @Description Toggle a DomainStatus to true. This endpoint will try and set the status of a domain to the provided status.
// @Description It is idempotent. It return a 404 if the domain is not found or the status is not valid. It will return a 400 if the setting of the status is not allowed including an error message
// @Description If the operation is successful it will return the domain with the status set.
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Param status path string true "Status"
// @Success 200 {object} entities.Domain
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /domains/{name}/status/{status} [post]
func (ctrl *DomainController) SetStatus(ctx *gin.Context) {
	dom, err := ctrl.domainService.SetStatus(ctx.Request.Context(), ctx.Param("name"), ctx.Param("status"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrCannotSetDomainStatus) || errors.Is(err, entities.ErrInvalidDomainStatus) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, dom)
}

// UnsetStatus godoc
// @Summary Unset the status of a domain
// @Description Toggle a DomainStatus to false. This endpoint will try and unset the status of a domain to the provided status.
// @Description It is idempotent. It return a 404 if the domain is not found or the status is not valid.
// @Description It will return a 400 if the setting of the status is not allowed including an error message
// @Description If the operation is successful it will return the domain with the status unset.
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Param status path string true "Status"
// @Success 200 {object} entities.Domain
// @Failure 404
// @Failure 500
// @Router /domains/{name}/status/{status} [delete]
func (ctrl *DomainController) UnSetStatus(ctx *gin.Context) {
	dom, err := ctrl.domainService.UnSetStatus(ctx.Request.Context(), ctx.Param("name"), ctx.Param("status"))
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) || errors.Is(err, entities.ErrInvalidDomainStatus) {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, entities.ErrCannotSetDomainStatus) {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(500, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(200, dom)
}

func getDomainListFilterFromContext(ctx *gin.Context) (*queries.ListDomainsFilter, error) {
	var err error
	filter := &queries.ListDomainsFilter{}
	// set filters
	filter.ClidEquals = ctx.Query("clid_equals")
	filter.TldEquals = ctx.Query("tld_equals")
	filter.NameEquals = ctx.Query("name_equals")
	filter.NameLike = ctx.Query("name_like")
	filter.RoidGreaterThan = ctx.Query("roid_greater_than")
	filter.RoidLessThan = ctx.Query("roid_less_than")
	if ctx.Query("created_after") != "" {
		filter.CreatedAfter, err = time.Parse(time.RFC3339, ctx.Query("created_after"))
		if err != nil {
			return nil, errors.Join(errors.New("invalid created_after date: "), err)
		}
	}
	if ctx.Query("created_before") != "" {
		filter.CreatedBefore, err = time.Parse(time.RFC3339, ctx.Query("created_before"))
		if err != nil {
			return nil, errors.Join(errors.New("invalid created_before date: "), err)
		}
	}
	if ctx.Query("expires_after") != "" {
		filter.ExpiresAfter, err = time.Parse(time.RFC3339, ctx.Query("expires_after"))
		if err != nil {
			return nil, errors.Join(errors.New("invalid expires_after date: "), err)
		}
	}
	if ctx.Query("expires_before") != "" {
		filter.ExpiresBefore, err = time.Parse(time.RFC3339, ctx.Query("expires_before"))
		if err != nil {
			return nil, errors.Join(errors.New("invalid expires_before date: "), err)
		}
	}
	if ctx.Query("transferred_after") != "" {
		filter.TransferredAfter, err = time.Parse(time.RFC3339, ctx.Query("transferred_after"))
		if err != nil {
			return nil, errors.Join(errors.New("invalid transferred_after date: "), err)
		}
	}
	// status takes several, comma-separated or repeated: all must hold.
	for _, v := range ctx.QueryArray("status") {
		for _, status := range strings.Split(v, ",") {
			if status = strings.TrimSpace(status); status != "" {
				filter.Statuses = append(filter.Statuses, status)
			}
		}
	}
	filter.Lifecycle = entities.DomainLifecycle(ctx.Query("lifecycle"))
	filter.ContactID = ctx.Query("contact_id")
	filter.Nameserver = ctx.Query("nameserver")
	filter.DNSSEC = ctx.Query("dnssec")
	filter.RegistrationPhase = ctx.Query("registration_phase")
	filter.FamilyEquals = ctx.Query("family_equals")
	for param, flag := range map[string]*bool{"no_nameservers": &filter.NoNameservers, "idn": &filter.IDN} {
		if v := ctx.Query(param); v != "" {
			if *flag, err = strconv.ParseBool(v); err != nil {
				return nil, fmt.Errorf("%w: %s must be true or false", entities.ErrInvalidDomainFilter, param)
			}
		}
	}
	filter.SortBy = entities.DomainSort(ctx.Query("sort_by"))
	filter.SortOrder = ctx.Query("sort_order")
	if err := filter.Validate(); err != nil {
		return nil, err
	}
	return filter, nil
}

// domainSearchError answers a failed list or count of domains: 400 for a
// filter or cursor the list cannot take, 503 for a search stopped by its
// timeout, 500 otherwise.
func domainSearchError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrInvalidRoid), errors.Is(err, entities.ErrInvalidDomainFilter):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrDomainSearchTimeout):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// ListDomainEvents godoc
// @Summary List events for a domain
// @Description List lifecycle events for a domain
// @Tags Domains
// @Produce json
// @Param name path string true "Domain Name"
// @Success 200 {array} entities.DomainEvent
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /domains/{name}/events [get]
func (ctrl *DomainController) ListDomainEvents(ctx *gin.Context) {
	name := ctx.Param("name")
	if name == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "domain name parameter is required"})
		return
	}

	events, err := ctrl.domainService.ListEventsByDomain(ctx.Request.Context(), name)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to list domain events: " + err.Error(),
		})
		return
	}

	ctx.JSON(http.StatusOK, events)
}
