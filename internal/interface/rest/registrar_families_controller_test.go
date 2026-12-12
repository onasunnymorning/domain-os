package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

	// A policy sent with the family is not the save's to set.
	w = do(r, http.MethodPut, "/registrar-families/acme", `{"epp_policy":"probation","policy":"probation","members":["rar-a"]}`)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "epp_policy")

	w = do(r, http.MethodGet, "/registrar-families/acme", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"members":["rar-a"]`)

	assert.Equal(t, http.StatusNoContent, do(r, http.MethodDelete, "/registrar-families/acme", "").Code)
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodGet, "/registrar-families/acme", "").Code)
	assert.Equal(t, http.StatusNotFound, do(r, http.MethodDelete, "/registrar-families/acme", "").Code)
	assert.Equal(t, entities.EventRegistrarFamilyDeleted, repo.Events[len(repo.Events)-1].Type)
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
