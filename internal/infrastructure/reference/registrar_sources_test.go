package reference

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// The fetcher is the port both syncs are handed.
var (
	_ repositories.IANARepository  = (*Sources)(nil)
	_ repositories.ICANNRepository = (*Sources)(nil)
)

const registrarIDsXML = `<?xml version='1.0' encoding='UTF-8'?>
<registry xmlns="http://www.iana.org/assignments" id="registrar-ids">
  <title>Registrar IDs</title>
  <updated>2026-12-18</updated>
  <registry id="registrar-ids-1">
    <title>Registrar IDs</title>
    <record updated="1999-10-25">
      <value>1</value>
      <name>Reserved</name>
      <status>Reserved</status>
    </record>
    <record updated="2024-05-01">
      <value>292</value>
      <name>Example Registrar, Inc.</name>
      <status>Accredited</status>
      <rdapurl><server>https://rdap.registrar.example/</server></rdapurl>
    </record>
    <record updated="2020-01-01">
      <value> 9999 </value>
      <name>A Terminated Registrar</name>
      <status>Terminated</status>
    </record>
    <record>
      <value>10000-65535</value>
      <name>Unassigned</name>
      <status>Reserved</status>
    </record>
  </registry>
</registry>`

const reservedNamesXML = `<?xml version="1.0" encoding="UTF-8"?>
<registry id="reserved-names">
  <title>Reserved Names</title>
  <registry id="igo">
    <record><name>An organisation</name><label1>example-igo</label1><label2>xn--example-igo</label2></record>
    <record><name>Another</name><label1>other-igo</label1></record>
  </registry>
  <registry id="redcross">
    <record><name>Twice</name><label1>example-igo</label1><label2>redcross</label2></record>
  </registry>
</registry>`

func TestParseIANARegistrars(t *testing.T) {
	registrars, err := ParseIANARegistrars([]byte(registrarIDsXML))
	require.NoError(t, err)
	require.Len(t, registrars, 3, "a record whose ID is not a number is left out")
	assert.Equal(t, 1, registrars[0].GurID)
	assert.Equal(t, entities.IANARegistrarStatusReserved, registrars[0].Status)
	assert.Equal(t, 292, registrars[1].GurID)
	assert.Equal(t, "Example Registrar, Inc.", registrars[1].Name)
	assert.Equal(t, entities.IANARegistrarStatusAccredited, registrars[1].Status)
	assert.Equal(t, "https://rdap.registrar.example/", registrars[1].RdapURL)
	assert.Equal(t, 9999, registrars[2].GurID, "an ID is read without the space around it")
	assert.Equal(t, entities.IANARegistrarStatusTerminated, registrars[2].Status)
}

func TestParseIANARegistrars_Refused(t *testing.T) {
	for name, body := range map[string]string{
		"not XML":              "<html><body>Maintenance</body>",
		"no registrar":         `<registry id="registrar-ids"><registry id="registrar-ids-1"></registry></registry>`,
		"only unreadable IDs":  `<registry><registry><record><value>1-10</value><name>x</name></record></registry></registry>`,
		"another kind of file": `<registry id="reserved-names"><registry id="igo"><record><label1>a</label1></record></registry></registry>`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseIANARegistrars([]byte(body))
			assert.ErrorIs(t, err, entities.ErrReferenceMalformed)
		})
	}
}

func TestParseSpec5Labels(t *testing.T) {
	labels, err := ParseSpec5Labels([]byte(reservedNamesXML))
	require.NoError(t, err)
	byLabel := map[string]string{}
	for _, l := range labels {
		_, dup := byLabel[l.Label]
		require.False(t, dup, "%s is returned once", l.Label)
		byLabel[l.Label] = l.Type
	}
	assert.Equal(t, "igo", byLabel["example-igo"], "the first list that names a label keeps it")
	assert.Equal(t, "igo", byLabel["xn--example-igo"])
	assert.Equal(t, "igo", byLabel["other-igo"])
	assert.Equal(t, "redcross", byLabel["redcross"])
	assert.Equal(t, "spec5_1", byLabel["example"], "the lists ICANN does not publish as a file are added")
	for _, static := range [][]string{SPEC5_1, SPEC5_2, SPEC5_4, SPEC5_5} {
		for _, label := range static {
			assert.Contains(t, byLabel, label)
		}
	}
	assert.Len(t, labels, len(byLabel))
}

func TestParseSpec5Labels_Refused(t *testing.T) {
	for name, body := range map[string]string{
		"not XML":   "<html><body>Maintenance</body>",
		"no label":  `<registry id="reserved-names"><registry id="igo"><record><name>x</name></record></registry></registry>`,
		"no lists":  `<registry id="reserved-names"></registry>`,
		"truncated": reservedNamesXML[:len(reservedNamesXML)/2],
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseSpec5Labels([]byte(body))
			assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "the static lists alone never replace the published reservations")
		})
	}
}

func TestSources_RegistrarAndSpec5Fetches(t *testing.T) {
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		switch r.URL.Path {
		case "/registrar-ids.xml":
			_, _ = w.Write([]byte(registrarIDsXML))
		case "/ReservedNames.xml":
			_, _ = w.Write([]byte(reservedNamesXML))
		case "/elsewhere":
			http.Redirect(w, r, "http://other.invalid/registrar-ids.xml", http.StatusFound)
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", 2048)))
		case "/unavailable":
			http.Error(w, "<html>maintenance</html>", http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	t.Run("registrars", func(t *testing.T) {
		s := NewSources(Config{RegistrarsURL: srv.URL + "/registrar-ids.xml"}, nil)
		registrars, err := s.ListRegistrars(ctx)
		require.NoError(t, err)
		assert.Len(t, registrars, 3)
		assert.Equal(t, userAgent, seen.Get("User-Agent"))
		assert.Empty(t, seen.Get("If-Modified-Since"), "the list is fetched whole every time")
	})

	t.Run("spec 5 labels", func(t *testing.T) {
		s := NewSources(Config{Spec5URL: srv.URL + "/ReservedNames.xml"}, nil)
		labels, err := s.ListSpec5Labels(ctx)
		require.NoError(t, err)
		assert.Greater(t, len(labels), 4)
	})

	t.Run("a source turned off makes no request", func(t *testing.T) {
		seen = nil
		s := NewSources(Config{}, nil)
		_, err := s.ListRegistrars(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		_, err = s.ListSpec5Labels(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		assert.Nil(t, seen)
	})

	t.Run("an answer that is not 200 is a failed fetch, not an empty list", func(t *testing.T) {
		s := NewSources(Config{RegistrarsURL: srv.URL + "/unavailable", Spec5URL: srv.URL + "/missing"}, nil)
		_, err := s.ListRegistrars(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceFetch)
		_, err = s.ListSpec5Labels(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceFetch)
	})

	t.Run("a redirect to another host is refused", func(t *testing.T) {
		s := NewSources(Config{RegistrarsURL: srv.URL + "/elsewhere"}, nil)
		_, err := s.ListRegistrars(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceFetch)
	})

	t.Run("a body over the limit is refused", func(t *testing.T) {
		s := NewSources(Config{Spec5URL: srv.URL + "/large", MaxBytes: 1024}, nil)
		_, err := s.ListSpec5Labels(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceResponseLarge)
	})

	t.Run("a cancelled context stops the fetch", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		s := NewSources(Config{RegistrarsURL: srv.URL + "/registrar-ids.xml"}, nil)
		_, err := s.ListRegistrars(cancelled)
		assert.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.ErrorIs(t, err, context.Canceled)
	})
}
