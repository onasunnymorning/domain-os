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
	// one is what RefreshSource answers; asked records what it was asked.
	one    *queries.ReferenceSourceRefresh
	oneErr error
	asked  []string
	fakeReferenceUpload
	fakeReferenceRegistrars
}

func (f *fakeReference) RefreshSource(_ context.Context, source string, force bool) (*queries.ReferenceSourceRefresh, error) {
	f.asked = append(f.asked, fmt.Sprintf("%s force=%t", source, force))
	return f.one, f.oneErr
}

func (f *fakeReference) Status(context.Context) ([]entities.ReferenceSourceStatus, error) {
	return f.status, f.statusErr
}

func (f *fakeReference) Refresh(context.Context) (*queries.ReferenceRefreshResult, error) {
	f.refreshes++
	return f.refresh, f.refreshErr
}

func (f *fakeReference) RefreshRootRDAP(context.Context, string, func(string)) (*queries.ReferenceSourceRefresh, error) {
	panic("the API never walks IANA's RDAP service")
}

func (f *fakeReference) LookupTLD(_ context.Context, name string) (*entities.TLDReference, error) {
	if f.lookupErr != nil {
		return nil, f.lookupErr
	}
	label, err := entities.NormalizeReferenceDomainName(name)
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

	w = referenceDo(r, http.MethodGet, "/reference/tlds/co..uk")
	assert.Equal(t, http.StatusBadRequest, w.Code, "not a domain name")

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

func TestReferenceController_Status_IANASources(t *testing.T) {
	gen := time.Date(2026, 12, 20, 7, 7, 2, 0, time.UTC)
	svc := &fakeReference{status: []entities.ReferenceSourceStatus{
		{Source: entities.ReferenceSourceICANNGTLDs, Enabled: true},
		{Source: entities.ReferenceSourceIANATLDs, Enabled: true, Stored: &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANATLDs, GeneratedAt: gen, FetchedAt: gen.Add(time.Hour), Entries: 1435}},
		{Source: entities.ReferenceSourceIANARDAPBootstrap, Enabled: true, Stored: &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARDAPBootstrap, GeneratedAt: gen, FetchedAt: gen, Entries: 1205}},
		{Source: entities.ReferenceSourceIANARDAP, Enabled: false},
	}}
	w := referenceDo(referenceRouter(svc), http.MethodGet, "/reference")
	require.Equal(t, http.StatusOK, w.Code)
	var body referenceStatusResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Sources, 4)
	assert.Equal(t, entities.ReferenceSourceIANATLDs, body.Sources[1].Source)
	assert.Equal(t, 1435, body.Sources[1].Stored.Entries)
	assert.Equal(t, gen.Add(time.Hour), body.Sources[1].Stored.FetchedAt, "the age is the fetch time")
	assert.False(t, body.Sources[3].Enabled)
	assert.Nil(t, body.Sources[3].Stored, "a source never fetched has no stored status")
}

func TestReferenceController_LookupTLD_Root(t *testing.T) {
	fetched := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	gtlds := &entities.ReferenceSetStatus{Source: entities.ReferenceSourceICANNGTLDs, Entries: 1276}
	root := &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANATLDs, Entries: 1435}
	bootstrap := &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARDAPBootstrap, Entries: 1205}
	walk := &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARDAP, Entries: 1435, FetchedAt: fetched}
	svc := &fakeReference{lookup: map[string]*entities.TLDReference{
		"amsterdam": {
			Name: "amsterdam", GTLDContract: &entities.GTLDContract{Name: "amsterdam", RegistryOperator: "Gemeente Amsterdam"}, ICANNGTLDs: gtlds,
			RootTLD: &entities.RootTLD{Name: "amsterdam", RDAPBaseURL: "https://rdap.nic.amsterdam/", Record: &entities.RootTLDRecord{
				Name: "amsterdam", Manager: "Gemeente Amsterdam",
				Administrative: &entities.RootTLDContact{Name: "Managing Director", Organisation: "SIDN (Stichting Internet Domeinregistratie Nederland)", Email: "admin@sidn.nl", Phone: "+31 26 3525500"},
				Nameservers:    []string{"ns1.dns.amsterdam"},
				DSRecords:      []entities.RootDSRecord{{KeyTag: 29930, Algorithm: 13, DigestType: 2, Digest: "66E7"}},
				RegistryURL:    "http://www.nic.amsterdam", FetchedAt: fetched,
			}},
			IANATLDs: root, IANARDAPBootstrap: bootstrap, IANARDAP: walk, SuggestedType: entities.TLDTypeGTLD,
		},
		"xn--p1ai": {
			Name: "xn--p1ai", ICANNGTLDs: gtlds, RootTLD: &entities.RootTLD{Name: "xn--p1ai", ULabel: "рф"},
			IANATLDs: root, IANARDAPBootstrap: bootstrap, IANARDAP: walk, SuggestedType: entities.TLDTypeCCTLD,
		},
	}}
	r := referenceRouter(svc)

	w := referenceDo(r, http.MethodGet, "/reference/tlds/amsterdam")
	require.Equal(t, http.StatusOK, w.Code)
	var ref map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &ref))
	assert.Equal(t, "generic", ref["suggestedType"])
	for _, source := range []string{"icannGtlds", "ianaTlds", "ianaRdapBootstrap", "ianaRdap"} {
		assert.NotNil(t, ref[source], "each fact beside its own source's status: %s", source)
	}
	rootTLD := ref["rootTld"].(map[string]any)
	assert.Equal(t, "https://rdap.nic.amsterdam/", rootTLD["rdapBaseUrl"])
	record := rootTLD["record"].(map[string]any)
	assert.Equal(t, "Gemeente Amsterdam", record["manager"])
	assert.Equal(t, "2026-12-18T03:00:00Z", record["fetchedAt"], "the record carries its own age")
	assert.Equal(t, "http://www.nic.amsterdam", record["registryUrl"])
	admin := record["administrative"].(map[string]any)
	assert.Equal(t, "SIDN (Stichting Internet Domeinregistratie Nederland)", admin["organisation"], "a contact goes out with its organisation, which is not the manager")
	assert.Equal(t, "admin@sidn.nl", admin["email"])
	assert.Len(t, record["nameservers"], 1)
	assert.Len(t, record["dsRecords"], 1)

	w = referenceDo(r, http.MethodGet, "/reference/tlds/"+url.PathEscape("рф"))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"suggestedType":"country-code"`, "an IDN ccTLD is not suggested as generic")
	assert.Contains(t, w.Body.String(), `"record":null`, "no record yet is said, not hidden")

	w = referenceDo(r, http.MethodGet, "/reference/tlds/example")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"rootTld":null`)
	assert.NotContains(t, w.Body.String(), "suggestedType", "no suggestion is no field")
}

func TestReferenceController_Refresh_ReportsTheWalkAsDeferred(t *testing.T) {
	svc := &fakeReference{refresh: &queries.ReferenceRefreshResult{Sources: []queries.ReferenceSourceRefresh{
		{Source: entities.ReferenceSourceIANATLDs, Outcome: queries.ReferenceRefreshed},
		{Source: entities.ReferenceSourceIANARDAP, Outcome: queries.ReferenceDeferred, Status: &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARDAP, Entries: 1435}},
	}}}
	w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"source":"iana-rdap","outcome":"deferred"`)
}

func TestReferenceController_Status_PublicSuffixList(t *testing.T) {
	fetched := time.Date(2026, 12, 21, 0, 0, 9, 0, time.UTC)
	svc := &fakeReference{status: []entities.ReferenceSourceStatus{
		{Source: entities.ReferenceSourcePublicSuffixList, Enabled: true, Stored: &entities.ReferenceSetStatus{
			Source: entities.ReferenceSourcePublicSuffixList, GeneratedAt: fetched.Add(-58 * time.Hour), FetchedAt: fetched,
			URL: "https://publicsuffix.org/list/public_suffix_list.dat", Entries: 6953, ETag: `"07fd"`,
		}},
	}}
	w := referenceDo(referenceRouter(svc), http.MethodGet, "/reference")
	require.Equal(t, http.StatusOK, w.Code)
	var body referenceStatusResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Sources, 1)
	assert.Equal(t, "public-suffix-list", body.Sources[0].Source)
	assert.Equal(t, fetched, body.Sources[0].Stored.FetchedAt, "the source's age")
	assert.Equal(t, 6953, body.Sources[0].Stored.Entries)
	assert.NotContains(t, w.Body.String(), "07fd", "the validator is the publisher's server's business, not a caller's")
}

func TestReferenceController_LookupTLD_PublicSuffix(t *testing.T) {
	list := &entities.ReferenceSetStatus{Source: entities.ReferenceSourcePublicSuffixList, Entries: 6953}
	rule := func(r, comment string) entities.PublicSuffix {
		p, err := entities.NewPublicSuffix(r, []string{comment})
		require.NoError(t, err)
		return *p
	}
	svc := &fakeReference{lookup: map[string]*entities.TLDReference{
		"uk": {Name: "uk", PublicSuffixList: list, PublicSuffix: entities.NewPublicSuffixFacts("uk",
			[]entities.PublicSuffix{rule("uk", "uk : https://www.iana.org/domains/root/db/uk.html")},
			[]entities.PublicSuffix{rule("ac.uk", "uk"), rule("co.uk", "uk")})},
		"co.uk":         {Name: "co.uk", PublicSuffixList: list, PublicSuffix: entities.NewPublicSuffixFacts("co.uk", []entities.PublicSuffix{rule("co.uk", "uk")}, nil)},
		"shop.uk":       {Name: "shop.uk", PublicSuffixList: list, PublicSuffix: entities.NewPublicSuffixFacts("shop.uk", nil, nil)},
		"xn--55qx5d.cn": {Name: "xn--55qx5d.cn", PublicSuffixList: list, PublicSuffix: entities.NewPublicSuffixFacts("xn--55qx5d.cn", []entities.PublicSuffix{rule("公司.cn", "cn")}, nil)},
	}}
	r := referenceRouter(svc)
	lookup := func(name string) entities.TLDReference {
		t.Helper()
		w := referenceDo(r, http.MethodGet, "/reference/tlds/"+url.PathEscape(name))
		require.Equal(t, http.StatusOK, w.Code, name)
		var ref entities.TLDReference
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &ref))
		return ref
	}

	t.Run("a top-level name: its own rule and the zones under it", func(t *testing.T) {
		ref := lookup("uk")
		require.NotNil(t, ref.PublicSuffix)
		assert.True(t, ref.PublicSuffix.Listed)
		assert.Equal(t, "uk : https://www.iana.org/domains/root/db/uk.html", ref.PublicSuffix.Rules[0].Comment)
		require.Len(t, ref.PublicSuffix.Zones, 2)
		assert.Equal(t, "co.uk", ref.PublicSuffix.Zones[1].Suffix)
		assert.Equal(t, 6953, ref.PublicSuffixList.Entries, "with the freshness of the list")
	})

	t.Run("a name with a dot is looked up, not refused", func(t *testing.T) {
		ref := lookup("co.uk")
		assert.Equal(t, "co.uk", ref.Name)
		assert.True(t, ref.PublicSuffix.Listed)
		assert.Equal(t, entities.PublicSuffixNormal, ref.PublicSuffix.Rules[0].Kind)
		assert.Empty(t, ref.PublicSuffix.Zones)

		ref = lookup("CO.UK.")
		assert.Equal(t, "co.uk", ref.Name, "any case, with or without a trailing dot")
	})

	t.Run("a zone the list does not have is a plain no", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/tlds/shop.uk")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"publicSuffix":{"listed":false,"rules":[],"zones":[]}`)
	})

	t.Run("an IDN zone asked for in Unicode", func(t *testing.T) {
		ref := lookup("公司.cn")
		assert.Equal(t, "xn--55qx5d.cn", ref.Name)
		assert.Equal(t, "公司.cn", ref.PublicSuffix.Rules[0].ULabel)
	})

	t.Run("before the list is fetched the answer is not known, which is not a no", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/tlds/be")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"publicSuffix":null,"publicSuffixList":null`)
	})
}

func TestReferenceController_Refresh_ReportsTheDailySourceAsSkipped(t *testing.T) {
	stored := &entities.ReferenceSetStatus{Source: entities.ReferenceSourcePublicSuffixList, Entries: 6953}
	svc := &fakeReference{refresh: &queries.ReferenceRefreshResult{Sources: []queries.ReferenceSourceRefresh{
		{Source: entities.ReferenceSourceICANNGTLDs, Outcome: queries.ReferenceUnchanged},
		{Source: entities.ReferenceSourcePublicSuffixList, Outcome: queries.ReferenceSkipped, Status: stored},
	}}}
	w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh")
	require.Equal(t, http.StatusOK, w.Code, "skipping is not a failure")
	var result queries.ReferenceRefreshResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	assert.Equal(t, queries.ReferenceSkipped, result.Sources[1].Outcome)
	require.NotNil(t, result.Sources[1].Status)
	assert.Equal(t, 6953, result.Sources[1].Status.Entries)
	assert.Zero(t, result.Failed())
}

func TestReferenceController_RefreshSource(t *testing.T) {
	const path = "/reference/refresh/" + entities.ReferenceSourceIANARegistrars
	refreshed := &queries.ReferenceSourceRefresh{Source: entities.ReferenceSourceIANARegistrars, Outcome: queries.ReferenceRefreshed,
		Status: &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARegistrars, Entries: 4500}}

	t.Run("needs registry:policy:admin, forced or not", func(t *testing.T) {
		svc := &fakeReference{one: refreshed}
		assert.Equal(t, http.StatusForbidden, referenceDo(referenceRouter(svc), http.MethodPost, path).Code)
		assert.Equal(t, http.StatusForbidden, referenceDo(referenceRouter(svc, ScopeRegistryPlatformAdmin), http.MethodPost, path+"?force=true").Code)
		assert.Empty(t, svc.asked, "a refused request fetches nothing")
	})

	t.Run("refreshes the one source and says what it did", func(t *testing.T) {
		svc := &fakeReference{one: refreshed}
		w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, path)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var got queries.ReferenceSourceRefresh
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.Equal(t, queries.ReferenceRefreshed, got.Outcome)
		assert.Equal(t, 4500, got.Status.Entries)
		assert.Equal(t, []string{"iana-registrars force=false"}, svc.asked)
		assert.Zero(t, svc.refreshes, "the other sources are left alone")

		referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, path+"?force=yes")
		referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh/"+entities.ReferenceSourceICANNSpec5+"?force=true")
		assert.Equal(t, []string{"iana-registrars force=false", "iana-registrars force=false", "icann-spec5 force=true"}, svc.asked, "only force=true forces")
	})

	t.Run("a refused list is a conflict that says how to force it", func(t *testing.T) {
		failed := &queries.ReferenceSourceRefresh{Source: entities.ReferenceSourceIANARegistrars, Outcome: queries.ReferenceFailed}
		svc := &fakeReference{one: failed, oneErr: fmt.Errorf("IANA registrars: %w: 10 entries fetched, 4500 stored", entities.ErrReferenceShrunk)}
		w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, path)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "force=true")
		assert.Contains(t, w.Body.String(), "10 entries fetched, 4500 stored")
		assert.Contains(t, w.Body.String(), `"outcome":"failed"`)
	})

	t.Run("a list older than the stored one is a conflict, not an unchanged refresh", func(t *testing.T) {
		failed := &queries.ReferenceSourceRefresh{Source: entities.ReferenceSourceIANARegistrars, Outcome: queries.ReferenceFailed}
		svc := &fakeReference{one: failed, oneErr: fmt.Errorf("%w: fetched before the stored registrar list", entities.ErrReferenceOutOfOrder)}
		w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, path)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "refresh again")
		assert.Contains(t, w.Body.String(), `"outcome":"failed"`)
	})

	t.Run("force is for the two lists, an unknown source is not found, a failed fetch is a bad gateway", func(t *testing.T) {
		svc := &fakeReference{one: refreshed}
		w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh/"+entities.ReferenceSourceICANNGTLDs+"?force=true")
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Empty(t, svc.asked)

		svc = &fakeReference{oneErr: fmt.Errorf("%w: sync", entities.ErrReferenceSourceUnknown)}
		assert.Equal(t, http.StatusNotFound, referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/refresh/sync").Code)

		svc = &fakeReference{one: &queries.ReferenceSourceRefresh{Outcome: queries.ReferenceFailed}, oneErr: fmt.Errorf("%w: answered 503", entities.ErrReferenceFetch)}
		assert.Equal(t, http.StatusBadGateway, referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, path).Code)
	})
}
