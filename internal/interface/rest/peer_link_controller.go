package rest

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// PeerLinkController serves Explore's peer links on the admin API (ADR 0029,
// "Peer links"): the upload of a reviewed peer file and the listing of one
// subject's links. Both are platform actions under registry:policy:admin.
// The listing is too, unlike the other reference reads: it shows who
// reviewed a link, and links nobody has approved, neither of which is on
// the public list of ADR 0029 decision 2. Nothing here is public.
type PeerLinkController struct {
	svc interfaces.PeerLinkService
}

// NewPeerLinkController registers the peer link routes under /reference.
func NewPeerLinkController(e *gin.Engine, svc interfaces.PeerLinkService, handler gin.HandlerFunc) *PeerLinkController {
	ctrl := &PeerLinkController{svc: svc}
	permitted := func(ctx *gin.Context) {
		if requireAuthScope(ctx, ScopeRegistryPolicyAdmin) {
			ctx.Next()
		}
	}
	g := e.Group("/reference/peer-links", handler, permitted)
	{
		g.GET("", ctrl.ListBySubject)
		g.POST("", ctrl.UploadReviewed)
	}
	return ctrl
}

// ListBySubject godoc
// @Summary The peer links of an application or a string
// @Description Lists the peer links of one subject of Explore (ADR 0029): the delegated gTLDs said to resemble an application of the 2026 round (kind=application, id is the application ID) or a string (kind=string, id is the string as an A-label or in Unicode). Each link carries what matches, what differs, its evidence, whether it came from a reviewed file or from a rule (origin: reviewed or inferred), its review state (pending, approved or rejected) and, once reviewed, by whom and when. Links of every origin and state are listed, by peer; a subject with none is an empty list. A string's links are not listed with an application for that string, nor the other way round. Needs the registry:policy:admin permission.
// @Tags Reference
// @Produce json
// @Param kind query string true "application or string"
// @Param id query string true "The application ID, or the string"
// @Success 200 {object} queries.PeerLinksOfSubject
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/peer-links [get]
func (ctrl *PeerLinkController) ListBySubject(ctx *gin.Context) {
	links, err := ctrl.svc.ListBySubject(ctx.Request.Context(), ctx.Query("kind"), ctx.Query("id"))
	switch {
	case errors.Is(err, entities.ErrPeerLinkInvalid):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, links)
	}
}

// UploadReviewed godoc
// @Summary Upload a reviewed peer file
// @Description Stores a reviewed peer file for Explore (ADR 0029): a JSON document with format "explore-peer-links/1", reviewedBy, reviewedAt (a date or an RFC 3339 time, not in the future; a date counts from when it begins in the easternmost time zone), optional notes that are not stored, and subjects, each with kind (application or string), id and peers; a peer has tld, matching and differences (lists of one-line statements), evidence and an optional state (approved, the default, or rejected). For each subject the file names, its links take the place of the reviewed links stored for that subject: a link already stored as the file has it is left untouched (unchanged), a reviewed link the file no longer has is removed, and a subject with an empty peers list loses its reviewed links (a subject must have the list). Subjects the file does not name, and links a rule inferred for other peers, are left alone. Uploading the same file again changes nothing. The file is refused whole, and what is stored stands, when it is larger than 1 MB (413), is not such a document or has a field the format lacks (400), or holds one invalid link (400, naming the subject and the peer by their place in the file): no reviewer or time, no evidence, an approved link with nothing that matches, a peer that is not a TLD, a peer twice for one subject, a subject twice, or a subject as its own peer. notes in the answer list application IDs that are not among the stored applications and peers that are not in the stored gtlds.json; they refuse nothing. Needs the registry:policy:admin permission.
// @Tags Reference
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "The reviewed peer file"
// @Success 200 {object} queries.PeerLinksUploadResult
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 413 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /reference/peer-links [post]
func (ctrl *PeerLinkController) UploadReviewed(ctx *gin.Context) {
	const limit = entities.PeerLinkFileUploadMax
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
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "a multipart form with the peer file in its \"file\" field is required"})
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
	result, err := ctrl.svc.UploadReviewed(ctx.Request.Context(), header.Filename, body)
	switch {
	case errors.Is(err, entities.ErrReferenceUploadLarge):
		tooLarge()
	case errors.Is(err, entities.ErrPeerLinkInvalid), errors.Is(err, entities.ErrReferenceMalformed):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, result)
	}
}
