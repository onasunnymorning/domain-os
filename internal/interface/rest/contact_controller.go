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
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type ContactController struct {
	contactService interfaces.ContactService
}

func NewContactController(e *gin.Engine, contactService interfaces.ContactService, handler gin.HandlerFunc) *ContactController {
	controller := &ContactController{
		contactService: contactService,
	}

	contactGroup := e.Group("/contacts", handler)
	{
		contactGroup.GET("", controller.ListContacts)
		contactGroup.GET("count", controller.CountContacts)
		contactGroup.GET(":id", controller.GetContactByID)
		contactGroup.GET(":id/usage", controller.GetContactUsage)
		contactGroup.POST("", controller.CreateContact)
		contactGroup.POST("/bulk", controller.BulkCreateContacts)
		contactGroup.PUT(":id", controller.UpdateContact)
		contactGroup.DELETE(":id", controller.DeleteContactByID)
	}
	return controller
}

// GetContactByID godoc
// @Summary Get a contact by ID
// @Description Get a contact by ID
// @Tags Contacts
// @Produce json
// @Param id path string true "Contact ID"
// @Success 200 {object} entities.Contact
// @Failure 404
// @Failure 500
// @Router /contacts/{id} [get]
func (ctrl *ContactController) GetContactByID(ctx *gin.Context) {
	id := ctx.Param("id")

	contact, err := ctrl.contactService.GetContactByID(ctx.Request.Context(), id)
	if err != nil {
		if errors.Is(err, entities.ErrContactNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, contact)
}

// CreateContact godoc
// @Summary Create a contact
// @Description Create a contact
// @Tags Contacts
// @Accept json
// @Produce json
// @Param contact body commands.CreateContactCommand true "Contact"
// @Success 201 {object} entities.Contact
// @Failure 400
// @Failure 500
// @Router /contacts [post]
func (ctrl *ContactController) CreateContact(ctx *gin.Context) {
	var req commands.CreateContactCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		if err.Error() == "EOF" {
			ctx.JSON(400, gin.H{"error": "missing request body"})
		} else {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		}
		return
	}

	// Create the contact
	contact, err := ctrl.contactService.CreateContact(ctx.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidContact) ||
			errors.Is(err, entities.ErrContactAlreadyExists) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		} else {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusCreated, contact)
}

// BulkCreateContacts godoc
// @Summary Bulk create contacts - for import only
// @Description Bulk create contacts, useful when importing data, not for normal domain operations.
// @Description If any of the contacts is invalid, it returns an error and does not save any of the contacts
// @Tags Contacts
// @Accept json
// @Produce json
// @Param contacts body []commands.CreateContactCommand true "Contacts"
// @Success 201
// @Failure 400
// @Failure 500
// @Router /contacts/bulk [post]
func (ctrl *ContactController) BulkCreateContacts(ctx *gin.Context) {
	var req []*commands.CreateContactCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Create the contacts
	err := ctrl.contactService.BulkCreate(ctx.Request.Context(), req)
	if err != nil {
		if errors.Is(err, entities.ErrInvalidContact) ||
			errors.Is(err, entities.ErrContactAlreadyExists) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		} else {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusCreated, nil)
}

// UpdateContact godoc
// @Summary Update a contact
// @Description Update a contact
// @Tags Contacts
// @Accept json
// @Produce json
// @Param contact body entities.Contact true "Contact"
// @Success 200 {object} entities.Contact
// @Failure 400
// @Failure 404
// @Failure 500
// @Router /contacts/{id} [put]
func (ctrl *ContactController) UpdateContact(ctx *gin.Context) {
	var req commands.UpdateContactCommand
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Look up the contact
	c, err := ctrl.contactService.GetContactByID(ctx.Request.Context(), ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Make the changes
	c.Email = req.Email
	c.AuthInfo = req.AuthInfo
	c.ClID = req.ClID
	c.CrRr = req.CrRr
	c.UpRr = req.UpRr
	c.PostalInfo = req.PostalInfo
	c.Voice = req.Voice
	c.Fax = req.Fax
	c.Status = req.Status
	c.Disclose = req.Disclose

	c.SetOKStatusIfNeeded()
	c.UnSetOKStatusIfNeeded()

	// Validate the changes
	_, err = c.IsValid()
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	contact, err := ctrl.contactService.UpdateContact(ctx.Request.Context(), c)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, contact)
}

// DeleteContactByID godoc
// @Summary Delete a contact by ID
// @Description Delete a contact by ID
// @Tags Contacts
// @Produce json
// @Param id path string true "Contact ID"
// @Success 204
// @Failure 404
// @Failure 500
// @Router /contacts/{id} [delete]
func (ctrl *ContactController) DeleteContactByID(ctx *gin.Context) {
	id := ctx.Param("id")

	err := ctrl.contactService.DeleteContactByID(ctx.Request.Context(), id)
	if err != nil {
		if errors.Is(err, entities.ErrContactNotFound) {
			ctx.JSON(http.StatusNoContent, nil)
		} else {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusNoContent, nil)
}

// ListContacts godoc
// @Summary List contacts
// @Description One page of the contacts the filters match, by ROID. Every filter given must hold. A row says whose the contact is and whether anything uses it; the contact itself has the rest.
// @Tags Contacts
// @Produce json
// @Param pageSize query int false "Page Size"
// @Param cursor query string false "Cursor"
// @Param q query string false "ID, email, name or organisation contains this text (at least 3 characters)"
// @Param id_equals query string false "Contact ID"
// @Param clid_equals query string false "Sponsoring registrar"
// @Param country_equals query string false "Country code of the address"
// @Param status query string false "Statuses the contact must carry, comma-separated (not linked: see usage)"
// @Param usage query string false "used or unused: whether a domain or an open launch application names the contact"
// @Param created_after query string false "Created after (RFC 3339)"
// @Param created_before query string false "Created before (RFC 3339)"
// @Param roid_greater_than query string false "ROID greater than"
// @Param roid_less_than query string false "ROID less than"
// @Param sort_order query string false "asc (default) or desc, by ROID"
// @Success 200 {array} response.ListItemResult
// @Failure 400
// @Failure 500
// @Failure 503
// @Router /contacts [get]
func (ctrl *ContactController) ListContacts(ctx *gin.Context) {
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

	filter, err := getContactListFilterFromContext(ctx)
	if err != nil {
		contactSearchError(ctx, err)
		return
	}
	query.Filter = filter

	// Get the contacts from the service
	contacts, cursor, err := ctrl.contactService.ListContacts(ctx.Request.Context(), query)
	if err != nil {
		contactSearchError(ctx, err)
		return
	}

	// Set the response metadata
	response.Data = contacts
	response.SetMeta(ctx, cursor, len(contacts), query.PageSize, query.Filter)

	// Return the response
	ctx.JSON(200, response)

}

// CountContacts godoc
// @Summary Count contacts
// @Description How many contacts the list's filters match. It is exact up to 100,000. Past that it is the database's estimate (Estimated), or 100,000 with Capped where there is no estimate.
// @Tags Contacts
// @Produce json
// @Param q query string false "ID, email, name or organisation contains this text (at least 3 characters)"
// @Param id_equals query string false "Contact ID"
// @Param clid_equals query string false "Sponsoring registrar"
// @Param country_equals query string false "Country code of the address"
// @Param status query string false "Statuses the contact must carry, comma-separated"
// @Param usage query string false "used or unused"
// @Param created_after query string false "Created after (RFC 3339)"
// @Param created_before query string false "Created before (RFC 3339)"
// @Success 200 {object} response.CountResult
// @Failure 400
// @Failure 500
// @Failure 503
// @Router /contacts/count [get]
func (ctrl *ContactController) CountContacts(ctx *gin.Context) {
	filter, err := getContactListFilterFromContext(ctx)
	if err != nil {
		contactSearchError(ctx, err)
		return
	}

	count, err := ctrl.contactService.CountMatching(ctx.Request.Context(), filter)
	if err != nil {
		contactSearchError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response.CountResult{
		Count:      count.Count,
		Capped:     count.Capped,
		Estimated:  count.Estimated,
		ObjectType: "Contact",
		Timestamp:  time.Now().UTC(),
		Filter:     filter,
	})
}

// GetContactUsage godoc
// @Summary Where a contact is used
// @Description How many domains name the contact, by role, how many of them another registrar sponsors, and how many open launch applications name it. The domains themselves are GET /domains?contact_id=. At most 100,000 domains are read (Capped).
// @Tags Contacts
// @Produce json
// @Param id path string true "Contact ID"
// @Success 200 {object} entities.ContactUsage
// @Failure 404
// @Failure 500
// @Failure 503
// @Router /contacts/{id}/usage [get]
func (ctrl *ContactController) GetContactUsage(ctx *gin.Context) {
	usage, err := ctrl.contactService.ContactUsage(ctx.Request.Context(), ctx.Param("id"))
	if err != nil {
		if errors.Is(err, entities.ErrContactNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		contactSearchError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, usage)
}

// getContactListFilterFromContext reads the contacts list's filters from the
// query string. What it refuses is entities.ErrInvalidContactFilter.
func getContactListFilterFromContext(ctx *gin.Context) (queries.ListContactsFilter, error) {
	filter := queries.ListContactsFilter{
		RoidGreaterThan: ctx.Query("roid_greater_than"),
		RoidLessThan:    ctx.Query("roid_less_than"),
		Search:          strings.TrimSpace(ctx.Query("q")),
		IDEquals:        ctx.Query("id_equals"),
		ClidEquals:      ctx.Query("clid_equals"),
		CountryEquals:   ctx.Query("country_equals"),
		Usage:           entities.ContactUsageFilter(ctx.Query("usage")),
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
	for param, at := range map[string]*time.Time{"created_after": &filter.CreatedAfter, "created_before": &filter.CreatedBefore} {
		if v := ctx.Query(param); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return filter, fmt.Errorf("%w: %s is not an RFC 3339 time", entities.ErrInvalidContactFilter, param)
			}
			*at = t
		}
	}
	return filter, filter.Validate()
}

// contactSearchError answers a failed list, count or usage of contacts: 400
// for a filter or cursor the list cannot take, 503 for a search stopped by
// its timeout, 500 otherwise.
func contactSearchError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, entities.ErrInvalidRoid), errors.Is(err, entities.ErrInvalidContactFilter):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrContactSearchTimeout):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
