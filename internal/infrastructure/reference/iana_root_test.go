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

var rootNow = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return body
}

func TestParseRootTLDList_Fixture(t *testing.T) {
	list, err := ParseRootTLDList(testdata(t, "tlds-alpha-by-domain.txt"), "https://data.iana.org/TLD/tlds-alpha-by-domain.txt", rootNow)
	require.NoError(t, err)

	assert.Len(t, list.TLDs, 14)
	assert.Zero(t, list.Rejected)
	assert.Equal(t, time.Date(2026, 12, 20, 7, 7, 2, 0, time.UTC), list.GeneratedAt, "the version line's Last Updated")
	assert.Equal(t, rootNow, list.FetchedAt)
	status := list.Status()
	assert.Equal(t, entities.ReferenceSourceIANATLDs, status.Source)
	assert.Equal(t, 14, status.Entries)

	names := map[string]entities.RootTLD{}
	for _, tld := range list.TLDs {
		names[tld.Name] = tld
	}
	assert.Contains(t, names, "be", "lower-case A-labels")
	assert.Contains(t, names, "amsterdam")
	assert.Equal(t, "рф", names["xn--p1ai"].ULabel, "an IDN gets its U-label")
	assert.Empty(t, names["be"].ULabel)
	assert.Equal(t, "amsterdam", list.TLDs[0].Name, "sorted by name")
}

func TestParseRootTLDList_Refusals(t *testing.T) {
	const header = "# Version 2026121901, Last Updated Sun Dec 20 07:07:02 2026 UTC\n"
	parse := func(body string) (*entities.RootTLDList, error) {
		return ParseRootTLDList([]byte(body), "https://data.iana.org/x", rootNow)
	}

	_, err := parse("COM\nNET\n")
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "no version line, no generation time")

	_, err = parse("# Version 1, Last Updated some day\nCOM\n")
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed)

	_, err = parse(header)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "an empty list would empty the table")

	_, err = parse(header + "COM\ncom\n")
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "listed twice")

	_, err = parse("<html>\n<head><title>502 Bad Gateway</title></head>\n<body>\n# Last Updated Sun Dec 20 07:07:02 2026 UTC\n</body>\n</html>\n")
	assert.Error(t, err, "an error page is not a list of TLDs")

	list, err := parse(header + "COM\nNET\n\nnot a tld\nBE\n")
	require.NoError(t, err)
	assert.Len(t, list.TLDs, 3)
	assert.Equal(t, 1, list.Rejected, "a line that is not a TLD is left out and counted")

	list, err = parse("# Version 2026120100, Last Updated Tue Dec  1 07:07:01 2026 UTC\nCOM\n")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 1, 7, 7, 1, 0, time.UTC), list.GeneratedAt, "a day padded with a space")
}

func TestParseRDAPBootstrap_Fixture(t *testing.T) {
	b, err := ParseRDAPBootstrap(testdata(t, "rdap-dns.json"), "https://data.iana.org/rdap/dns.json", rootNow)
	require.NoError(t, err)

	assert.Len(t, b.Services, 51, "one entry per TLD, however many share a service")
	assert.Zero(t, b.Rejected)
	assert.Equal(t, time.Date(2026, 12, 2, 20, 0, 3, 0, time.UTC), b.GeneratedAt, "publication")
	assert.Equal(t, entities.ReferenceSourceIANARDAPBootstrap, b.Status().Source)

	urls := map[string]string{}
	for _, svc := range b.Services {
		urls[svc.Name] = svc.BaseURL
	}
	assert.Equal(t, "https://rdap.nic.amsterdam/", urls["amsterdam"])
	assert.Equal(t, "https://rdap.verisign.com/com/v1/", urls["com"])
	assert.Equal(t, "http://rdap.cctld.kg/", urls["kg"], "a base URL that is still http is kept as published")
	assert.Equal(t, urls["google"], urls["youtube"], "TLDs of one service share its URL")
	assert.NotContains(t, urls, "be", "many ccTLDs have no RDAP service")
}

func TestParseRDAPBootstrap_Refusals(t *testing.T) {
	parse := func(body string) (*entities.RDAPBootstrap, error) {
		return ParseRDAPBootstrap([]byte(body), "https://data.iana.org/rdap/dns.json", rootNow)
	}
	_, err := parse(`not json`)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed)
	_, err = parse(`{"version":"2.0","publication":"2026-12-02T20:00:03Z","services":[[["com"],["https://rdap.example/"]]]}`)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "another version")
	_, err = parse(`{"version":"1.0","services":[[["com"],["https://rdap.example/"]]]}`)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "no publication time")
	_, err = parse(`{"version":"1.0","publication":"2026-12-02T20:00:03Z","services":[]}`)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "an empty file would clear every URL")

	b, err := parse(`{"version":"1.0","publication":"2026-12-02T20:00:03Z","services":[
		[["com"],["http://rdap.example/com/","https://rdap.example/com/"]],
		[["net"],["https://rdap.example/net/"]],
		[["org"],["ftp://rdap.example/org/"]],
		[["only-names"]]
	]}`)
	require.NoError(t, err)
	require.Len(t, b.Services, 2)
	assert.Equal(t, "https://rdap.example/com/", b.Services[0].BaseURL, "https is preferred")
	assert.Equal(t, 2, b.Rejected, "a service with no usable URL and one that is not a pair")
}

func TestParseRootTLDRecord_Fixtures(t *testing.T) {
	t.Run("a gTLD whose contacts are its back-end provider's", func(t *testing.T) {
		r, err := ParseRootTLDRecord(testdata(t, "rdap-domain-amsterdam.json"), "amsterdam", rootNow)
		require.NoError(t, err)
		assert.Equal(t, "amsterdam", r.Name)
		assert.Equal(t, "Gemeente Amsterdam", r.Manager)
		require.NotNil(t, r.Administrative)
		assert.Equal(t, entities.RootTLDContact{Name: "Managing Director", Organisation: "SIDN (Stichting Internet Domeinregistratie Nederland)", Email: "admin@sidn.nl", Phone: "+31 26 3525500"}, *r.Administrative,
			"the contact's organisation is not the manager: it has to be shown with the suggestion")
		require.NotNil(t, r.Technical)
		assert.Equal(t, "tech@sidn.nl", r.Technical.Email)
		assert.Equal(t, []string{"ns1.dns.amsterdam", "ns3.dns.amsterdam", "ns4.dns.amsterdam"}, r.Nameservers)
		assert.Equal(t, []entities.RootDSRecord{{KeyTag: 29930, Algorithm: 13, DigestType: 2, Digest: "66E790789A927FE0510DFFBC2309654D9CC1B4D32FB3797B6EA6F31CAD59D7F3"}}, r.DSRecords)
		require.NotNil(t, r.RegisteredOn)
		assert.Equal(t, "2014-11-20", r.RegisteredOn.Format("2006-01-02"))
		assert.Equal(t, "http://www.nic.amsterdam", r.RegistryURL, "the registry's site, not the RDAP server link")
		assert.Equal(t, rootNow, r.FetchedAt)
	})

	t.Run("a ccTLD", func(t *testing.T) {
		r, err := ParseRootTLDRecord(testdata(t, "rdap-domain-be.json"), "be", rootNow)
		require.NoError(t, err)
		assert.Equal(t, "DNS Belgium vzw/asbl", r.Manager)
		require.NotNil(t, r.Administrative)
		assert.Equal(t, "+32 16 28 49 70", r.Administrative.Phone, "the voice number, not the fax")
		assert.Equal(t, "https://www.dnsbelgium.be", r.RegistryURL)
		assert.Equal(t, "1988-08-05", r.RegisteredOn.Format("2006-01-02"))
	})

	t.Run("an IDN ccTLD", func(t *testing.T) {
		r, err := ParseRootTLDRecord(testdata(t, "rdap-domain-xn--p1ai.json"), "xn--p1ai", rootNow)
		require.NoError(t, err)
		assert.Equal(t, "Coordination Center for TLD RU", r.Manager)
		require.NotNil(t, r.Technical)
		assert.Equal(t, "Technical Center of Internet", r.Technical.Name)
		assert.Empty(t, r.Technical.Organisation, "a contact IANA gives no organisation has none")
		assert.Len(t, r.DSRecords, 1)
	})
}

func TestParseRootTLDRecord_Refusals(t *testing.T) {
	_, err := ParseRootTLDRecord([]byte(`<html>`), "be", rootNow)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed)
	_, err = ParseRootTLDRecord(testdata(t, "rdap-domain-be.json"), "nl", rootNow)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed, "a record for another name than the one asked for")
	_, err = ParseRootTLDRecord([]byte(`{"objectClassName":"entity","ldhName":"be"}`), "be", rootNow)
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed)
	_, err = ParseRootTLDRecord([]byte(`{"objectClassName":"domain","ldhName":"be","secureDNS":{"dsData":[{"keyTag":1,"algorithm":13,"digestType":2,"digest":"not hex"}]}}`), "be", rootNow)
	assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)

	r, err := ParseRootTLDRecord([]byte(`{"objectClassName":"domain","ldhName":"BE.","entities":[{"roles":["administrative"],"vcardArray":"odd"},{"roles":["technical"],"vcardArray":["vcard",[["fn"],["email",{},"text","not an address"],["org",{},"text",["Org","Unit"]]]]}]}`), "be", rootNow)
	require.NoError(t, err, "a bare record, and vCards that are not in shape, still parse")
	assert.Empty(t, r.Manager)
	assert.Nil(t, r.Administrative)
	require.NotNil(t, r.Technical)
	assert.Equal(t, entities.RootTLDContact{Organisation: "Org"}, *r.Technical, "a structured org gives its first part; what is not an address is left out")
	assert.Empty(t, r.Nameservers)
}

func TestSources_FetchIANA(t *testing.T) {
	list, bootstrap, be := testdata(t, "tlds-alpha-by-domain.txt"), testdata(t, "rdap-dns.json"), testdata(t, "rdap-domain-be.json")
	generated := time.Date(2026, 12, 20, 7, 7, 2, 0, time.UTC)
	var seen http.Header
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/TLD/tlds-alpha-by-domain.txt":
			if since := r.Header.Get("If-Modified-Since"); since != "" {
				if at, err := http.ParseTime(since); err == nil && !generated.After(at) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
			_, _ = w.Write(list)
		case "/rdap/dns.json":
			_, _ = w.Write(bootstrap)
		case "/domain/be":
			w.Header().Set("Content-Type", "application/rdap+json")
			_, _ = w.Write(be)
		case "/domain/big":
			_, _ = w.Write([]byte(strings.Repeat(" ", int(rootRDAPMaxBytes)+1)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	s := NewSources(Config{RootTLDsURL: srv.URL + "/TLD/tlds-alpha-by-domain.txt", RDAPBootstrapURL: srv.URL + "/rdap/dns.json", RootRDAPURL: srv.URL + "/"}, nil)

	t.Run("each source is enabled by its own URL", func(t *testing.T) {
		assert.True(t, s.Enabled(entities.ReferenceSourceIANATLDs))
		assert.True(t, s.Enabled(entities.ReferenceSourceIANARDAPBootstrap))
		assert.True(t, s.Enabled(entities.ReferenceSourceIANARDAP))
		assert.False(t, s.Enabled(entities.ReferenceSourceICANNGTLDs))
		off := NewSources(Config{}, nil)
		for _, source := range entities.ReferenceSources() {
			assert.False(t, off.Enabled(source))
		}
		_, err := off.FetchRootTLDList(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		_, err = off.FetchRDAPBootstrap(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		_, err = off.FetchRootTLDRecord(ctx, "be")
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		assert.Empty(t, off.RootRDAPSource())
	})

	t.Run("the root list, conditionally", func(t *testing.T) {
		got, err := s.FetchRootTLDList(ctx, nil)
		require.NoError(t, err)
		assert.Len(t, got.TLDs, 14)
		assert.Equal(t, userAgent, seen.Get("User-Agent"))
		_, err = s.FetchRootTLDList(ctx, &entities.ReferenceSetStatus{GeneratedAt: got.GeneratedAt})
		assert.ErrorIs(t, err, entities.ErrReferenceNotModified)
	})

	t.Run("the bootstrap file", func(t *testing.T) {
		got, err := s.FetchRDAPBootstrap(ctx, nil)
		require.NoError(t, err)
		assert.Len(t, got.Services, 51)
	})

	t.Run("one TLD's record is one request to /domain/<tld>", func(t *testing.T) {
		paths = nil
		r, err := s.FetchRootTLDRecord(ctx, "BE")
		require.NoError(t, err)
		assert.Equal(t, "DNS Belgium vzw/asbl", r.Manager)
		assert.Equal(t, []string{"/domain/be"}, paths)
		assert.Equal(t, "application/rdap+json", seen.Get("Accept"))
		assert.Empty(t, seen.Get("If-Modified-Since"))
		assert.Equal(t, srv.URL+"/", s.RootRDAPSource())
	})

	t.Run("a TLD the service does not know", func(t *testing.T) {
		_, err := s.FetchRootTLDRecord(ctx, "zz")
		assert.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.ErrorIs(t, err, entities.ErrReferenceNotFound, "an answer, as opposed to no answer")
	})

	t.Run("a base URL with a path and a query keeps both", func(t *testing.T) {
		var asked string
		mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = r.URL.RequestURI()
			_, _ = w.Write(be)
		}))
		defer mirror.Close()
		m := NewSources(Config{RootRDAPURL: mirror.URL + "/rdap/?key=abc"}, nil)
		_, err := m.FetchRootTLDRecord(ctx, "be")
		require.NoError(t, err)
		assert.Equal(t, "/rdap/domain/be?key=abc", asked)
		assert.Equal(t, mirror.URL+"/rdap/", m.RootRDAPSource(), "the key is not shown")
	})

	t.Run("not a TLD is not asked for", func(t *testing.T) {
		paths = nil
		_, err := s.FetchRootTLDRecord(ctx, "../admin")
		assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		assert.Empty(t, paths)
	})

	t.Run("a record larger than a record can be", func(t *testing.T) {
		_, err := s.FetchRootTLDRecord(ctx, "big")
		assert.ErrorIs(t, err, entities.ErrReferenceResponseLarge)
	})
}
