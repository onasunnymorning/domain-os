package rest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// fakeRegistryReportAdmin answers from what a test sets and records what
// it was asked.
type fakeRegistryReportAdmin struct {
	calls []string
	err   error

	series    []entities.RegistryReportSeries
	coverage  []entities.RegistryReportCoverage
	detail    *entities.RegistryReportFileDetail
	file      *entities.RegistryReportFile
	body      []byte
	withdrawn *entities.RegistryReportWithdrawn
}

func (f *fakeRegistryReportAdmin) Series(context.Context) ([]entities.RegistryReportSeries, error) {
	f.calls = append(f.calls, "series")
	return f.series, f.err
}

func (f *fakeRegistryReportAdmin) Coverage(_ context.Context, tld string) ([]entities.RegistryReportCoverage, error) {
	f.calls = append(f.calls, "coverage "+tld)
	return f.coverage, f.err
}

func (f *fakeRegistryReportAdmin) File(_ context.Context, id int64) (*entities.RegistryReportFileDetail, error) {
	f.calls = append(f.calls, fmt.Sprintf("file %d", id))
	return f.detail, f.err
}

func (f *fakeRegistryReportAdmin) Original(_ context.Context, id int64) (*entities.RegistryReportFile, []byte, error) {
	f.calls = append(f.calls, fmt.Sprintf("original %d", id))
	return f.file, f.body, f.err
}

func (f *fakeRegistryReportAdmin) Withdraw(_ context.Context, id int64) (*entities.RegistryReportWithdrawn, error) {
	f.calls = append(f.calls, fmt.Sprintf("withdraw %d", id))
	return f.withdrawn, f.err
}

func registryReportRouter(svc *fakeRegistryReportAdmin, scopes ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	grant := func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), scopes))
		c.Next()
	}
	NewRegistryReportController(r, svc, grant)
	return r
}

func registryReportDo(r *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestRegistryReportController(t *testing.T) {
	august := entities.ReportMonth{Year: 2026, Month: time.August}
	file := entities.RegistryReportFile{ID: 7, TLD: "accountant", Month: august, Kind: entities.RegistryReportKindActivity, Version: 2, State: entities.RegistryReportFilePublished}

	t.Run("every route needs registry:policy:admin", func(t *testing.T) {
		svc := &fakeRegistryReportAdmin{}
		r := registryReportRouter(svc, "registry:policy:read")
		for _, route := range [][2]string{
			{http.MethodGet, "/reference/registry-reports"},
			{http.MethodGet, "/reference/registry-reports/tlds/accountant"},
			{http.MethodGet, "/reference/registry-reports/files/7"},
			{http.MethodGet, "/reference/registry-reports/files/7/original"},
			{http.MethodPost, "/reference/registry-reports/files/7/withdraw"},
		} {
			assert.Equal(t, http.StatusForbidden, registryReportDo(r, route[0], route[1]).Code, route[1])
		}
		assert.Empty(t, svc.calls, "the service is not asked")
	})

	t.Run("the overview lists what is stored by TLD and kind", func(t *testing.T) {
		svc := &fakeRegistryReportAdmin{series: []entities.RegistryReportSeries{{TLD: "accountant", Kind: entities.RegistryReportKindTransactions, Months: 2, First: entities.ReportMonth{Year: 2026, Month: time.July}, Latest: august, Versions: 3, Published: 2, Quarantined: 1}}}
		w := registryReportDo(registryReportRouter(svc, ScopeRegistryPolicyAdmin), http.MethodGet, "/reference/registry-reports")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var got struct {
			Series []map[string]interface{} `json:"series"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Len(t, got.Series, 1)
		assert.Equal(t, "2026-07", got.Series[0]["first"], "a month is written as text")
		assert.Equal(t, "2026-08", got.Series[0]["latest"])
		assert.EqualValues(t, 1, got.Series[0]["quarantined"])
	})

	t.Run("a TLD's versions", func(t *testing.T) {
		svc := &fakeRegistryReportAdmin{coverage: []entities.RegistryReportCoverage{{TLD: "accountant", Month: august, Kind: entities.RegistryReportKindActivity, State: entities.RegistryReportFilePublished, Published: &file, Versions: []entities.RegistryReportFile{file}}}}
		r := registryReportRouter(svc, ScopeRegistryPolicyAdmin)
		w := registryReportDo(r, http.MethodGet, "/reference/registry-reports/tlds/Accountant")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, []string{"coverage Accountant"}, svc.calls, "the name goes to the service as given")
		assert.Contains(t, w.Body.String(), `"tld":"accountant"`)

		svc.coverage, svc.err = nil, fmt.Errorf("%w: a.b", entities.ErrReferenceEntryInvalid)
		assert.Equal(t, http.StatusBadRequest, registryReportDo(r, http.MethodGet, "/reference/registry-reports/tlds/a.b").Code)
	})

	t.Run("one version, and the refusals of its ID", func(t *testing.T) {
		svc := &fakeRegistryReportAdmin{detail: &entities.RegistryReportFileDetail{File: file, Values: []entities.RegistryActivityValue{{Field: "srs-dom-create", Value: 173}}}}
		r := registryReportRouter(svc, ScopeRegistryPolicyAdmin)
		w := registryReportDo(r, http.MethodGet, "/reference/registry-reports/files/7")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), `"field":"srs-dom-create"`)

		for _, id := range []string{"0", "-3", "seven", "7.5"} {
			assert.Equal(t, http.StatusBadRequest, registryReportDo(r, http.MethodGet, "/reference/registry-reports/files/"+id).Code, id)
		}
		assert.Equal(t, []string{"file 7"}, svc.calls, "an ID that is not one does not reach the service")

		svc.err = fmt.Errorf("%w: 8", entities.ErrRegistryReportFileNotFound)
		assert.Equal(t, http.StatusNotFound, registryReportDo(r, http.MethodGet, "/reference/registry-reports/files/8").Code)
		svc.err = errors.New("connection refused")
		assert.Equal(t, http.StatusInternalServerError, registryReportDo(r, http.MethodGet, "/reference/registry-reports/files/8").Code)
	})

	t.Run("the original is a CSV download with the bytes as stored", func(t *testing.T) {
		body := []byte("srs-dom-create\r\n173")
		svc := &fakeRegistryReportAdmin{file: &file, body: body}
		w := registryReportDo(registryReportRouter(svc, ScopeRegistryPolicyAdmin), http.MethodGet, "/reference/registry-reports/files/7/original")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, body, w.Body.Bytes())
		assert.Equal(t, "text/csv; charset=utf-8", w.Header().Get("Content-Type"))
		assert.Equal(t, `attachment; filename="accountant-activity-202608-en.v2.csv"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	})

	t.Run("withdrawing", func(t *testing.T) {
		before := file
		before.ID, before.Version = 5, 1
		withdrawnFile := file
		withdrawnFile.State = entities.RegistryReportFileWithdrawn
		svc := &fakeRegistryReportAdmin{withdrawn: &entities.RegistryReportWithdrawn{File: withdrawnFile, Republished: &before}}
		r := registryReportRouter(svc, ScopeRegistryPolicyAdmin)
		w := registryReportDo(r, http.MethodPost, "/reference/registry-reports/files/7/withdraw")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, []string{"withdraw 7"}, svc.calls)
		assert.Contains(t, w.Body.String(), `"republished"`)

		svc.err = fmt.Errorf("%w: version 1 is quarantined", entities.ErrRegistryReportFileTransition)
		assert.Equal(t, http.StatusConflict, registryReportDo(r, http.MethodPost, "/reference/registry-reports/files/7/withdraw").Code)
		svc.err = fmt.Errorf("%w: 9", entities.ErrRegistryReportFileNotFound)
		assert.Equal(t, http.StatusNotFound, registryReportDo(r, http.MethodPost, "/reference/registry-reports/files/9/withdraw").Code)
		assert.Equal(t, http.StatusNotFound, registryReportDo(r, http.MethodGet, "/reference/registry-reports/files/7/withdraw").Code, "withdrawing is not a GET")
	})
}
