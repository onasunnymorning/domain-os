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
