package rest

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceController serves the ecosystem reference data (ADR 0027): what
// ICANN and IANA publish about TLDs and operators, and what the Public
// Suffix List (a community list) says of the zones below them, for
// suggestions only.
// Reading is open to any authenticated caller (the data is public);
// refreshing, uploading the source that has to be uploaded, and having a
// registrar looked up are platform actions under registry:policy:admin.
type ReferenceController struct {
	svc interfaces.ReferenceService
}

// NewReferenceController registers the reference routes.
func NewReferenceController(e *gin.Engine, svc interfaces.ReferenceService, handler gin.HandlerFunc) *ReferenceController {
	ctrl := &ReferenceController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
			ctx.Next()
		}
	}
	g := e.Group("/reference", handler)
	{
		g.GET("", ctrl.Status)
		g.GET("/tlds/:name", ctrl.LookupTLD)
		g.GET("/registrars/:gurid", ctrl.LookupRegistrar)
		g.GET("/registrars/:gurid/suggestion", ctrl.SuggestRegistrar)
		g.POST("/registrars/:gurid/lookup", permitted, ctrl.RequestRegistrarLookup)
		g.GET("/operators", ctrl.SearchOperators)
		g.POST("/refresh", permitted, ctrl.Refresh)
		g.POST("/refresh/:source", permitted, ctrl.RefreshSource)
		g.POST("/gtld-applications", permitted, ctrl.UploadGTLDApplications)
	}
	return ctrl
}

// referenceStatusResponse lists every source this version knows.
type referenceStatusResponse struct {
	Sources []entities.ReferenceSourceStatus `json:"sources"`
}

// Status godoc
// @Summary The freshness of the reference sources
// @Description Every reference source this version knows (ADR 0027: icann-gtlds, iana-tlds, iana-rdap-bootstrap, iana-rdap, icann-gtld-applications, public-suffix-list, iana-registrars, icann-spec5): whether the installation fetches it, when its publisher generated what is stored, when this registry last fetched it, from where, and how many entries it holds. A source never fetched has a null stored status. icann-gtld-applications is uploaded by an administrator, not fetched (uploaded is true): both its times are the upload time and its url names the uploaded file. public-suffix-list is the Public Suffix List, a community list maintained by volunteers at publicsuffix.org and not an authority: only its ICANN section is stored, and it is asked at most once a day.
// @Tags Reference
// @Produce json
// @Success 200 {object} referenceStatusResponse
// @Failure 500 {object} map[string]string
// @Router /reference [get]
func (ctrl *ReferenceController) Status(ctx *gin.Context) {
	sources, err := ctrl.svc.Status(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, referenceStatusResponse{Sources: sources})
}

// LookupTLD godoc
// @Summary What the reference sources say about a TLD
// @Description Looks a TLD up (A-label or Unicode, with or without a dot) in the stored reference sources: its Registry Agreement from ICANN's gtlds.json (gtldContract) and what IANA publishes about it in the root (rootTld: U-label, RDAP base URL, and IANA's RDAP record with the manager, the administrative and technical contacts, name servers, DS records and the registry's URL). gtldApplications lists the 2026 round applications for the string, whatever their status (each carries its own; only an Active one is still in the round), with the upload they came from in icannGtldApplications; it is null until the applications have been uploaded. Each fact comes with the freshness of its source, and the RDAP record with its own fetch time. It answers from what is stored and never asks a publisher. A TLD a source does not list is not an error: that fact is null, and a source never fetched has a null status too. suggestedType is generic for a TLD with a Registry Agreement and country-code for a root TLD without one that is two letters or an IDN. The contacts are the TLD's, often its back-end provider's and not its operator's. publicSuffix is what the Public Suffix List says about the name, with the list's freshness in publicSuffixList; it is null until the list has been fetched. The list is a community list, not an authority. listed says whether the list has the name as a suffix; rules are the rules about the name (its own, or the wildcard of the name above it; an exception rule means not listed, and a wildcard of the name's own is about the names below it and does not list the name); for a top-level name, zones are the second-level zones listed under it. The name may also be a zone below a TLD, such as co.uk: publicSuffix is then the only fact, since ICANN and IANA say nothing about such a name. Suggestions only: nothing here changes or restricts what the registry does.
// @Tags Reference
// @Produce json
// @Param name path string true "TLD name, or a zone below a TLD such as co.uk"
// @Success 200 {object} entities.TLDReference
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/tlds/{name} [get]
func (ctrl *ReferenceController) LookupTLD(ctx *gin.Context) {
	ref, err := ctrl.svc.LookupTLD(ctx.Request.Context(), ctx.Param("name"))
	switch {
	case errors.Is(err, entities.ErrReferenceEntryInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, ref)
	}
}

// LookupRegistrar godoc
// @Summary What the reference sources say about a registrar
// @Description Looks a registrar up by its IANA ID in the stored reference sources. accreditedRegistrar is its entry in ICANN's list of accredited registrars: its country as ICANN writes it and the ISO 3166-1 alpha-2 code that stands for (empty when the spelling is not known), its website, and the public contact ICANN lists for it, which is whoever the registrar named to ICANN and not its abuse contact. The list's freshness is in icannRegistrars. lookup is what three public services said about the registrar when it was last looked up (the registry's RDAP service and the registrar's own, about the registrar's own domain, and a registry WHOIS service by name), null when it never was: one answer per service, each with its outcome, when it was given, and verified true only when the service named the registrar by this IANA ID. A WHOIS answer is found by name and is never verified. It answers from what is stored and never asks a publisher. A registrar that is not on the list is not an error: accreditedRegistrar is null, and icannRegistrars is null too until the list has been fetched. Suggestions only, for the form that onboards a registrar: nothing here is applied without an administrator sending it.
// @Tags Reference
// @Produce json
// @Param gurid path int true "IANA registrar ID"
// @Success 200 {object} entities.RegistrarReference
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registrars/{gurid} [get]
func (ctrl *ReferenceController) LookupRegistrar(ctx *gin.Context) {
	gurID, err := strconv.Atoi(ctx.Param("gurid"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "the IANA registrar ID must be a number"})
		return
	}
	ref, err := ctrl.svc.LookupRegistrar(ctx.Request.Context(), gurID)
	switch {
	case errors.Is(err, entities.ErrReferenceEntryInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, ref)
	}
}

// SuggestRegistrar godoc
// @Summary What to fill in when a registrar is onboarded
// @Description One proposal per field of the form that onboards the registrar with this IANA ID (ADR 0027, "What is suggested for a registrar"), worked out from ICANN's list of accredited registrars and the registrar's stored lookup. Each field has proposed, the value to put in it for the administrator to confirm (null when nothing is good enough), and others, values they may pick instead. Every value names its source, when the source said it, whether the source named the registrar by this IANA ID (verified) and whether it is kept from an earlier lookup. The abuse email and phone are proposed only from a verified answer; ICANN's public contact and a WHOIS record's general contact are offered under others with the caveat not-abuse-contact. Values are in the form the registrar accepts: a phone as +CC.number, a website with its scheme. postalInfoType says whether the proposed address is all ASCII (int) or not (loc). reference is what the suggestion was worked out from, known says whether IANA's list has the registrar, and lookupAllowedAt is when a request to look it up will next be accepted (null when now). It answers from what is stored and asks nobody. Nothing here is applied without an administrator sending it.
// @Tags Reference
// @Produce json
// @Param gurid path int true "IANA registrar ID"
// @Success 200 {object} queries.RegistrarSuggestion
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/registrars/{gurid}/suggestion [get]
func (ctrl *ReferenceController) SuggestRegistrar(ctx *gin.Context) {
	gurID, err := strconv.Atoi(ctx.Param("gurid"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "the IANA registrar ID must be a number"})
		return
	}
	suggestion, err := ctrl.svc.SuggestRegistrar(ctx.Request.Context(), gurID)
	switch {
	case errors.Is(err, entities.ErrReferenceEntryInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, suggestion)
	}
}

// RequestRegistrarLookup godoc
// @Summary Have a registrar looked up
// @Description Hands the worker a lookup of the registrar with this IANA ID and returns without waiting for it (ADR 0027, "What is asked about one registrar"): the worker asks the registry's RDAP service and the registrar's own about the registrar's own domain, and a registry WHOIS service by name, and stores what they say. Read the result from GET /reference/registrars/{gurid}/suggestion. outcome is started, or running when a lookup of this registrar was already under way and the request joined it (both 202, with the workflow run); skipped when the registrar was looked up within the last hour (200, with dueAt); disabled when this installation starts no lookups (200). The worker leaves a stored lookup that is not due alone unless force is true. Requires registry:policy:admin.
// @Tags Reference
// @Produce json
// @Param gurid path int true "IANA registrar ID"
// @Param force query bool false "Ask for a lookup even when the stored one is not due"
// @Success 200 {object} queries.RegistrarLookupRequest
// @Success 202 {object} queries.RegistrarLookupRequest
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /reference/registrars/{gurid}/lookup [post]
func (ctrl *ReferenceController) RequestRegistrarLookup(ctx *gin.Context) {
	gurID, err := strconv.Atoi(ctx.Param("gurid"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "the IANA registrar ID must be a number"})
		return
	}
	force := false
	if raw := ctx.Query("force"); raw != "" {
		if force, err = strconv.ParseBool(raw); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "force must be true or false"})
			return
		}
	}
	result, err := ctrl.svc.RequestRegistrarLookup(ctx.Request.Context(), gurID, force)
	switch {
	case errors.Is(err, entities.ErrReferenceEntryInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrReferenceRegistrarUnknown):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrRegistrarLookupNotStarted):
		// The cause names the workflow service's address: it is for the
		// log, not for the caller.
		slog.ErrorContext(ctx.Request.Context(), "reference: a registrar lookup could not be started",
			slog.Int("gurID", gurID), slog.String("error", err.Error()))
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": entities.ErrRegistrarLookupNotStarted.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	case result.Run != nil:
		ctx.JSON(http.StatusAccepted, result)
	default:
		ctx.JSON(http.StatusOK, result)
	}
}

// SearchOperators godoc
// @Summary Registry operators and applicants known from the reference sources
// @Description The organisations holding a Registry Agreement in force according to ICANN's gtlds.json (contracted is true), each with its contracted gTLDs, and the applicants of the 2026 round (contracted is false when they hold no agreement), each with its applications whose status is Active; withdrawn and deactivated applications are not counted. An applicant is not a contracted operator: it operates nothing yet. search matches anywhere in the name, case-insensitively. Paged by cursor.
// @Tags Reference
// @Produce json
// @Param search query string false "Part of the operator's name"
// @Param pagesize query int false "Page size"
// @Param cursor query string false "Cursor"
// @Success 200 {object} response.ListItemResult
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/operators [get]
func (ctrl *ReferenceController) SearchOperators(ctx *gin.Context) {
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
	query := queries.ListReferenceOperatorsQuery{Search: ctx.Query("search"), PageSize: pageSize, PageCursor: cursor}
	operators, err := ctrl.svc.SearchOperators(ctx.Request.Context(), query)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// The service returns one item past the page size when there is a next
	// page; the cursor is the last name of this one.
	next := ""
	if pageSize > 0 && len(operators) > pageSize {
		operators = operators[:pageSize]
		next = operators[pageSize-1].Name
	}
	result := response.ListItemResult{Data: operators}
	result.SetMeta(ctx, next, len(operators), pageSize, query)
	ctx.JSON(http.StatusOK, result)
}

// Refresh godoc
// @Summary Refresh the reference sources now
// @Description Fetches every enabled reference source that is published as a file (gtlds.json, IANA's root list, the RDAP bootstrap file, the Public Suffix List) and stores each one its publisher has regenerated, as the refresh-reference-data schedule does. IANA's RDAP records are one request per TLD at one a second, so they are fetched only by the schedule: that source is reported as deferred, with what is stored. The 2026 round applications are never fetched: that source is reported as uploaded. The Public Suffix List's maintainers ask for no more than one request a day: when it was already asked today, by the schedule or by an earlier call, it is reported as skipped, with what is stored, and no request is made; when today's request failed, the skipped source carries that failure as its error and the call does not fail for it. Needs the registry:policy:admin permission. 502 when a source could not be fetched or stored (the result says which); the sources that succeeded in the same run are stored.
// @Tags Reference
// @Produce json
// @Success 200 {object} queries.ReferenceRefreshResult
// @Failure 403 {object} map[string]string
// @Failure 502 {object} map[string]interface{}
// @Router /reference/refresh [post]
func (ctrl *ReferenceController) Refresh(ctx *gin.Context) {
	result, err := ctrl.svc.Refresh(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "result": result})
		return
	}
	ctx.JSON(http.StatusOK, result)
}

// RefreshSource godoc
// @Summary Refresh one reference source now
// @Description Fetches one source and stores it when its publisher has changed it, as the refresh of all sources does for each, and answers with what it did and the status now stored. For the two lists the registry acts on, iana-registrars (the directory of IANA registrars, ADR 0028) and icann-spec5 (the reserved labels of Specification 5), the replace is one transaction with the list's freshness, and a fetched list that is empty or more than a tenth shorter than the stored one is refused with 409 and nothing changes: it is far likelier a truncated file than a real change. force=true asks the publisher unconditionally and replaces with a shorter (never an empty) list; it is accepted for those two sources only. Refreshing the directory changes no registrar: the reconcile-registrars job compares the registrars against it. Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce json
// @Param source path string true "The source, as GET /reference names it"
// @Param force query bool false "Replace even when the fetched list is much shorter than the stored one (iana-registrars and icann-spec5 only)"
// @Success 200 {object} queries.ReferenceSourceRefresh
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]interface{}
// @Failure 502 {object} map[string]interface{}
// @Router /reference/refresh/{source} [post]
func (ctrl *ReferenceController) RefreshSource(ctx *gin.Context) {
	source := ctx.Param("source")
	force := ctx.Query("force") == "true"
	if force && !entities.ReferenceSourceGuarded(source) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "force is for " + entities.ReferenceSourceIANARegistrars + " and " + entities.ReferenceSourceICANNSpec5 + " only"})
		return
	}
	result, err := ctrl.svc.RefreshSource(ctx.Request.Context(), source, force)
	switch {
	case errors.Is(err, entities.ErrReferenceSourceUnknown):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrReferenceShrunk):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error(), "result": result,
			"hint": "nothing was changed; repeat with force=true to replace the stored list with a shorter one"})
	case errors.Is(err, entities.ErrReferenceOutOfOrder):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error(), "result": result,
			"hint": "nothing was changed; the stored list was fetched later than this one, so refresh again"})
	case err != nil:
		ctx.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "result": result})
	default:
		ctx.JSON(http.StatusOK, result)
	}
}

// uploadEnvelope is what a multipart request adds around the file: the
// boundaries and the part's headers.
const uploadEnvelope = 64 << 10

// UploadGTLDApplications godoc
// @Summary Upload the 2026 round gTLD applications
// @Description Stores the applications of ICANN's 2026 round from the CSV its New gTLD Program site exports ("Download CSV" at https://newgtldprogram-aps.icann.org/applications), in place of the set stored. It is an upload because the site offers no file and its robots.txt disallows the API behind the page, so the registry never fetches it. The file is refused whole, and what is stored stands, when it is larger than 8 MB (413), has no header row, lacks a column the registry stores, holds no applications, or loses more rows than it keeps (400). A row that is not a valid application is left out and counted in rejected, with the first few described in problems. The upload time becomes the source's age, and what the upload shows of each application is kept as an observation at that time. An upload older than the stored one, which only two uploads at once can produce, is refused (409). Needs the registry:policy:admin permission.
// @Tags Reference
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "The CSV export"
// @Success 200 {object} queries.ReferenceUploadResult
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Failure 413 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/gtld-applications [post]
func (ctrl *ReferenceController) UploadGTLDApplications(ctx *gin.Context) {
	const limit = entities.GTLDApplicationsUploadMax
	tooLarge := func() {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": entities.ErrReferenceUploadLarge.Error()})
	}
	// The whole request is bounded before any of it is read, so a file far
	// over the limit is never buffered.
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, limit+uploadEnvelope)
	file, header, err := ctx.Request.FormFile("file")
	var over *http.MaxBytesError
	switch {
	case errors.As(err, &over):
		tooLarge()
		return
	case err != nil:
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "a multipart form with the CSV export in its \"file\" field is required"})
		return
	}
	defer func() { _ = file.Close() }()
	if header.Size > limit {
		tooLarge()
		return
	}
	body, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "the uploaded file could not be read"})
		return
	}
	result, err := ctrl.svc.UploadGTLDApplications(ctx.Request.Context(), header.Filename, body)
	switch {
	case errors.Is(err, entities.ErrReferenceUploadLarge):
		tooLarge()
	case errors.Is(err, entities.ErrReferenceUploadNoHeader), errors.Is(err, entities.ErrReferenceUploadColumnsMissing),
		errors.Is(err, entities.ErrReferenceUploadEmpty), errors.Is(err, entities.ErrReferenceMalformed),
		errors.Is(err, entities.ErrReferenceEntriesRejects):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, entities.ErrReferenceOutOfOrder):
		// Another upload was stored while this one was being read.
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, result)
	}
}
