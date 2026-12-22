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

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeReferenceUpload records what the controller hands the service.
type fakeReferenceUpload struct {
	uploads    int
	uploadFile string
	uploadBody []byte
	upload     *queries.ReferenceUploadResult
	uploadErr  error
}

func (f *fakeReferenceUpload) UploadGTLDApplications(_ context.Context, file string, body []byte) (*queries.ReferenceUploadResult, error) {
	f.uploads++
	f.uploadFile, f.uploadBody = file, body
	return f.upload, f.uploadErr
}

// referenceUpload posts body as the multipart field named field.
func referenceUpload(r *gin.Engine, field, filename string, body []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile(field, filename)
	_, _ = part.Write(body)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/reference/gtld-applications", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestReferenceController_UploadGTLDApplications(t *testing.T) {
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	const source = entities.ReferenceSourceICANNGTLDApplications
	stored := &queries.ReferenceUploadResult{
		Source: source, Stored: 2781, Rejected: 2, Problems: []string{"line 40: no applicant"},
		Status: &entities.ReferenceSetStatus{Source: source, GeneratedAt: at, FetchedAt: at, URL: "upload:export.csv", Entries: 2781, Rejected: 2},
	}
	csv := []byte("Priority,Primary String\r\n")

	t.Run("uploading needs registry:policy:admin", func(t *testing.T) {
		svc := &fakeReference{}
		svc.upload = stored
		w := referenceUpload(referenceRouter(svc), "file", "export.csv", csv)
		assert.Equal(t, http.StatusForbidden, w.Code)
		w = referenceUpload(referenceRouter(svc, "registry:policy:read"), "file", "export.csv", csv)
		assert.Equal(t, http.StatusForbidden, w.Code, "another scope is not enough")
		assert.Zero(t, svc.uploads, "a refused caller's file never reaches the service")
	})

	t.Run("the file is handed over and the counts returned", func(t *testing.T) {
		svc := &fakeReference{}
		svc.upload = stored
		w := referenceUpload(referenceRouter(svc, ScopeRegistryPolicyAdmin), "file", "export.csv", csv)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, 1, svc.uploads)
		assert.Equal(t, "export.csv", svc.uploadFile)
		assert.Equal(t, csv, svc.uploadBody)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.EqualValues(t, 2781, body["stored"])
		assert.EqualValues(t, 2, body["rejected"])
		assert.Equal(t, []any{"line 40: no applicant"}, body["problems"])
		assert.Equal(t, "2026-12-21T09:00:00Z", body["status"].(map[string]any)["fetchedAt"], "the upload time is the source's age")
	})

	t.Run("a file at the limit is accepted, one over it is refused before the service sees it", func(t *testing.T) {
		svc := &fakeReference{}
		svc.upload = stored
		r := referenceRouter(svc, ScopeRegistryPolicyAdmin)
		w := referenceUpload(r, "file", "export.csv", make([]byte, entities.GTLDApplicationsUploadMax))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Len(t, svc.uploadBody, entities.GTLDApplicationsUploadMax)

		w = referenceUpload(r, "file", "export.csv", make([]byte, entities.GTLDApplicationsUploadMax+1))
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
		w = referenceUpload(r, "file", "export.csv", make([]byte, 3*entities.GTLDApplicationsUploadMax))
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code, "far over the limit: the request is cut off, not buffered")
		assert.Contains(t, w.Body.String(), entities.ErrReferenceUploadLarge.Error())
		assert.Equal(t, 1, svc.uploads)
	})

	t.Run("an upload older than the stored one is a conflict", func(t *testing.T) {
		svc := &fakeReference{}
		svc.uploadErr = fmt.Errorf("%w: uploaded before the stored applications", entities.ErrReferenceOutOfOrder)
		w := referenceUpload(referenceRouter(svc, ScopeRegistryPolicyAdmin), "file", "export.csv", csv)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), entities.ErrReferenceOutOfOrder.Error())
	})

	t.Run("no file", func(t *testing.T) {
		svc := &fakeReference{}
		r := referenceRouter(svc, ScopeRegistryPolicyAdmin)
		w := referenceUpload(r, "attachment", "export.csv", csv)
		assert.Equal(t, http.StatusBadRequest, w.Code, "the file is in another field")
		req := httptest.NewRequest(http.MethodPost, "/reference/gtld-applications", bytes.NewReader(csv))
		req.Header.Set("Content-Type", "text/csv")
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code, "not a multipart form")
		assert.Zero(t, svc.uploads)
	})

	refusals := map[error]int{
		entities.ErrReferenceUploadNoHeader:       http.StatusBadRequest,
		entities.ErrReferenceUploadColumnsMissing: http.StatusBadRequest,
		entities.ErrReferenceUploadEmpty:          http.StatusBadRequest,
		entities.ErrReferenceMalformed:            http.StatusBadRequest,
		entities.ErrReferenceEntriesRejects:       http.StatusBadRequest,
		entities.ErrReferenceUploadLarge:          http.StatusRequestEntityTooLarge,
		errors.New("connection reset"):            http.StatusInternalServerError,
	}
	for refusal, status := range refusals {
		t.Run(refusal.Error(), func(t *testing.T) {
			svc := &fakeReference{}
			svc.uploadErr = fmt.Errorf("%w: detail", refusal)
			w := referenceUpload(referenceRouter(svc, ScopeRegistryPolicyAdmin), "file", "export.csv", csv)
			assert.Equal(t, status, w.Code)
			assert.Contains(t, w.Body.String(), `"error"`)
		})
	}
}

func TestReferenceController_Applications_InStatusLookupAndOperators(t *testing.T) {
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	const source = entities.ReferenceSourceICANNGTLDApplications
	uploaded := &entities.ReferenceSetStatus{Source: source, GeneratedAt: at, FetchedAt: at, URL: "upload:export.csv", Entries: 2783}
	svc := &fakeReference{
		status: []entities.ReferenceSourceStatus{
			{Source: entities.ReferenceSourceICANNGTLDs, Enabled: true},
			{Source: source, Enabled: true, Uploaded: true, Stored: uploaded},
		},
		lookup: map[string]*entities.TLDReference{
			"mcp": {Name: "mcp", ICANNGTLDApplications: uploaded, GTLDApplications: []entities.GTLDApplication{
				{ApplicationID: "CRRI2564-T28613", Name: "mcp", Community: true, Applicant: "Charleston Road Registry Inc.", Type: "New gTLD", Status: "Active", Variants: []entities.GTLDApplicationVariant{}, Labels: []string{"Open Comment Period"}},
				{ApplicationID: "NA2626T-T80159", Name: "mcp", Applicant: "ShortDot (Ireland) Limited", Type: "New gTLD", Status: "Withdrawn", Variants: []entities.GTLDApplicationVariant{}, Labels: []string{}},
			}},
			"amsterdam": {Name: "amsterdam", ICANNGTLDApplications: uploaded, GTLDApplications: []entities.GTLDApplication{}},
		},
		operators: []entities.ReferenceOperator{
			{Name: "Abion AB", TLDs: []entities.GTLDContract{}, Applications: []entities.ReferenceOperatorApplication{{ApplicationID: "AA2634T-T39423", Name: "abion"}}},
			{Name: "VeriSign, Inc.", Contracted: true, TLDs: []entities.GTLDContract{{Name: "com"}}, Applications: []entities.ReferenceOperatorApplication{}},
		},
	}
	r := referenceRouter(svc)

	w := referenceDo(r, http.MethodGet, "/reference")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `{"source":"icann-gtld-applications","enabled":true,"uploaded":true,"stored":{`, "the source is listed, marked as uploaded")
	assert.Contains(t, w.Body.String(), `"fetchedAt":"2026-12-21T09:00:00Z"`, "with its age")
	assert.Contains(t, w.Body.String(), `{"source":"icann-gtlds","enabled":true,"stored":null}`, "a fetched source carries no uploaded flag")

	w = referenceDo(r, http.MethodGet, "/reference/tlds/mcp")
	require.Equal(t, http.StatusOK, w.Code)
	var ref map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &ref))
	apps := ref["gtldApplications"].([]any)
	require.Len(t, apps, 2, "every status is returned")
	active, withdrawn := apps[0].(map[string]any), apps[1].(map[string]any)
	assert.Equal(t, "Active", active["status"])
	assert.Equal(t, "Charleston Road Registry Inc.", active["applicant"])
	assert.Equal(t, true, active["community"])
	assert.Equal(t, []any{"Open Comment Period"}, active["labels"])
	assert.Equal(t, "Withdrawn", withdrawn["status"], "each with its status")
	assert.Equal(t, "upload:export.csv", ref["icannGtldApplications"].(map[string]any)["url"], "beside the upload it came from")
	assert.Nil(t, ref["gtldContract"], "beside the other sources, which say nothing of it")

	w = referenceDo(r, http.MethodGet, "/reference/tlds/amsterdam")
	assert.Contains(t, w.Body.String(), `"gtldApplications":[]`, "uploaded, and nobody applied")
	w = referenceDo(r, http.MethodGet, "/reference/tlds/be")
	assert.Contains(t, w.Body.String(), `"gtldApplications":null`, "never uploaded is null")

	w = referenceDo(r, http.MethodGet, "/reference/operators")
	require.Equal(t, http.StatusOK, w.Code)
	var page struct{ Data []map[string]any }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Data, 2)
	assert.Equal(t, false, page.Data[0]["contracted"], "an applicant is marked as not a contracted operator")
	assert.Len(t, page.Data[0]["applications"], 1)
	assert.Equal(t, true, page.Data[1]["contracted"])
}
