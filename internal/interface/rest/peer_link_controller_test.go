package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakePeerLinkService records what the controller hands the service.
type fakePeerLinkService struct {
	uploads    int
	uploadFile string
	uploadBody []byte
	upload     *queries.PeerLinksUploadResult
	uploadErr  error

	lists    int
	listKind string
	listID   string
	list     *queries.PeerLinksOfSubject
	listErr  error
}

func (f *fakePeerLinkService) UploadReviewed(_ context.Context, file string, body []byte) (*queries.PeerLinksUploadResult, error) {
	f.uploads++
	f.uploadFile, f.uploadBody = file, body
	return f.upload, f.uploadErr
}

func (f *fakePeerLinkService) ListBySubject(_ context.Context, kind, id string) (*queries.PeerLinksOfSubject, error) {
	f.lists++
	f.listKind, f.listID = kind, id
	return f.list, f.listErr
}

func peerLinkRouter(svc *fakePeerLinkService, scopes ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	grant := func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), scopes))
		c.Next()
	}
	NewPeerLinkController(r, svc, grant)
	return r
}

// peerLinkUpload posts body as the multipart field named field.
func peerLinkUpload(r *gin.Engine, field, filename string, body []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile(field, filename)
	_, _ = part.Write(body)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/reference/peer-links", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPeerLinkController_UploadReviewed(t *testing.T) {
	at := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	accounting := entities.PeerLinkSubject{Kind: entities.PeerLinkSubjectApplication, ID: "GEL2647T-T42189"}
	stored := &queries.PeerLinksUploadResult{
		File: "pilot.json", ReviewedBy: "A. Reviewer", ReviewedAt: at,
		Subjects: []entities.PeerLinksReplaced{{Subject: accounting, Stored: 1, Unchanged: 1}},
		Stored:   1, Unchanged: 1, Notes: []string{},
	}
	file := []byte(`{"format":"explore-peer-links/1"}`)

	t.Run("uploading needs registry:policy:admin", func(t *testing.T) {
		svc := &fakePeerLinkService{upload: stored}
		w := peerLinkUpload(peerLinkRouter(svc), "file", "pilot.json", file)
		assert.Equal(t, http.StatusForbidden, w.Code)
		w = peerLinkUpload(peerLinkRouter(svc, "registry:policy:read"), "file", "pilot.json", file)
		assert.Equal(t, http.StatusForbidden, w.Code, "another scope is not enough")
		assert.Zero(t, svc.uploads, "a refused caller's file never reaches the service")
	})

	t.Run("the file is handed over and the counts returned", func(t *testing.T) {
		svc := &fakePeerLinkService{upload: stored}
		w := peerLinkUpload(peerLinkRouter(svc, ScopeRegistryPolicyAdmin), "file", "pilot.json", file)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, 1, svc.uploads)
		assert.Equal(t, "pilot.json", svc.uploadFile)
		assert.Equal(t, file, svc.uploadBody)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.EqualValues(t, 1, body["stored"])
		assert.EqualValues(t, 1, body["unchanged"])
		assert.EqualValues(t, 0, body["removed"])
		assert.Equal(t, []any{}, body["notes"])
		assert.Equal(t, "2026-12-21T00:00:00Z", body["reviewedAt"])
		subject := body["subjects"].([]any)[0].(map[string]any)
		assert.Equal(t, map[string]any{"kind": "application", "id": "GEL2647T-T42189"}, subject["subject"])
	})

	t.Run("a file at the limit is accepted, one over it is refused before the service sees it", func(t *testing.T) {
		svc := &fakePeerLinkService{upload: stored}
		r := peerLinkRouter(svc, ScopeRegistryPolicyAdmin)
		w := peerLinkUpload(r, "file", "pilot.json", make([]byte, entities.PeerLinkFileUploadMax))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Len(t, svc.uploadBody, entities.PeerLinkFileUploadMax)

		w = peerLinkUpload(r, "file", "pilot.json", make([]byte, entities.PeerLinkFileUploadMax+1))
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
		w = peerLinkUpload(r, "file", "pilot.json", make([]byte, 3*entities.PeerLinkFileUploadMax))
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code, "far over the limit: the request is cut off, not buffered")
		assert.Contains(t, w.Body.String(), entities.ErrReferenceUploadLarge.Error())
		assert.Equal(t, 1, svc.uploads)
	})

	t.Run("no file", func(t *testing.T) {
		svc := &fakePeerLinkService{}
		r := peerLinkRouter(svc, ScopeRegistryPolicyAdmin)
		w := peerLinkUpload(r, "attachment", "pilot.json", file)
		assert.Equal(t, http.StatusBadRequest, w.Code, "the file is in another field")
		req := httptest.NewRequest(http.MethodPost, "/reference/peer-links", bytes.NewReader(file))
		req.Header.Set("Content-Type", "application/json")
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code, "not a multipart form")
		assert.Zero(t, svc.uploads)
	})

	t.Run("the service's refusals", func(t *testing.T) {
		rowNamed := fmt.Errorf("subject 1, peer 2: %w: %w: application GEL2647T-T42189, peer \"accountant\": no evidence", entities.ErrPeerLinkInvalid, entities.ErrPeerLinkEvidenceMissing)
		for name, c := range map[string]struct {
			err  error
			code int
		}{
			"an invalid link":      {rowNamed, http.StatusBadRequest},
			"not a peer file":      {fmt.Errorf("%w: the peer file: unexpected end of JSON input", entities.ErrReferenceMalformed), http.StatusBadRequest},
			"too large":            {entities.ErrReferenceUploadLarge, http.StatusRequestEntityTooLarge},
			"the store is failing": {errors.New("connection refused"), http.StatusInternalServerError},
		} {
			t.Run(name, func(t *testing.T) {
				svc := &fakePeerLinkService{uploadErr: c.err}
				w := peerLinkUpload(peerLinkRouter(svc, ScopeRegistryPolicyAdmin), "file", "pilot.json", file)
				assert.Equal(t, c.code, w.Code)
				assert.Contains(t, w.Body.String(), c.err.Error()[:10])
			})
		}
		svc := &fakePeerLinkService{uploadErr: rowNamed}
		w := peerLinkUpload(peerLinkRouter(svc, ScopeRegistryPolicyAdmin), "file", "pilot.json", file)
		assert.Contains(t, w.Body.String(), "subject 1, peer 2", "the refusal names the link")
	})
}

func TestPeerLinkController_ListBySubject(t *testing.T) {
	at := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	accounting := entities.PeerLinkSubject{Kind: entities.PeerLinkSubjectApplication, ID: "GEL2647T-T42189"}
	link := func(peer string) entities.PeerLink {
		return entities.PeerLink{
			Subject: accounting, PeerTLD: peer, Matching: []string{"Names the same profession"}, Differences: []string{"Another operator"},
			Evidence: "gtlds.json", Origin: entities.PeerLinkReviewed, ReviewState: entities.PeerLinkApproved, ReviewedBy: "A. Reviewer", ReviewedAt: &at,
		}
	}
	listed := &queries.PeerLinksOfSubject{Subject: accounting, Links: []entities.PeerLink{link("accountant"), link("accountants")}}
	get := func(r *gin.Engine, query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reference/peer-links"+query, nil))
		return w
	}

	t.Run("listing needs registry:policy:admin", func(t *testing.T) {
		svc := &fakePeerLinkService{list: listed}
		assert.Equal(t, http.StatusForbidden, get(peerLinkRouter(svc), "?kind=application&id=GEL2647T-T42189").Code)
		assert.Equal(t, http.StatusForbidden, get(peerLinkRouter(svc, "registry:policy:read"), "?kind=application&id=GEL2647T-T42189").Code)
		assert.Zero(t, svc.lists)
	})

	t.Run(".accounting has two peers, each with evidence and differences", func(t *testing.T) {
		svc := &fakePeerLinkService{list: listed}
		w := get(peerLinkRouter(svc, ScopeRegistryPolicyAdmin), "?kind=application&id=GEL2647T-T42189")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, "application", svc.listKind)
		assert.Equal(t, "GEL2647T-T42189", svc.listID)
		var body struct {
			Subject map[string]string `json:"subject"`
			Links   []map[string]any  `json:"links"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, map[string]string{"kind": "application", "id": "GEL2647T-T42189"}, body.Subject)
		require.Len(t, body.Links, 2)
		assert.Equal(t, "accountant", body.Links[0]["peerTld"])
		assert.Equal(t, "accountants", body.Links[1]["peerTld"])
		for _, l := range body.Links {
			assert.Equal(t, []any{"Names the same profession"}, l["matching"])
			assert.Equal(t, []any{"Another operator"}, l["differences"])
			assert.Equal(t, "gtlds.json", l["evidence"])
			assert.Equal(t, "reviewed", l["origin"])
			assert.Equal(t, "approved", l["reviewState"])
			assert.Equal(t, "A. Reviewer", l["reviewedBy"])
			assert.Equal(t, "2026-12-21T00:00:00Z", l["reviewedAt"])
		}
	})

	t.Run("a subject that is not one is 400, a failing store 500", func(t *testing.T) {
		svc := &fakePeerLinkService{listErr: fmt.Errorf("%w: %w: kind \"\"", entities.ErrPeerLinkInvalid, entities.ErrPeerLinkSubjectInvalid)}
		assert.Equal(t, http.StatusBadRequest, get(peerLinkRouter(svc, ScopeRegistryPolicyAdmin), "").Code)
		svc = &fakePeerLinkService{listErr: errors.New("connection refused")}
		assert.Equal(t, http.StatusInternalServerError, get(peerLinkRouter(svc, ScopeRegistryPolicyAdmin), "?kind=string&id=gym").Code)
	})
}
