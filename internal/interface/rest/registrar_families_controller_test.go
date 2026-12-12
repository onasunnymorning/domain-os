package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Anyone signed in reads the families; changing one needs
// registrar:families:admin, which epp:policy:admin does not stand in for.
func TestRegistrarFamiliesPermissions(t *testing.T) {
	r, _ := eppPoliciesRouter(t, ScopeEPPPolicyAdmin)
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/registrar-families", "").Code)
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodGet, "/registrar-families/acme", "").Code)
	for _, m := range []string{http.MethodPut, http.MethodDelete} {
		w := do(r, m, "/registrar-families/acme", `{"members":[]}`)
		assert.Equal(t, http.StatusForbidden, w.Code, m)
		assert.Contains(t, w.Body.String(), ScopeRegistrarFamiliesAdmin)
	}
}

func TestRegistrarFamiliesAPI(t *testing.T) {
	r, repo := eppPoliciesRouter(t, ScopeRegistrarFamiliesAdmin)

	w := do(r, http.MethodGet, "/registrar-families", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `[]`, w.Body.String())

	w = do(r, http.MethodPut, "/registrar-families/acme", `{"display_name":"Acme Group","description":"the Acme accreditations","members":["rar-b","rar-a"]}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var f entities.RegistrarFamily
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &f))
	assert.Equal(t, "Acme Group", f.DisplayName)
	assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b"}, f.Members)
	assert.Empty(t, f.EPPPolicy)
	assert.Equal(t, "ops@example.com", f.UpdatedBy)

	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodPut, "/registrar-families/Acme", `{}`).Code, "a bad name")
	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodPut, "/registrar-families/acme", `{`).Code, "a bad body")
	assert.Equal(t, http.StatusConflict, do(r, http.MethodPut, "/registrar-families/other", `{"members":["rar-b"]}`).Code, "in another family")
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodPut, "/registrar-families/other", `{"members":["nobody"]}`).Code, "an unknown member")

	w = do(r, http.MethodGet, "/registrars/rar-b/family", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"name":"acme"`)
	assert.Equal(t, http.StatusNoContent, do(r, http.MethodGet, "/registrars/rar-c/family", "").Code, "in no family")
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodGet, "/registrars/nobody/family", "").Code)

	// A policy is not the family's save to set: a body naming one is
	// refused, not accepted and ignored.
	for _, body := range []string{`{"policy":"probation","members":["rar-a"]}`, `{"epp_policy":"probation","members":["rar-a"]}`} {
		assert.Equal(t, http.StatusBadRequest, do(r, http.MethodPut, "/registrar-families/acme", body).Code, body)
	}
	w = do(r, http.MethodPut, "/registrar-families/acme", `{"members":["rar-a"]}`)
	require.Equal(t, http.StatusOK, w.Code)

	w = do(r, http.MethodGet, "/registrar-families/acme", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"members":["rar-a"]`)

	assert.Equal(t, http.StatusNoContent, do(r, http.MethodDelete, "/registrar-families/acme", "").Code)
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodGet, "/registrar-families/acme", "").Code)
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodDelete, "/registrar-families/acme", "").Code)
	assert.Equal(t, entities.EventRegistrarFamilyDeleted, repo.Events[len(repo.Events)-1].Type)
}

// The members of a family that has an EPP policy are limited together, so
// changing them, or deleting the family, needs epp:policy:admin as well.
func TestRegistrarFamiliesLimitedFamilyNeedsPolicyPermission(t *testing.T) {
	r, repo := eppPoliciesRouter(t, ScopeRegistrarFamiliesAdmin)
	require.Equal(t, http.StatusOK, do(r, http.MethodPut, "/registrar-families/acme", `{"members":["rar-a"]}`).Code)
	require.NoError(t, repo.AssignFamilyPolicy(context.Background(), "acme", entities.EPPPolicyDefault, func(string) []entities.DomainEvent { return nil }))

	w := do(r, http.MethodPut, "/registrar-families/acme", `{"members":["rar-a","rar-b"]}`)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), ScopeEPPPolicyAdmin)
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodDelete, "/registrar-families/acme", "").Code)
	assert.Equal(t, http.StatusOK, do(r, http.MethodPut, "/registrar-families/acme", `{"display_name":"Acme","members":["rar-a"]}`).Code, "its names, with the same members")

	// The same repository, for a caller who holds both.
	both := gin.New()
	NewRegistrarFamiliesController(both, services.NewRegistrarFamilyService(repo, policyRegistrars{}, nil), func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), []string{ScopeRegistrarFamiliesAdmin, ScopeEPPPolicyAdmin}))
		c.Next()
	})
	assert.Equal(t, http.StatusOK, do(both, http.MethodPut, "/registrar-families/acme", `{"members":["rar-a","rar-b"]}`).Code)
	assert.Equal(t, http.StatusNoContent, do(both, http.MethodDelete, "/registrar-families/acme", "").Code)
}

// If-None-Match: * creates only; If-Match refuses a save made from a
// version since replaced.
func TestRegistrarFamiliesConditionalSave(t *testing.T) {
	r, _ := eppPoliciesRouter(t, ScopeRegistrarFamiliesAdmin)
	with := func(header, value, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/registrar-families/acme", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(header, value)
		r.ServeHTTP(w, req)
		return w
	}
	w := with("If-None-Match", "*", `{"members":["rar-a"]}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var f entities.RegistrarFamily
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &f))

	assert.Equal(t, http.StatusPreconditionFailed, with("If-None-Match", "*", `{"members":[]}`).Code, "an existing family keeps its members")
	assert.Equal(t, http.StatusPreconditionFailed, with("If-Match", `"2000-01-01T00:00:00Z"`, `{"members":[]}`).Code)
	assert.Equal(t, http.StatusBadRequest, with("If-Match", "yesterday", `{"members":[]}`).Code)
	assert.Contains(t, do(r, http.MethodGet, "/registrar-families/acme", "").Body.String(), `"rar-a"`, "members kept")

	version := f.UpdatedAt.Format("2006-01-02T15:04:05.999999999Z07:00")
	assert.Equal(t, http.StatusOK, with("If-Match", `"`+version+`"`, `{"members":["rar-b"]}`).Code, "the version that was read")
}

// Suggestions are an administrator's: reading them needs the permission too.
func TestRegistrarFamilySuggestionsAPI(t *testing.T) {
	reader, _ := eppPoliciesRouter(t)
	assert.Equal(t, http.StatusForbidden, do(reader, http.MethodGet, "/registrar-family-suggestions", "").Code)
	assert.Equal(t, http.StatusForbidden, do(reader, http.MethodPost, "/registrar-family-suggestions/apply", `{"all":true}`).Code)

	r, _ := eppPoliciesRouter(t, ScopeRegistrarFamiliesAdmin)
	w := do(r, http.MethodGet, "/registrar-family-suggestions", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"catalogue_as_of":"","suggestions":[],"dismissed":0}`, w.Body.String(), "the test router has no catalogue")

	w = do(r, http.MethodPost, "/registrar-family-suggestions/apply", `{"all":true}`)
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"applied":[],"skipped":[]}`, w.Body.String())

	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodPost, "/registrar-family-suggestions/apply", `{}`).Code, "ids or all")
	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodPost, "/registrar-family-suggestions/apply", `{"everything":true}`).Code, "an unknown field")
	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodPost, "/registrar-family-suggestions/dismiss", `{"ids":[]}`).Code)
	assert.Equal(t, http.StatusNoContent, do(r, http.MethodPost, "/registrar-family-suggestions/dismiss", `{"ids":["add_member:acme:rar-a"]}`).Code)
	assert.Equal(t, http.StatusNoContent, do(r, http.MethodPost, "/registrar-family-suggestions/restore", "").Code)

	// A family may be named "suggestions": the routes do not take the name.
	assert.Equal(t, http.StatusOK, do(r, http.MethodPut, "/registrar-families/suggestions", `{"members":[]}`).Code)
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/registrar-families/suggestions", "").Code)
}

// Anyone signed in reads the report, as the families themselves.
func TestRegistrarFamilyReportAPI(t *testing.T) {
	r, repo := eppPoliciesRouter(t)
	repo.DomainCounts = []entities.RegistrarFamilyDomainCount{{Registrars: 2, Domains: 8}}

	w := do(r, http.MethodGet, "/registrar-family-report?tld=Example&created_after=2026-01-01T00:00:00Z", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{
		"filter": {"tld": "example", "created_after": "2026-01-01T00:00:00Z"},
		"domains": 8,
		"families": [],
		"unaffiliated": {"active_registrars": 2, "domains": 8, "share": 1}
	}`, w.Body.String())

	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodGet, "/registrar-family-report?created_before=yesterday", "").Code)
	assert.Equal(t, http.StatusBadRequest, do(r, http.MethodGet, "/registrar-family-report?created_after=2026-02-01T00:00:00Z&created_before=2026-01-01T00:00:00Z", "").Code)
}
