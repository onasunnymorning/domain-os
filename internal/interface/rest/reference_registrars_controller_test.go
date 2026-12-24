package rest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeReferenceRegistrars is the registrar lookup as the controller sees it.
type fakeReferenceRegistrars struct {
	registrars   map[int]*entities.RegistrarReference
	registrarErr error
	// requests records the lookups asked for, as "gurID force".
	requests   []string
	request    *queries.RegistrarLookupRequest
	requestErr error
}

func (f *fakeReferenceRegistrars) SuggestRegistrar(ctx context.Context, gurID int) (*queries.RegistrarSuggestion, error) {
	ref, err := f.LookupRegistrar(ctx, gurID)
	if err != nil {
		return nil, err
	}
	return &queries.RegistrarSuggestion{Known: f.registrars[gurID] != nil, Suggestion: entities.NewRegistrarOnboardingSuggestion(*ref), Reference: ref}, nil
}

func (f *fakeReferenceRegistrars) RequestRegistrarLookup(_ context.Context, gurID int, force bool) (*queries.RegistrarLookupRequest, error) {
	f.requests = append(f.requests, fmt.Sprintf("%d %t", gurID, force))
	if f.requestErr != nil {
		return nil, f.requestErr
	}
	return f.request, nil
}

func (f *fakeReferenceRegistrars) LookupRegistrar(_ context.Context, gurID int) (*entities.RegistrarReference, error) {
	if f.registrarErr != nil {
		return nil, f.registrarErr
	}
	if gurID <= 0 {
		return nil, fmt.Errorf("%w: %d is not an IANA registrar ID", entities.ErrReferenceEntryInvalid, gurID)
	}
	if ref, ok := f.registrars[gurID]; ok {
		return ref, nil
	}
	return &entities.RegistrarReference{GurID: gurID}, nil
}

func (f *fakeReferenceRegistrars) RefreshRegistrarLookup(context.Context, int, bool) (*queries.RegistrarLookupRefresh, error) {
	return nil, errors.New("the API never looks a registrar up itself")
}

func TestReferenceController_LookupRegistrar(t *testing.T) {
	fetched := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	list := &entities.ReferenceSetStatus{Source: entities.ReferenceSourceICANNRegistrars, GeneratedAt: fetched, FetchedAt: fetched, URL: "https://www.icann.org/list/csvdownload", Entries: 3330}
	svc := &fakeReference{}
	svc.registrars = map[int]*entities.RegistrarReference{
		146: {GurID: 146, ICANNRegistrars: list, AccreditedRegistrar: &entities.AccreditedRegistrar{
			GurID: 146, Name: "GoDaddy.com, LLC", Country: "United States of America", CountryCode: "US",
			ContactName: "Legal Department", ContactPhone: "+1 4805058800", ContactEmail: "legal@godaddy.com", URL: "http://www.godaddy.com",
		}},
		4000: {GurID: 4000, ICANNRegistrars: list},
		81: {GurID: 81, Lookup: &entities.RegistrarLookup{GurID: 81, Domain: "gandi.net", LookedUpAt: fetched, Answers: []entities.RegistrarLookupAnswer{
			{Source: entities.RegistrarLookupRegistryRDAP, Asked: "https://rdap.verisign.com/net/v1/domain/gandi.net", FetchedAt: fetched, Outcome: entities.RegistrarLookupAnswered, NamedGurID: 81, Verified: true,
				Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net", AbusePhone: "+33.170377661"}},
			{Source: entities.RegistrarLookupRegistrarRDAP, Outcome: entities.RegistrarLookupFailed, Detail: "timeout"},
			{Source: entities.RegistrarLookupRegistryWHOIS, Asked: "whois.verisign-grs.com:43", FetchedAt: fetched, Outcome: entities.RegistrarLookupAnswered,
				Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", Street: []string{"63-65 boulevard Massena"}, City: "Paris", CountryCode: "FR"}},
		}}},
	}
	// Reading is open to any authenticated caller: no scope is granted.
	r := referenceRouter(svc)

	t.Run("on the list", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/registrars/146")
		require.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{
			"gurId": 146,
			"accreditedRegistrar": {
				"gurId": 146, "name": "GoDaddy.com, LLC", "country": "United States of America", "countryCode": "US",
				"contactName": "Legal Department", "contactPhone": "+1 4805058800", "contactEmail": "legal@godaddy.com", "url": "http://www.godaddy.com"
			},
			"icannRegistrars": {"source": "icann-registrars", "generatedAt": "2026-12-24T09:00:00Z", "fetchedAt": "2026-12-24T09:00:00Z", "url": "https://www.icann.org/list/csvdownload", "entries": 3330},
			"lookup": null
		}`, w.Body.String())
	})

	t.Run("looked up: each service's answer, with what it is worth", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/registrars/81")
		require.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{
			"gurId": 81, "accreditedRegistrar": null, "icannRegistrars": null,
			"lookup": {"gurId": 81, "domain": "gandi.net", "lookedUpAt": "2026-12-24T09:00:00Z", "answers": [
				{"source": "registry-rdap", "asked": "https://rdap.verisign.com/net/v1/domain/gandi.net", "fetchedAt": "2026-12-24T09:00:00Z", "outcome": "answered",
				 "namedGurId": 81, "verified": true, "facts": {"name": "Gandi SAS", "abuseEmail": "abuse@support.gandi.net", "abusePhone": "+33.170377661"}},
				{"source": "registrar-rdap", "outcome": "failed", "detail": "timeout", "verified": false},
				{"source": "registry-whois", "asked": "whois.verisign-grs.com:43", "fetchedAt": "2026-12-24T09:00:00Z", "outcome": "answered", "verified": false,
				 "facts": {"name": "Gandi SAS", "street": ["63-65 boulevard Massena"], "city": "Paris", "countryCode": "FR"}}
			]}
		}`, w.Body.String())
	})

	t.Run("not on the list is an answer, not an error", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/registrars/4000")
		require.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Nil(t, body["accreditedRegistrar"])
		assert.NotNil(t, body["icannRegistrars"])
	})

	t.Run("before the list is fetched nothing is known, and both say so", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/registrars/82")
		require.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"gurId": 82, "accreditedRegistrar": null, "icannRegistrars": null, "lookup": null}`, w.Body.String())
	})

	t.Run("not an IANA ID", func(t *testing.T) {
		for _, id := range []string{"godaddy", "0", "-1", "1.5"} {
			w := referenceDo(r, http.MethodGet, "/reference/registrars/"+id)
			assert.Equal(t, http.StatusBadRequest, w.Code, id)
		}
	})

	t.Run("a failed read", func(t *testing.T) {
		svc.registrarErr = errors.New("connection reset")
		defer func() { svc.registrarErr = nil }()
		w := referenceDo(r, http.MethodGet, "/reference/registrars/146")
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestReferenceController_SuggestRegistrar(t *testing.T) {
	fetched := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	answers := []entities.RegistrarLookupAnswer{
		{Source: entities.RegistrarLookupRegistryRDAP, Asked: "https://rdap.verisign.com/net/v1/domain/gandi.net", FetchedAt: fetched, Outcome: entities.RegistrarLookupAnswered, NamedGurID: 81,
			Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net", AbusePhone: "tel:+33.170377661"}},
		{Source: entities.RegistrarLookupRegistrarRDAP, Outcome: entities.RegistrarLookupNotAsked},
		{Source: entities.RegistrarLookupRegistryWHOIS, Asked: "whois.verisign-grs.com:43", FetchedAt: fetched, Outcome: entities.RegistrarLookupAnswered,
			Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", City: "Paris", CountryCode: "FR", Phone: "+3.3170377880"}},
	}
	lookup, err := entities.NewRegistrarLookup(81, "gandi.net", fetched, answers)
	require.NoError(t, err)
	svc := &fakeReference{}
	svc.registrars = map[int]*entities.RegistrarReference{81: {
		GurID:               81,
		AccreditedRegistrar: &entities.AccreditedRegistrar{GurID: 81, Name: "Gandi SAS", CountryCode: "FR", ContactEmail: "icann@gandi.net", URL: "https://www.gandi.net"},
		ICANNRegistrars:     &entities.ReferenceSetStatus{Source: entities.ReferenceSourceICANNRegistrars, FetchedAt: fetched},
		Lookup:              lookup,
	}}
	r := referenceRouter(svc) // no scope: reading is open to any authenticated caller

	t.Run("a proposal per field, each with its source", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/registrars/81/suggestion")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var got struct {
			Known      bool `json:"known"`
			Suggestion struct {
				GurID          int    `json:"gurId"`
				PostalInfoType string `json:"postalInfoType"`
				Fields         []struct {
					Field    string `json:"field"`
					Proposed *struct {
						Value    string `json:"value"`
						Source   string `json:"source"`
						Verified bool   `json:"verified"`
					} `json:"proposed"`
					Others []struct {
						Value  string `json:"value"`
						Caveat string `json:"caveat"`
					} `json:"others"`
				} `json:"fields"`
			} `json:"suggestion"`
			Reference       *entities.RegistrarReference `json:"reference"`
			LookupAllowedAt *time.Time                   `json:"lookupAllowedAt"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.True(t, got.Known)
		assert.Equal(t, 81, got.Suggestion.GurID)
		assert.Equal(t, "int", got.Suggestion.PostalInfoType)
		require.Len(t, got.Suggestion.Fields, len(entities.RegistrarSuggestionFields()))
		email := got.Suggestion.Fields[0]
		assert.Equal(t, entities.RegistrarFieldEmail, email.Field)
		require.NotNil(t, email.Proposed)
		assert.Equal(t, "abuse@support.gandi.net", email.Proposed.Value)
		assert.Equal(t, entities.RegistrarLookupRegistryRDAP, email.Proposed.Source)
		assert.True(t, email.Proposed.Verified)
		require.Len(t, email.Others, 1)
		assert.Equal(t, "icann@gandi.net", email.Others[0].Value)
		assert.Equal(t, entities.RegistrarSuggestionNotAbuseContact, email.Others[0].Caveat)
		require.NotNil(t, got.Reference)
		assert.NotNil(t, got.Reference.Lookup)
		assert.Contains(t, w.Body.String(), `"lookupAllowedAt":null`)
	})

	t.Run("a field nothing is suggested for is there, with null and an empty list", func(t *testing.T) {
		w := referenceDo(r, http.MethodGet, "/reference/registrars/4242/suggestion")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"known":false`)
		assert.Contains(t, w.Body.String(), `{"field":"email","proposed":null,"others":[]}`)
	})

	t.Run("not an IANA ID, and a failed read", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, referenceDo(r, http.MethodGet, "/reference/registrars/gandi/suggestion").Code)
		assert.Equal(t, http.StatusBadRequest, referenceDo(r, http.MethodGet, "/reference/registrars/0/suggestion").Code)
		svc.registrarErr = errors.New("connection reset")
		defer func() { svc.registrarErr = nil }()
		assert.Equal(t, http.StatusInternalServerError, referenceDo(r, http.MethodGet, "/reference/registrars/81/suggestion").Code)
	})

	t.Run("reading starts no lookup", func(t *testing.T) {
		assert.Empty(t, svc.requests)
	})
}

func TestReferenceController_RequestRegistrarLookup(t *testing.T) {
	const path = "/reference/registrars/81/lookup"
	due := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	t.Run("needs registry:policy:admin", func(t *testing.T) {
		svc := &fakeReference{}
		assert.Equal(t, http.StatusForbidden, referenceDo(referenceRouter(svc), http.MethodPost, path).Code)
		assert.Equal(t, http.StatusForbidden, referenceDo(referenceRouter(svc, ScopeRegistryPlatformAdmin), http.MethodPost, path+"?force=true").Code)
		assert.Empty(t, svc.requests, "a refused request starts nothing")
	})

	for name, tc := range map[string]struct {
		result *queries.RegistrarLookupRequest
		err    error
		query  string
		status int
		asked  string
		body   string
	}{
		"started":                      {result: &queries.RegistrarLookupRequest{GurID: 81, Outcome: queries.RegistrarLookupStarted, Run: &queries.RegistrarLookupRun{WorkflowID: "lookup-registrar-81", RunID: "r1"}}, status: http.StatusAccepted, asked: "81 false", body: `"workflowId":"lookup-registrar-81"`},
		"joined the one running":       {result: &queries.RegistrarLookupRequest{GurID: 81, Outcome: queries.RegistrarLookupRunning, Run: &queries.RegistrarLookupRun{WorkflowID: "lookup-registrar-81", RunID: "r1", Running: true}}, status: http.StatusAccepted, asked: "81 false", body: `"outcome":"running"`},
		"forced":                       {result: &queries.RegistrarLookupRequest{GurID: 81, Outcome: queries.RegistrarLookupStarted, Run: &queries.RegistrarLookupRun{WorkflowID: "lookup-registrar-81", RunID: "r2"}}, query: "?force=true", status: http.StatusAccepted, asked: "81 true", body: `"outcome":"started"`},
		"looked up within the hour":    {result: &queries.RegistrarLookupRequest{GurID: 81, Outcome: queries.ReferenceSkipped, DueAt: &due}, status: http.StatusOK, asked: "81 false", body: `"dueAt":"2026-12-24T10:00:00Z"`},
		"no lookups here":              {result: &queries.RegistrarLookupRequest{GurID: 81, Outcome: queries.ReferenceDisabled}, status: http.StatusOK, asked: "81 false", body: `"outcome":"disabled"`},
		"not in IANA's list":           {err: fmt.Errorf("%w: 81", entities.ErrReferenceRegistrarUnknown), status: http.StatusNotFound, asked: "81 false", body: "no registrar with that ID"},
		"the store failed":             {err: errors.New("connection reset"), status: http.StatusInternalServerError, asked: "81 false", body: "connection reset"},
		"the worker cannot be reached": {err: fmt.Errorf("%w: %w", entities.ErrRegistrarLookupNotStarted, errors.New("dial tcp 10.0.0.7:7233: connection refused")), status: http.StatusServiceUnavailable, asked: "81 false", body: `{"error":"the registrar lookup could not be started"}`},
		"force that is neither":        {query: "?force=maybe", status: http.StatusBadRequest, body: "force must be true or false"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &fakeReference{}
			svc.request, svc.requestErr = tc.result, tc.err
			w := referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, path+tc.query)
			assert.Equal(t, tc.status, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), tc.body)
			assert.NotContains(t, w.Body.String(), "10.0.0.7", "where the workflow service is, is not the caller's business")
			if tc.asked == "" {
				assert.Empty(t, svc.requests)
			} else {
				assert.Equal(t, []string{tc.asked}, svc.requests)
			}
		})
	}

	t.Run("not an IANA ID", func(t *testing.T) {
		svc := &fakeReference{}
		assert.Equal(t, http.StatusBadRequest, referenceDo(referenceRouter(svc, ScopeRegistryPolicyAdmin), http.MethodPost, "/reference/registrars/gandi/lookup").Code)
		assert.Empty(t, svc.requests)
	})
}
