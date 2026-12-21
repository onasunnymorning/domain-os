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
