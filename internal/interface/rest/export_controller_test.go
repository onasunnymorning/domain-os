package rest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeExportService answers from what a test sets and records what it was
// asked.
type fakeExportService struct {
	kind      entities.ExportKind
	filter    any
	requester string
	answer    *entities.ExportAnswer
	export    *entities.Export
	body      string
	err       error
	writeErr  error
	exports   []*entities.Export
	next      string
	cursor    string
	size      int
}

func (f *fakeExportService) Request(_ context.Context, kind entities.ExportKind, filter interfaces.ExportFilter, requestedBy string) (*entities.ExportAnswer, error) {
	f.kind, f.filter, f.requester = kind, filter, requestedBy
	return f.answer, f.err
}

func (f *fakeExportService) Get(_ context.Context, _ string, requestedBy string) (*entities.Export, error) {
	f.requester = requestedBy
	return f.export, f.err
}

func (f *fakeExportService) List(_ context.Context, requestedBy, cursor string, size int) ([]*entities.Export, string, error) {
	f.requester, f.cursor, f.size = requestedBy, cursor, size
	return f.exports, f.next, f.err
}

func (f *fakeExportService) WriteFile(_ context.Context, _ string, _ string, w io.Writer) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	_, err := io.WriteString(w, f.body)
	return err
}

func (f *fakeExportService) Run(context.Context, string, func(int64)) (*entities.Export, error) {
	return nil, errors.New("not used")
}

func (f *fakeExportService) Fail(context.Context, string, string) error {
	return errors.New("not used")
}

func exportRouter(svc *fakeExportService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	identify := func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithUserID(c.Request.Context(), "auth0|admin"))
		c.Next()
	}
	// The routes the export routes sit beside in the admin API.
	r.GET("/domains/:name", func(c *gin.Context) { c.Status(http.StatusTeapot) })
	r.POST("/domains", func(c *gin.Context) { c.Status(http.StatusTeapot) })
	r.GET("/registrars/:clid", func(c *gin.Context) { c.Status(http.StatusTeapot) })
	NewExportController(r, svc, identify)
	return r
}

func exportDo(r *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestExportControllerRequest(t *testing.T) {
	t.Run("a small export is the CSV, with the list's own filter", func(t *testing.T) {
		svc := &fakeExportService{answer: &entities.ExportAnswer{File: &entities.ExportFile{Name: "domains-20261226-100000.csv", Rows: 2, Body: []byte("Domain Name\na.example\nb.example\n")}}}
		w := exportDo(exportRouter(svc), http.MethodPost, "/domains/exports?tld_equals=example&name_like=shop&clid_equals=registrar-a")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "text/csv; charset=utf-8", w.Header().Get("Content-Type"))
		assert.Equal(t, `attachment; filename="domains-20261226-100000.csv"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "2", w.Header().Get("X-Export-Rows"))
		assert.Equal(t, "Domain Name\na.example\nb.example\n", w.Body.String())

		assert.Equal(t, entities.ExportKindDomains, svc.kind)
		assert.Equal(t, "auth0|admin", svc.requester)
		filter, ok := svc.filter.(queries.ListDomainsFilter)
		require.True(t, ok)
		assert.Equal(t, "example", filter.TldEquals)
		assert.Equal(t, "shop", filter.NameLike)
		assert.Equal(t, "registrar-a", filter.ClidEquals)
	})

	t.Run("a large export is accepted, and its record returned", func(t *testing.T) {
		export, err := entities.NewExport("e-1", entities.ExportKindDomains, json.RawMessage(`{}`), []string{"TLD example"}, "auth0|admin", time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		svc := &fakeExportService{answer: &entities.ExportAnswer{Export: export}}
		w := exportDo(exportRouter(svc), http.MethodPost, "/domains/exports")
		require.Equal(t, http.StatusAccepted, w.Code)
		var got map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.Equal(t, "e-1", got["id"])
		assert.Equal(t, "pending", got["state"])
		assert.Equal(t, "domains", got["kind"])
	})

	t.Run("registrars are exported with the registrar list's filter", func(t *testing.T) {
		svc := &fakeExportService{answer: &entities.ExportAnswer{File: &entities.ExportFile{Name: "registrars.csv"}}}
		w := exportDo(exportRouter(svc), http.MethodPost, "/registrars/exports?status_equals=ok&sort_by=domain_count&sort_order=desc")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, entities.ExportKindRegistrars, svc.kind)
		filter, ok := svc.filter.(queries.ListRegistrarsFilter)
		require.True(t, ok)
		assert.Equal(t, "ok", filter.StatusEquals)
		assert.Equal(t, "domain_count", filter.SortBy)
	})

	t.Run("contacts are exported with the contact list's filter", func(t *testing.T) {
		svc := &fakeExportService{answer: &entities.ExportAnswer{File: &entities.ExportFile{Name: "contacts.csv"}}}
		w := exportDo(exportRouter(svc), http.MethodPost, "/contacts/exports?usage=unused&clid_equals=registrar-a&q=example.com&sort_order=desc")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, entities.ExportKindContacts, svc.kind)
		filter, ok := svc.filter.(queries.ListContactsFilter)
		require.True(t, ok)
		assert.Equal(t, entities.ContactUsageUnused, filter.Usage)
		assert.Equal(t, "registrar-a", filter.ClidEquals)
		assert.Equal(t, "example.com", filter.Search)
		assert.True(t, filter.Descending())
	})

	t.Run("a contact filter the list refuses is refused the same way", func(t *testing.T) {
		svc := &fakeExportService{}
		for _, query := range []string{"usage=sometimes", "q=ab"} {
			w := exportDo(exportRouter(svc), http.MethodPost, "/contacts/exports?"+query)
			assert.Equal(t, http.StatusBadRequest, w.Code, query)
		}
		assert.Empty(t, svc.kind, "nothing was exported")
	})

	t.Run("a contact export that ran out of time is 503", func(t *testing.T) {
		w := exportDo(exportRouter(&fakeExportService{err: entities.ErrContactSearchTimeout}), http.MethodPost, "/contacts/exports")
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("hosts are exported with the host list's filter", func(t *testing.T) {
		svc := &fakeExportService{answer: &entities.ExportAnswer{File: &entities.ExportFile{Name: "hosts.csv"}}}
		w := exportDo(exportRouter(svc), http.MethodPost, "/hosts/exports?usage=unused&clid_equals=registrar-a&q=cloudflare&address=192.0.2.1&sort_order=desc")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, entities.ExportKindHosts, svc.kind)
		filter, ok := svc.filter.(queries.ListHostsFilter)
		require.True(t, ok)
		assert.Equal(t, entities.HostUsageUnused, filter.Usage)
		assert.Equal(t, "registrar-a", filter.ClidEquals)
		assert.Equal(t, "cloudflare", filter.Search)
		assert.Equal(t, "192.0.2.1", filter.Address)
		assert.True(t, filter.Descending())
	})

	t.Run("a host filter the list refuses is refused the same way", func(t *testing.T) {
		svc := &fakeExportService{}
		for _, query := range []string{"usage=sometimes", "q=ab", "address=nowhere"} {
			w := exportDo(exportRouter(svc), http.MethodPost, "/hosts/exports?"+query)
			assert.Equal(t, http.StatusBadRequest, w.Code, query)
		}
		assert.Empty(t, svc.kind, "nothing was exported")
	})

	t.Run("a host export that ran out of time is 503", func(t *testing.T) {
		w := exportDo(exportRouter(&fakeExportService{err: entities.ErrHostSearchTimeout}), http.MethodPost, "/hosts/exports")
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("a filter the list refuses is refused the same way", func(t *testing.T) {
		svc := &fakeExportService{}
		w := exportDo(exportRouter(svc), http.MethodPost, "/registrars/exports?no_family=perhaps")
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Empty(t, svc.kind, "nothing was exported")
	})

	t.Run("an export the worker cannot take is 503", func(t *testing.T) {
		w := exportDo(exportRouter(&fakeExportService{err: entities.ErrExportNotStarted}), http.MethodPost, "/domains/exports")
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})
}

func TestExportControllerRead(t *testing.T) {
	now := time.Now().UTC()
	completed := func() *entities.Export {
		expires := now.Add(time.Hour)
		return &entities.Export{ID: "e-1", Kind: entities.ExportKindDomains, State: entities.ExportCompleted, Rows: 2, Bytes: 22, Parts: 1,
			CreatedAt: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC), CompletedAt: &now, ExpiresAt: &expires}
	}

	t.Run("the record is read by whoever asked", func(t *testing.T) {
		svc := &fakeExportService{export: completed()}
		w := exportDo(exportRouter(svc), http.MethodGet, "/exports/e-1")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "auth0|admin", svc.requester)
		var got map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.Equal(t, "completed", got["state"])
		assert.InDelta(t, 2, got["rows"], 0)
		assert.NotContains(t, got, "Cursor", "progress a retry needs is not the caller's business")
	})

	t.Run("an unknown export, or someone else's, is 404", func(t *testing.T) {
		svc := &fakeExportService{err: entities.ErrExportNotFound}
		assert.Equal(t, http.StatusNotFound, exportDo(exportRouter(svc), http.MethodGet, "/exports/e-9").Code)
		assert.Equal(t, http.StatusNotFound, exportDo(exportRouter(svc), http.MethodGet, "/exports/e-9/file").Code)
	})

	t.Run("a completed export's file is streamed", func(t *testing.T) {
		svc := &fakeExportService{export: completed(), body: "Domain Name\na.example\n"}
		w := exportDo(exportRouter(svc), http.MethodGet, "/exports/e-1/file")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "text/csv; charset=utf-8", w.Header().Get("Content-Type"))
		assert.Equal(t, `attachment; filename="domains-20261226-100000.csv"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "22", w.Header().Get("Content-Length"))
		assert.Equal(t, "Domain Name\na.example\n", w.Body.String())
	})

	t.Run("a file asked for too early is 409, and too late 410", func(t *testing.T) {
		running := completed()
		running.State = entities.ExportRunning
		assert.Equal(t, http.StatusConflict, exportDo(exportRouter(&fakeExportService{export: running}), http.MethodGet, "/exports/e-1/file").Code)

		expired := completed()
		past := now.Add(-time.Minute)
		expired.ExpiresAt = &past
		assert.Equal(t, http.StatusGone, exportDo(exportRouter(&fakeExportService{export: expired}), http.MethodGet, "/exports/e-1/file").Code)
	})
}

func TestExportControllerList(t *testing.T) {
	created := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	t.Run("lists the caller's exports, with a cursor when more follow", func(t *testing.T) {
		svc := &fakeExportService{
			exports: []*entities.Export{{ID: "e-2", Kind: entities.ExportKindDomains, State: entities.ExportRunning, Rows: 4000, CreatedAt: created}},
			next:    "2026-12-26T10:00:00Z|e-2",
		}
		w := exportDo(exportRouter(svc), http.MethodGet, "/exports?pagesize=1")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "auth0|admin", svc.requester)
		assert.Equal(t, 1, svc.size)
		assert.Empty(t, svc.cursor)

		var got struct {
			Data []map[string]any
			Meta struct{ PageCursor string }
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Len(t, got.Data, 1)
		assert.Equal(t, "e-2", got.Data[0]["id"])
		assert.Equal(t, "running", got.Data[0]["state"])
		require.NotEmpty(t, got.Meta.PageCursor)

		// The cursor comes back as the service gave it.
		w = exportDo(exportRouter(svc), http.MethodGet, "/exports?cursor="+got.Meta.PageCursor)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "2026-12-26T10:00:00Z|e-2", svc.cursor)
	})

	t.Run("no exports is an empty list, not null", func(t *testing.T) {
		w := exportDo(exportRouter(&fakeExportService{}), http.MethodGet, "/exports")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"Data":[]`)
	})

	t.Run("a page size over the maximum, or a cursor that is not one, is refused", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, exportDo(exportRouter(&fakeExportService{}), http.MethodGet, "/exports?pagesize=5000").Code)
		assert.Equal(t, http.StatusBadRequest, exportDo(exportRouter(&fakeExportService{err: entities.ErrExportInvalid}), http.MethodGet, "/exports?cursor=eA==").Code)
	})
}
