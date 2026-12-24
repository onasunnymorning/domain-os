package reference

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func lookupFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return body
}

func TestParseRegistrarRDAP_Fixtures(t *testing.T) {
	named, facts, err := ParseRegistrarRDAP(lookupFixture(t, "registrar-lookup-registry-rdap.json"), "gandi.net")
	require.NoError(t, err)
	assert.Equal(t, 81, named)
	assert.Equal(t, entities.RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net", AbusePhone: "+33.170377661"}, *facts)

	// The registrar's own service: the same registrar, another abuse
	// address, and a registrant whose values must not be read.
	named, facts, err = ParseRegistrarRDAP(lookupFixture(t, "registrar-lookup-registrar-rdap.json"), "GANDI.NET")
	require.NoError(t, err)
	assert.Equal(t, 81, named)
	assert.Equal(t, entities.RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@gandi.net", AbusePhone: "+33.170377661"}, *facts)
}

func TestParseRegistrarRDAP_Shapes(t *testing.T) {
	t.Run("no IANA ID", func(t *testing.T) {
		named, facts, err := ParseRegistrarRDAP([]byte(`{"objectClassName":"domain","ldhName":"example.net","entities":[
			{"roles":["registrar"],"publicIds":[{"type":"Other","identifier":"81"},{"type":"IANA Registrar ID","identifier":"n/a"}],
			 "vcardArray":["vcard",[["org",{},"text","Example Registrar"]]]}]}`), "example.net")
		require.NoError(t, err)
		assert.Zero(t, named)
		assert.Equal(t, "Example Registrar", facts.Name)
		assert.Empty(t, facts.AbuseEmail)
	})
	t.Run("no registrar", func(t *testing.T) {
		_, _, err := ParseRegistrarRDAP([]byte(`{"objectClassName":"domain","ldhName":"example.net","entities":[{"roles":["registrant"]}]}`), "example.net")
		assert.ErrorIs(t, err, entities.ErrReferenceNotFound)
	})
	t.Run("not the record asked for", func(t *testing.T) {
		for _, body := range []string{`{"objectClassName":"domain","ldhName":"other.net"}`, `{"objectClassName":"entity","ldhName":"example.net"}`, `<html>`, ``} {
			_, _, err := ParseRegistrarRDAP([]byte(body), "example.net")
			assert.ErrorIs(t, err, entities.ErrReferenceMalformed, body)
		}
	})
}

func TestParseRegistrarWHOIS_Fixture(t *testing.T) {
	facts, err := ParseRegistrarWHOIS(lookupFixture(t, "registrar-lookup-whois.txt"), "GANDI SAS")
	require.NoError(t, err)
	assert.Equal(t, entities.RegistrarLookupFacts{
		Name: "Gandi SAS", Street: []string{"Gandi SAS 63-65 boulevard Massena"}, City: "Paris", StateProvince: "France", PostalCode: "F-75013",
		CountryCode: "FR", Phone: "+3.3170377880", Fax: "+3.3143731851", Email: "reg.verisign-admin@gandi.net", URL: "www.gandi.net", WhoisServer: "whois.gandi.net",
	}, *facts, "the registrar's own block, as published, and none of its contacts")
}

func TestParseRegistrarWHOIS_Refusals(t *testing.T) {
	for name, body := range map[string]string{
		"no match":     "No match for registrar \"NOBODY\".\r\n>>> Last update of whois database: 2026-12-24T12:46:54Z <<<\r\n\r\nNOTICE: Registrar: not a record\r\n",
		"two":          "   Registrar: Gandi SAS\n   City: Paris\n   Registrar: Gandi SAS\n   City: Lyon\n",
		"another name": "   Registrar: Gandi Incorporated\n   City: Paris\n",
	} {
		_, err := ParseRegistrarWHOIS([]byte(body), "Gandi SAS")
		assert.ErrorIs(t, err, entities.ErrReferenceNotFound, name)
	}
	_, err := ParseRegistrarWHOIS([]byte(" \r\n"), "Gandi SAS")
	assert.ErrorIs(t, err, entities.ErrReferenceMalformed)
}

// rdapTestClient reaches an httptest TLS server under the name its
// certificate is for, whatever host a request names.
func rdapTestClient(server *httptest.Server) *http.Client {
	client := server.Client()
	transport := client.Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	return &http.Client{Transport: transport, CheckRedirect: sameOrigin, Timeout: 5 * time.Second}
}

func TestRegistrarLookups_FetchRegistrarFromRDAP(t *testing.T) {
	var got *http.Request
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		switch r.URL.Path {
		case "/net/v1/domain/gandi.net":
			w.Header().Set("Content-Type", "application/rdap+json")
			_, _ = w.Write(lookupFixture(t, "registrar-lookup-registry-rdap.json"))
		case "/net/v1/domain/big.net":
			_, _ = io.WriteString(w, strings.Repeat(" ", int(registrarRDAPMaxBytes)+1))
		case "/net/v1/domain/away.net":
			http.Redirect(w, r, "https://elsewhere.example.org/domain/away.net", http.StatusFound)
		case "/net/v1/domain/broken.net":
			w.WriteHeader(http.StatusBadGateway)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	lookups := NewRegistrarLookups(RegistrarLookupConfig{RDAP: true}, rdapTestClient(server))
	lookups.now = func() time.Time { return registrarsNow }
	ctx := context.Background()

	answer, err := lookups.FetchRegistrarFromRDAP(ctx, "https://example.com/net/v1/", "gandi.net")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/net/v1/domain/gandi.net", answer.Asked)
	assert.Equal(t, registrarsNow, answer.FetchedAt)
	assert.Equal(t, 81, answer.NamedGurID)
	assert.Equal(t, "abuse@support.gandi.net", answer.Facts.AbuseEmail)
	assert.Equal(t, "application/rdap+json", got.Header.Get("Accept"))
	assert.Equal(t, userAgent, got.Header.Get("User-Agent"))

	_, err = lookups.FetchRegistrarFromRDAP(ctx, "https://example.com/net/v1/", "missing.net")
	assert.ErrorIs(t, err, entities.ErrReferenceNotFound)
	_, err = lookups.FetchRegistrarFromRDAP(ctx, "https://example.com/net/v1/", "big.net")
	assert.ErrorIs(t, err, ErrTooLarge)
	_, err = lookups.FetchRegistrarFromRDAP(ctx, "https://example.com/net/v1/", "broken.net")
	assert.ErrorIs(t, err, ErrFetch)
	_, err = lookups.FetchRegistrarFromRDAP(ctx, "https://example.com/net/v1/", "away.net")
	assert.ErrorIs(t, err, ErrFetch, "a redirect to another host is not followed")

	got = nil
	for _, base := range []string{"http://example.com/", "https://127.0.0.1/", "https://rdap.internal/", "https://example.com:8443/"} {
		_, err = lookups.FetchRegistrarFromRDAP(ctx, base, "gandi.net")
		assert.ErrorIs(t, err, entities.ErrRegistrarLookupAddress, base)
	}
	assert.Nil(t, got, "an address that is refused is not asked")

	off := NewRegistrarLookups(RegistrarLookupConfig{}, rdapTestClient(server))
	_, err = off.FetchRegistrarFromRDAP(ctx, "https://example.com/net/v1/", "gandi.net")
	assert.ErrorIs(t, err, ErrDisabled)
	assert.False(t, off.Enabled(entities.RegistrarLookupRegistryRDAP))
	assert.False(t, off.Enabled(entities.RegistrarLookupRegistryWHOIS))
	assert.True(t, lookups.Enabled(entities.RegistrarLookupRegistrarRDAP))
	assert.False(t, lookups.Enabled("website"))
}

func TestPublicAddressOnly(t *testing.T) {
	for _, address := range []string{"192.0.43.8:443", "[2001:500:88:200::8]:443"} {
		assert.NoError(t, publicAddressOnly("tcp", address, nil), address)
	}
	for _, address := range []string{
		"127.0.0.1:443", "10.0.0.5:443", "172.16.1.1:443", "192.168.1.1:443", "169.254.169.254:80", "100.64.0.1:443", "192.0.0.8:443",
		"0.0.0.0:443", "[::1]:443", "[fe80::1]:443", "[fd00::1]:443", "224.0.0.1:443", "example.com:443", "nonsense",
		"198.18.0.1:443", "[64:ff9b::a00:5]:443", "[64:ff9b:1::a00:5]:443", "[2002:a00:5::1]:443", "[2001:0:a00:5::1]:443", "[::ffff:10.0.0.5]:443",
	} {
		assert.ErrorIs(t, publicAddressOnly("tcp", address, nil), entities.ErrRegistrarLookupAddress, address)
	}
}

// whoisServer answers every connection with body after reading one line,
// and reports the lines it was sent.
func whoisServer(t *testing.T, body []byte) (address string, queries chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	queries = make(chan string, 4)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 512)
			n, _ := conn.Read(buf)
			queries <- string(buf[:n])
			_, _ = conn.Write(body)
			_ = conn.Close()
		}
	}()
	return listener.Addr().String(), queries
}

func TestRegistrarLookups_FetchRegistrarFromWHOIS(t *testing.T) {
	ctx := context.Background()
	address, queries := whoisServer(t, lookupFixture(t, "registrar-lookup-whois.txt"))
	lookups := NewRegistrarLookups(RegistrarLookupConfig{WHOISServer: address, Timeout: 5 * time.Second}, nil)
	lookups.now = func() time.Time { return registrarsNow }
	assert.True(t, lookups.Enabled(entities.RegistrarLookupRegistryWHOIS))

	answer, err := lookups.FetchRegistrarFromWHOIS(ctx, "Gandi SAS")
	require.NoError(t, err)
	assert.Equal(t, "registrar Gandi SAS\r\n", <-queries)
	assert.Equal(t, address, answer.Asked)
	assert.Equal(t, registrarsNow, answer.FetchedAt)
	assert.Zero(t, answer.NamedGurID)
	assert.Equal(t, "Paris", answer.Facts.City)

	_, err = lookups.FetchRegistrarFromWHOIS(ctx, "Somebody Else Ltd")
	assert.ErrorIs(t, err, entities.ErrReferenceNotFound)
	<-queries
	_, err = lookups.FetchRegistrarFromWHOIS(ctx, "Gandi\x00SAS")
	assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)

	big, _ := whoisServer(t, []byte(strings.Repeat("x", registrarWHOISMaxBytes+1)))
	_, err = NewRegistrarLookups(RegistrarLookupConfig{WHOISServer: big}, nil).FetchRegistrarFromWHOIS(ctx, "Gandi SAS")
	assert.ErrorIs(t, err, ErrTooLarge)

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	gone := closed.Addr().String()
	require.NoError(t, closed.Close())
	_, err = NewRegistrarLookups(RegistrarLookupConfig{WHOISServer: gone, Timeout: 2 * time.Second}, nil).FetchRegistrarFromWHOIS(ctx, "Gandi SAS")
	assert.ErrorIs(t, err, ErrFetch)

	_, err = NewRegistrarLookups(RegistrarLookupConfig{RDAP: true}, nil).FetchRegistrarFromWHOIS(ctx, "Gandi SAS")
	assert.ErrorIs(t, err, ErrDisabled)
}

// TestRegistrarLookups_Live asks the real services about one registrar,
// with the real client. It makes three outbound requests, so it runs only
// when REGISTRAR_LOOKUP_LIVE names what to ask, as "IANA ID|name|domain|registry
// RDAP base|registrar RDAP base".
func TestRegistrarLookups_Live(t *testing.T) {
	parts := strings.Split(os.Getenv("REGISTRAR_LOOKUP_LIVE"), "|")
	if len(parts) != 5 {
		t.Skip("REGISTRAR_LOOKUP_LIVE is not set")
	}
	ctx := context.Background()
	lookups := NewRegistrarLookups(RegistrarLookupConfig{RDAP: true, WHOISServer: "whois.verisign-grs.com:43"}, nil)
	for _, base := range parts[3:] {
		answer, err := lookups.FetchRegistrarFromRDAP(ctx, base, parts[2])
		require.NoError(t, err, base)
		assert.Equal(t, parts[0], strconv.Itoa(answer.NamedGurID), base)
		assert.Contains(t, answer.Facts.AbuseEmail, "@", base)
		time.Sleep(time.Second)
	}
	answer, err := lookups.FetchRegistrarFromWHOIS(ctx, parts[1])
	require.NoError(t, err)
	assert.NotEmpty(t, answer.Facts.City)
	assert.NotEmpty(t, answer.Facts.CountryCode)
}
