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
