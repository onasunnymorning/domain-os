package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// exploreEnv clears every variable LoadExplore reads, so a test sees only
// what it sets.
func exploreEnv(t *testing.T, set map[string]string) {
	t.Helper()
	for _, name := range []string{
		"EXPLORE_PORT", "EXPLORE_OPS_PORT", "EXPLORE_PROXY_PROTOCOL", "EXPLORE_PROXY_TRUSTED_CIDRS",
		"EXPLORE_READ_TIMEOUT", "EXPLORE_WRITE_TIMEOUT", "EXPLORE_IDLE_TIMEOUT", "EXPLORE_DRAIN_TIMEOUT",
		"EXPLORE_RATE_PER_ADDRESS", "EXPLORE_BURST_PER_ADDRESS", "EXPLORE_RATE_PER_AGGREGATE", "EXPLORE_BURST_PER_AGGREGATE",
		"EXPLORE_CACHE_MAX_AGE", "EXPLORE_ALLOWED_ORIGINS", "EXPLORE_DB_MAX_OPEN_CONNS",
		"LOG_LEVEL", "REDIS_HOST", "REDIS_PORT", "REDIS_PASSWORD",
		"DB_USER", "DB_PASS", "DB_HOST", "DB_PORT", "DB_NAME", "DB_SSLMODE",
	} {
		t.Setenv(name, set[name])
	}
}

func TestLoadExploreDefaults(t *testing.T) {
	exploreEnv(t, nil)
	cfg, err := LoadExplore()
	require.NoError(t, err)
	assert.Equal(t, DefaultExplorePort, cfg.Port)
	assert.Equal(t, DefaultExploreOpsPort, cfg.OpsPort)
	assert.False(t, cfg.Proxy.Enabled)
	assert.Equal(t, ExploreRate{PerSecond: 5, Burst: 30}, cfg.Rates.PerAddress)
	assert.Equal(t, ExploreRate{PerSecond: 20, Burst: 120}, cfg.Rates.PerAggregate)
	assert.Equal(t, 5*time.Minute, cfg.CacheMaxAge)
	assert.Empty(t, cfg.AllowedOrigins, "no origin is allowed until one is named")
	assert.Equal(t, 10, cfg.DB.MaxOpenConns)
}

func TestLoadExploreReadsItsEnvironment(t *testing.T) {
	exploreEnv(t, map[string]string{
		"EXPLORE_PORT": "18090", "EXPLORE_OPS_PORT": "19702",
		"EXPLORE_PROXY_PROTOCOL": "true", "EXPLORE_PROXY_TRUSTED_CIDRS": "10.0.0.0/8",
		"EXPLORE_WRITE_TIMEOUT":    "4s",
		"EXPLORE_RATE_PER_ADDRESS": "2", "EXPLORE_BURST_PER_ADDRESS": "4",
		"EXPLORE_RATE_PER_AGGREGATE": "8", "EXPLORE_BURST_PER_AGGREGATE": "16",
		"EXPLORE_CACHE_MAX_AGE":     "1m",
		"EXPLORE_ALLOWED_ORIGINS":   "https://explore.example, http://localhost:3000",
		"EXPLORE_DB_MAX_OPEN_CONNS": "3",
		"DB_USER":                   "explore_ro", "DB_HOST": "replica.internal", "REDIS_HOST": "redis.internal",
	})
	cfg, err := LoadExplore()
	require.NoError(t, err)
	assert.Equal(t, 18090, cfg.Port)
	assert.Equal(t, 19702, cfg.OpsPort)
	assert.True(t, cfg.Proxy.Enabled)
	assert.Len(t, cfg.Proxy.TrustedCIDRs, 1)
	assert.Equal(t, 4*time.Second, cfg.Timeouts.Write)
	assert.Equal(t, ExploreRate{PerSecond: 2, Burst: 4}, cfg.Rates.PerAddress)
	assert.Equal(t, ExploreRate{PerSecond: 8, Burst: 16}, cfg.Rates.PerAggregate)
	assert.Equal(t, time.Minute, cfg.CacheMaxAge)
	assert.Equal(t, []string{"https://explore.example", "http://localhost:3000"}, cfg.AllowedOrigins)
	assert.Equal(t, 3, cfg.DB.MaxOpenConns)
	assert.Equal(t, "explore_ro", cfg.DB.User)
	assert.Equal(t, "replica.internal", cfg.DB.Host)
	assert.Equal(t, "redis.internal", cfg.Redis.Host)
}

func TestLoadExploreRefusesWhatItCannotUse(t *testing.T) {
	for name, set := range map[string]map[string]string{
		"a port that is no port":            {"EXPLORE_PORT": "http"},
		"both listeners on one port":        {"EXPLORE_PORT": "9000", "EXPLORE_OPS_PORT": "9000"},
		"PROXY protocol trusting everybody": {"EXPLORE_PROXY_PROTOCOL": "true"},
		"a rate of zero":                    {"EXPLORE_RATE_PER_ADDRESS": "0"},
		"a burst below its rate":            {"EXPLORE_RATE_PER_ADDRESS": "50"},
		"a duration with no unit":           {"EXPLORE_CACHE_MAX_AGE": "300"},
		"an origin with a path":             {"EXPLORE_ALLOWED_ORIGINS": "https://explore.example/app"},
		"an origin that is every origin":    {"EXPLORE_ALLOWED_ORIGINS": "*"},
		"an origin with no scheme":          {"EXPLORE_ALLOWED_ORIGINS": "explore.example"},
	} {
		t.Run(name, func(t *testing.T) {
			exploreEnv(t, set)
			_, err := LoadExplore()
			require.Error(t, err)
		})
	}
}
