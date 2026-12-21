package reference

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/gtlds.json")
	require.NoError(t, err)
	return body
}

func byName(t *testing.T, set *entities.GTLDContractSet, name string) entities.GTLDContract {
	t.Helper()
	for _, c := range set.Contracts {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("%s not in the set", name)
	return entities.GTLDContract{}
}

func TestParseGTLDs_Fixture(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	set, err := ParseGTLDs(fixture(t), "https://www.icann.org/gtlds.json", now)
	require.NoError(t, err)

	assert.Len(t, set.Contracts, 11)
	assert.Zero(t, set.Rejected)
	assert.Equal(t, time.Date(2026, 12, 20, 13, 47, 42, 308000000, time.UTC), set.GeneratedAt, "updatedOn, with ICANN's colon-less zone")
	assert.Equal(t, now, set.FetchedAt)
	status := set.Status()
	assert.Equal(t, entities.ReferenceSourceICANNGTLDs, status.Source)
	assert.Equal(t, 11, status.Entries)
	assert.True(t, strings.Compare(set.Contracts[0].Name, set.Contracts[1].Name) < 0, "sorted by name")

	amsterdam := byName(t, set, "amsterdam")
	assert.Equal(t, "Gemeente Amsterdam", amsterdam.RegistryOperator)
	assert.Equal(t, "1-1322-54903", amsterdam.ApplicationID)
	require.NotNil(t, amsterdam.ContractSignedOn)
	assert.Equal(t, "2014-07-24", amsterdam.ContractSignedOn.Format("2006-01-02"))
	require.NotNil(t, amsterdam.DelegatedOn)
	assert.Equal(t, "2014-12-25", amsterdam.DelegatedOn.Format("2006-01-02"))
	assert.True(t, amsterdam.Active())
	require.NotNil(t, amsterdam.Specification13)
	assert.False(t, *amsterdam.Specification13)

	com := byName(t, set, "com")
	assert.Equal(t, "VeriSign, Inc.", com.RegistryOperator)
	assert.Empty(t, com.ApplicationID, "a legacy gTLD has no application")

	google := byName(t, set, "google")
	require.NotNil(t, google.Specification13)
	assert.True(t, *google.Specification13, "a brand TLD")

	idn := byName(t, set, "xn--3ds443g")
	assert.Equal(t, "在线", idn.ULabel)

	museum := byName(t, set, "museum")
	require.NotNil(t, museum.ThirdOrLowerLevelRegistration)
	assert.True(t, *museum.ThirdOrLowerLevelRegistration)

	abarth := byName(t, set, "abarth")
	assert.True(t, abarth.ContractTerminated)
	assert.Empty(t, abarth.RegistryOperator)
	assert.Nil(t, abarth.ContractSignedOn)
	assert.Nil(t, abarth.Specification13, "ICANN does not say for a terminated agreement")
	require.NotNil(t, abarth.RemovedOn)
	assert.False(t, abarth.Active())

	hotel := byName(t, set, "hotel")
	assert.Nil(t, hotel.DelegatedOn)
	assert.False(t, hotel.Active(), "contracted, not yet in the root")
}

func TestParseGTLDs_Refusals(t *testing.T) {
	now := time.Now().UTC()
	entry := func(name string) string {
		return `{"gTLD":"` + name + `","registryOperator":"Example Registry","contractTerminated":false,"delegationDate":"2020-01-01"}`
	}
	cases := map[string]struct {
		body string
		want error
	}{
		"not json":           {`<html>`, entities.ErrReferenceMalformed},
		"another version":    {`{"version":3,"updatedOn":"2026-12-20T13:47:42.308+0000","gTLDs":[]}`, entities.ErrReferenceMalformed},
		"no entries":         {`{"version":2,"updatedOn":"2026-12-20T13:47:42.308+0000","gTLDs":[]}`, entities.ErrReferenceMalformed},
		"no generation time": {`{"version":2,"gTLDs":[` + entry("example") + `]}`, entities.ErrReferenceMalformed},
		"listed twice":       {`{"version":2,"updatedOn":"2026-12-20T13:47:42.308+0000","gTLDs":[` + entry("example") + `,` + entry("EXAMPLE") + `]}`, entities.ErrReferenceMalformed},
		"mostly invalid":     {`{"version":2,"updatedOn":"2026-12-20T13:47:42.308+0000","gTLDs":[` + entry("example") + `,` + entry("") + `,` + entry("a.b") + `]}`, entities.ErrReferenceEntriesRejects},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseGTLDs([]byte(tc.body), "test", now)
			assert.ErrorIs(t, err, tc.want)
		})
	}

	t.Run("an invalid entry is left out and counted", func(t *testing.T) {
		body := `{"version":2,"updatedOn":"2026-12-20T13:47:42Z","gTLDs":[` + entry("example") + `,` + entry("other") + `,{"gTLD":"bad","delegationDate":"yesterday"}]}`
		set, err := ParseGTLDs([]byte(body), "test", now)
		require.NoError(t, err)
		assert.Len(t, set.Contracts, 2)
		assert.Equal(t, 1, set.Rejected)
	})
}

func TestRedacted(t *testing.T) {
	assert.Equal(t, "https://mirror.example/gtlds.json", redacted("https://user:secret@mirror.example/gtlds.json?token=abc#frag"),
		"what is stored and shown carries no credential")
	assert.Equal(t, "https://www.icann.org/resources/registries/gtlds/v2/gtlds.json", redacted("https://www.icann.org/resources/registries/gtlds/v2/gtlds.json"))
	assert.NotContains(t, redacted("https://mirror.example/%zz?token=abc"), "abc", "a URL that cannot be parsed is not shown")
}

func TestSources_FetchGTLDContracts(t *testing.T) {
	body := fixture(t)
	generated := time.Date(2026, 12, 20, 13, 47, 42, 0, time.UTC)
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		switch r.URL.Path {
		case "/gtlds.json":
			if since := r.Header.Get("If-Modified-Since"); since != "" {
				if at, err := http.ParseTime(since); err == nil && !generated.After(at) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
			_, _ = w.Write(body)
		case "/elsewhere":
			http.Redirect(w, r, "http://other.invalid/gtlds.json", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	t.Run("first fetch", func(t *testing.T) {
		s := NewSources(Config{GTLDsURL: srv.URL + "/gtlds.json"}, nil)
		assert.True(t, s.Enabled(entities.ReferenceSourceICANNGTLDs))
		set, err := s.FetchGTLDContracts(ctx, nil)
		require.NoError(t, err)
		assert.Len(t, set.Contracts, 11)
		assert.Equal(t, srv.URL+"/gtlds.json", set.URL)
		assert.Empty(t, seen.Get("If-Modified-Since"))
		assert.Equal(t, userAgent, seen.Get("User-Agent"))
	})

	t.Run("nothing newer than what is stored", func(t *testing.T) {
		s := NewSources(Config{GTLDsURL: srv.URL + "/gtlds.json"}, nil)
		_, err := s.FetchGTLDContracts(ctx, &entities.ReferenceSetStatus{GeneratedAt: generated.Add(time.Second)})
		assert.ErrorIs(t, err, entities.ErrReferenceNotModified)
		assert.NotEmpty(t, seen.Get("If-Modified-Since"))
	})

	t.Run("something newer than what is stored", func(t *testing.T) {
		s := NewSources(Config{GTLDsURL: srv.URL + "/gtlds.json"}, nil)
		set, err := s.FetchGTLDContracts(ctx, &entities.ReferenceSetStatus{GeneratedAt: generated.Add(-24 * time.Hour)})
		require.NoError(t, err)
		assert.Len(t, set.Contracts, 11)
	})

	t.Run("source turned off", func(t *testing.T) {
		s := NewSources(Config{}, nil)
		assert.False(t, s.Enabled(entities.ReferenceSourceICANNGTLDs))
		_, err := s.FetchGTLDContracts(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
	})

	t.Run("an unknown source is not enabled", func(t *testing.T) {
		assert.False(t, NewSources(Config{GTLDsURL: srv.URL}, nil).Enabled("iana-root"))
	})

	t.Run("not found", func(t *testing.T) {
		_, err := NewSources(Config{GTLDsURL: srv.URL + "/missing"}, nil).FetchGTLDContracts(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceFetch)
	})

	t.Run("larger than the limit", func(t *testing.T) {
		_, err := NewSources(Config{GTLDsURL: srv.URL + "/gtlds.json", MaxBytes: 512}, nil).FetchGTLDContracts(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceResponseLarge)
	})

	t.Run("a redirect to another host is refused", func(t *testing.T) {
		_, err := NewSources(Config{GTLDsURL: srv.URL + "/elsewhere"}, nil).FetchGTLDContracts(ctx, nil)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.Contains(t, err.Error(), "refused")
	})
}
