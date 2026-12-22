package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReferenceRefreshInterval(t *testing.T) {
	d, err := parseReferenceRefreshInterval("")
	require.NoError(t, err)
	assert.Equal(t, DefaultReferenceRefreshInterval, d)
	d, err = parseReferenceRefreshInterval(" 12h ")
	require.NoError(t, err)
	assert.Equal(t, 12*time.Hour, d)
	d, err = parseReferenceRefreshInterval("1h")
	assert.Error(t, err, "below the minimum is reported")
	assert.Equal(t, MinReferenceRefreshInterval, d)
	d, err = parseReferenceRefreshInterval("daily")
	assert.Error(t, err)
	assert.Equal(t, DefaultReferenceRefreshInterval, d)
	d, err = parseReferenceRefreshInterval("-1h")
	assert.Error(t, err)
	assert.Equal(t, DefaultReferenceRefreshInterval, d)
}

func TestLoadReference(t *testing.T) {
	t.Setenv("ICANN_GTLDS_URL", "")
	t.Setenv("REFERENCE_REFRESH_INTERVAL", "")
	cfg, err := LoadReference()
	require.NoError(t, err)
	assert.Equal(t, DefaultICANNGTLDsURL, cfg.GTLDsURL)
	assert.Equal(t, DefaultReferenceRefreshInterval, cfg.RefreshInterval)

	t.Setenv("ICANN_GTLDS_URL", " https://mirror.example/gtlds.json ")
	t.Setenv("REFERENCE_REFRESH_INTERVAL", "48h")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Equal(t, "https://mirror.example/gtlds.json", cfg.GTLDsURL)
	assert.Equal(t, 48*time.Hour, cfg.RefreshInterval)

	t.Setenv("ICANN_GTLDS_URL", "OFF")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Empty(t, cfg.GTLDsURL, "off disables the source")
}

func TestParseReferenceRDAPInterval(t *testing.T) {
	d, off, err := parseReferenceRDAPInterval("")
	require.NoError(t, err)
	assert.False(t, off)
	assert.Equal(t, 7*24*time.Hour, d, "weekly by default")

	d, off, err = parseReferenceRDAPInterval(" 72h ")
	require.NoError(t, err)
	assert.False(t, off)
	assert.Equal(t, 72*time.Hour, d)

	_, off, err = parseReferenceRDAPInterval("OFF")
	require.NoError(t, err)
	assert.True(t, off, "off disables the walk")

	d, off, err = parseReferenceRDAPInterval("1h")
	assert.Error(t, err, "below the minimum is reported")
	assert.False(t, off)
	assert.Equal(t, MinReferenceRDAPInterval, d)

	d, _, err = parseReferenceRDAPInterval("weekly")
	assert.Error(t, err)
	assert.Equal(t, DefaultReferenceRDAPInterval, d)
}

func TestLoadReference_IANA(t *testing.T) {
	for _, name := range []string{"ICANN_GTLDS_URL", "IANA_TLDS_URL", "IANA_RDAP_BOOTSTRAP_URL", "IANA_RDAP_URL", "IANA_RDAP_INTERVAL", "REFERENCE_REFRESH_INTERVAL"} {
		t.Setenv(name, "")
	}
	cfg, err := LoadReference()
	require.NoError(t, err)
	assert.Equal(t, DefaultIANATLDsURL, cfg.RootTLDsURL)
	assert.Equal(t, DefaultIANARDAPBootstrapURL, cfg.RDAPBootstrapURL)
	assert.Equal(t, DefaultIANARDAPURL, cfg.RootRDAPURL)
	assert.Equal(t, DefaultReferenceRDAPInterval, cfg.RootRDAPInterval)

	t.Setenv("IANA_TLDS_URL", "off")
	t.Setenv("IANA_RDAP_BOOTSTRAP_URL", "Off")
	t.Setenv("IANA_RDAP_URL", "https://rdap.mirror.example")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Empty(t, cfg.RootTLDsURL, "each source is turned off on its own")
	assert.Empty(t, cfg.RDAPBootstrapURL)
	assert.Equal(t, "https://rdap.mirror.example", cfg.RootRDAPURL)
	assert.Equal(t, DefaultICANNGTLDsURL, cfg.GTLDsURL)

	t.Setenv("IANA_RDAP_INTERVAL", "off")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Empty(t, cfg.RootRDAPURL, "the interval set to off turns the walk off, whatever the URL")

	t.Setenv("IANA_RDAP_INTERVAL", "2h")
	t.Setenv("REFERENCE_REFRESH_INTERVAL", "1h")
	cfg, err = LoadReference()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "IANA_RDAP_INTERVAL")
	assert.Contains(t, err.Error(), "REFERENCE_REFRESH_INTERVAL", "both intervals are reported")
	assert.Equal(t, MinReferenceRDAPInterval, cfg.RootRDAPInterval)
	assert.Equal(t, "https://rdap.mirror.example", cfg.RootRDAPURL)
}

func TestLoadReference_RegistrarsAndSpec5(t *testing.T) {
	t.Setenv("IANA_REGISTRARS_URL", "")
	t.Setenv("ICANN_SPEC5_URL", "")
	cfg, _ := LoadReference()
	assert.Equal(t, DefaultIANARegistrarsURL, cfg.IANARegistrarsURL)
	assert.Equal(t, DefaultICANNSpec5URL, cfg.ICANNSpec5URL)

	t.Setenv("IANA_REGISTRARS_URL", " https://mirror.example/registrar-ids.xml ")
	t.Setenv("ICANN_SPEC5_URL", "off")
	cfg, _ = LoadReference()
	assert.Equal(t, "https://mirror.example/registrar-ids.xml", cfg.IANARegistrarsURL)
	assert.Empty(t, cfg.ICANNSpec5URL, "each source is turned off on its own")
}

func TestLoadReference_PublicSuffixList(t *testing.T) {
	t.Setenv("PUBLIC_SUFFIX_LIST_URL", "")
	cfg, err := LoadReference()
	require.NoError(t, err)
	assert.Equal(t, "https://publicsuffix.org/list/public_suffix_list.dat", cfg.PublicSuffixListURL, "the one address its maintainers ask it be pulled from")

	t.Setenv("PUBLIC_SUFFIX_LIST_URL", "OFF")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Empty(t, cfg.PublicSuffixListURL, "off disables the source")
	assert.Equal(t, DefaultICANNGTLDsURL, cfg.GTLDsURL, "and only that one")

	t.Setenv("PUBLIC_SUFFIX_LIST_URL", "https://mirror.example/psl.dat")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Equal(t, "https://mirror.example/psl.dat", cfg.PublicSuffixListURL)
}

func TestLoadReference_RegistryReports(t *testing.T) {
	for _, name := range []string{"ICANN_REGISTRY_REPORTS_URL", "ICANN_REGISTRY_REPORTS_CONTACT", "ICANN_REGISTRY_REPORTS_SPACING", "ICANN_REGISTRY_REPORTS_INTERVAL"} {
		t.Setenv(name, "")
	}
	cfg, err := LoadReference()
	require.NoError(t, err)
	assert.Equal(t, DefaultICANNRegistryReportsURL, cfg.RegistryReportsURL)
	assert.Empty(t, cfg.RegistryReportsContact, "no contact is sent unless the installation sets one")
	assert.Equal(t, 10*time.Second, cfg.RegistryReportsSpacing)
	assert.Equal(t, 7*24*time.Hour, cfg.RegistryReportsInterval)

	t.Setenv("ICANN_REGISTRY_REPORTS_URL", "off")
	t.Setenv("ICANN_REGISTRY_REPORTS_CONTACT", " mailto:ops@registry.example ")
	t.Setenv("ICANN_REGISTRY_REPORTS_SPACING", "30s")
	t.Setenv("ICANN_REGISTRY_REPORTS_INTERVAL", "24h")
	cfg, err = LoadReference()
	require.NoError(t, err)
	assert.Empty(t, cfg.RegistryReportsURL, "off disables the source")
	assert.Equal(t, "mailto:ops@registry.example", cfg.RegistryReportsContact)
	assert.Equal(t, 30*time.Second, cfg.RegistryReportsSpacing)
	assert.Equal(t, 24*time.Hour, cfg.RegistryReportsInterval)
}

func TestParseRegistryReportsSpacing(t *testing.T) {
	// The spacing is raised and never lowered: ICANN's robots.txt asks for
	// ten seconds, and no setting gets a request out sooner.
	for raw, want := range map[string]time.Duration{"1s": 10 * time.Second, "9999ms": 10 * time.Second, "0": 10 * time.Second, "-1m": 10 * time.Second, "soon": 10 * time.Second, "1h": 5 * time.Minute} {
		d, err := parseRegistryReportsSpacing(raw)
		assert.Error(t, err, raw)
		assert.Equal(t, want, d, raw)
	}
	for raw, want := range map[string]time.Duration{"": 10 * time.Second, "10s": 10 * time.Second, "5m": 5 * time.Minute} {
		d, err := parseRegistryReportsSpacing(raw)
		assert.NoError(t, err, raw)
		assert.Equal(t, want, d, raw)
	}
}

func TestParseRegistryReportsInterval(t *testing.T) {
	d, err := parseRegistryReportsInterval("1h")
	assert.Error(t, err)
	assert.Equal(t, MinRegistryReportsInterval, d)
	d, err = parseRegistryReportsInterval("weekly")
	assert.Error(t, err)
	assert.Equal(t, DefaultRegistryReportsInterval, d)
	d, err = parseRegistryReportsInterval("720h")
	assert.NoError(t, err)
	assert.Equal(t, 720*time.Hour, d)
}

func TestParseRegistryReportsContact(t *testing.T) {
	for _, raw := range []string{"ops team", "(ops)", "ops\r\nX-Injected: 1", "öps@registry.example", `ops\`, string(make([]byte, 201))} {
		contact, err := parseRegistryReportsContact(raw)
		assert.Error(t, err, "%q", raw)
		assert.Empty(t, contact, "%q", raw)
	}
	contact, err := parseRegistryReportsContact("https://registry.example/about-our-bot")
	assert.NoError(t, err)
	assert.Equal(t, "https://registry.example/about-our-bot", contact)
}
