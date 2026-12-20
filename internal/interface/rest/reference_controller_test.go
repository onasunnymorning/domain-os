package rest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeReference is the service as the controller sees it.
type fakeReference struct {
	status     []entities.ReferenceSourceStatus
	statusErr  error
	lookup     map[string]*entities.TLDReference
	lookupErr  error
	operators  []entities.ReferenceOperator
	lastQuery  queries.ListReferenceOperatorsQuery
	refresh    *queries.ReferenceRefreshResult
	refreshErr error
	refreshes  int
}

func (f *fakeReference) Status(context.Context) ([]entities.ReferenceSourceStatus, error) {
	return f.status, f.statusErr
}

func (f *fakeReference) Refresh(context.Context) (*queries.ReferenceRefreshResult, error) {
	f.refreshes++
	return f.refresh, f.refreshErr
}

func (f *fakeReference) LookupTLD(_ context.Context, name string) (*entities.TLDReference, error) {
	if f.lookupErr != nil {
		return nil, f.lookupErr
	}
	label, err := entities.NormalizeReferenceTLDName(name)
	if err != nil {
		return nil, err
	}
	if ref, ok := f.lookup[label]; ok {
		return ref, nil
	}
	return &entities.TLDReference{Name: label}, nil
}

// SearchOperators pages the fake's operators as the repository does: after
// the cursor, one past the page size.
func (f *fakeReference) SearchOperators(_ context.Context, q queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error) {
	f.lastQuery = q
	out := []entities.ReferenceOperator{}
	for _, o := range f.operators {
		if o.Name > q.PageCursor {
			out = append(out, o)
		}
	}
	if q.PageSize > 0 && len(out) > q.PageSize+1 {
		out = out[:q.PageSize+1]
	}
	return out, nil
}

func referenceRouter(svc *fakeReference, scopes ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	grant := func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), scopes))
		c.Next()
	}
	NewReferenceController(r, svc, grant)
	return r
}

func referenceDo(r *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestReferenceController_Status(t *testing.T) {
	gen := time.Date(2026, 12, 20, 13, 47, 42, 0, time.UTC)
	svc := &fakeReference{status: []entities.ReferenceSourceStatus{{
		Source: entities.ReferenceSourceICANNGTLDs, Enabled: true,
		Stored: &entities.ReferenceSetStatus{Source: entities.ReferenceSourceICANNGTLDs, GeneratedAt: gen, FetchedAt: gen.Add(time.Hour), URL: "https://www.icann.org/gtlds.json", Entries: 1276},
	}}}

	w := referenceDo(referenceRouter(svc), http.MethodGet, "/reference")
	require.Equal(t, http.StatusOK, w.Code)
	var body referenceStatusResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Sources, 1)
	assert.Equal(t, 1276, body.Sources[0].Stored.Entries)
	assert.True(t, body.Sources[0].Enabled)

	svc.statusErr = errors.New("connection reset")
	w = referenceDo(referenceRouter(svc), http.MethodGet, "/reference")
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestReferenceController_LookupTLD(t *testing.T) {
	day := time.Date(2014, 12, 25, 0, 0, 0, 0, time.UTC)
	status := &entities.ReferenceSetStatus{Source: entities.ReferenceSourceICANNGTLDs, Entries: 1276}
	svc := &fakeReference{lookup: map[string]*entities.TLDReference{
		"amsterdam":   {Name: "amsterdam", GTLDContract: &entities.GTLDContract{Name: "amsterdam", RegistryOperator: "Gemeente Amsterdam", DelegatedOn: &day}, ICANNGTLDs: status},
		"xn--3ds443g": {Name: "xn--3ds443g", GTLDContract: &entities.GTLDContract{Name: "xn--3ds443g", ULabel: "在线"}, ICANNGTLDs: status},
	}}
	r := referenceRouter(svc)

	w := referenceDo(r, http.MethodGet, "/reference/tlds/amsterdam")
	require.Equal(t, http.StatusOK, w.Code)
	var ref entities.TLDReference
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &ref))
	require.NotNil(t, ref.GTLDContract)
	assert.Equal(t, "Gemeente Amsterdam", ref.GTLDContract.RegistryOperator)
	assert.Equal(t, 1276, ref.ICANNGTLDs.Entries)

	w = referenceDo(r, http.MethodGet, "/reference/tlds/"+url.PathEscape("在线"))
	require.Equal(t, http.StatusOK, w.Code, "asked for in Unicode")
	assert.Contains(t, w.Body.String(), `"name":"xn--3ds443g"`)

	w = referenceDo(r, http.MethodGet, "/reference/tlds/be")
	require.Equal(t, http.StatusOK, w.Code, "a TLD no source lists is an answer, not an error")
	assert.Contains(t, w.Body.String(), `"gtldContract":null`)

	w = referenceDo(r, http.MethodGet, "/reference/tlds/co.uk")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	svc.lookupErr = errors.New("connection reset")
	w = referenceDo(r, http.MethodGet, "/reference/tlds/amsterdam")
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestReferenceController_SearchOperators(t *testing.T) {
	svc := &fakeReference{}
	for _, name := range []string{"Alpha Registry", "Beta Registry", "Gamma Registry"} {
		svc.operators = append(svc.operators, entities.ReferenceOperator{Name: name, TLDs: []entities.GTLDContract{}})
	}
	r := referenceRouter(svc)
	type page struct {
		Meta struct {
			PageSize   int
			PageCursor string
			NextLink   string
		}
		Data []entities.ReferenceOperator
	}
	get := func(path string) page {
		w := referenceDo(r, http.MethodGet, path)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var p page
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &p))
		return p
	}

	first := get("/reference/operators?pagesize=2&search=registry")
	require.Len(t, first.Data, 2, "the item past the page size is not returned")
	assert.Equal(t, "Beta Registry", first.Data[1].Name)
	assert.Equal(t, "registry", svc.lastQuery.Search)
	require.NotEmpty(t, first.Meta.PageCursor, "there is a next page")
	assert.Contains(t, first.Meta.NextLink, "search=registry", "the next link keeps the search")
	cursor, err := base64.URLEncoding.DecodeString(first.Meta.PageCursor)
	require.NoError(t, err)
	assert.Equal(t, "Beta Registry", string(cursor))

	second := get(fmt.Sprintf("/reference/operators?pagesize=2&search=registry&cursor=%s", first.Meta.PageCursor))
	require.Len(t, second.Data, 1)
	assert.Equal(t, "Gamma Registry", second.Data[0].Name)
	assert.Empty(t, second.Meta.PageCursor, "the last page has no cursor")

	w := referenceDo(r, http.MethodGet, "/reference/operators?cursor=not-base64!")
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestReferenceController_Refresh(t *testing.T) {
	svc := &fakeReference{refresh: &queries.ReferenceRefreshResult{Sources: []queries.ReferenceSourceRefresh{{Source: entities.ReferenceSourceICANNGTLDs, Outcome: queries.ReferenceRefreshed}}}}

	w := referenceDo(referenceRouter(svc), http.MethodPost, "/reference/refresh")
	assert.Equal(t, http.StatusForbidden, w.Code, "refreshing needs registry:policy:admin")
	assert.Zero(t, svc.refreshes)

	w = referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"outcome":"refreshed"`)
	assert.Equal(t, 1, svc.refreshes)

	svc.refreshErr = errors.New("icann-gtlds: reference data fetch failed")
	w = referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh")
	assert.Equal(t, http.StatusBadGateway, w.Code)
	assert.Contains(t, w.Body.String(), `"result"`)
}
