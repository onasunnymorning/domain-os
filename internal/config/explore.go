package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"
)

// DefaultExplorePort serves Explore's public API over plain HTTP: TLS ends
// at whatever is in front of it (ADR 0029, "The public read service").
const DefaultExplorePort = 8090

// DefaultExploreOpsPort serves health, readiness and metrics.
const DefaultExploreOpsPort = 9702

// Explore is the configuration of Explore's public binary, read once at
// start (INV-17). All of it is deployment (ADR 0018): where the process
// listens, what it connects to and how much one network may ask of a
// node. None of it is registry policy and none of it is in the database,
// which this process cannot write.
type Explore struct {
	Port     int
	OpsPort  int
	LogLevel slog.Level
	// Proxy configures PROXY protocol on the listener, as for RDAP: behind
	// a load balancer it is how the node learns a client's address.
	Proxy    RDAPProxy
	Timeouts RDAPTimeouts
	Rates    ExploreRates
	// CacheMaxAge is how long a profile or a comparison may be cached by a
	// browser or a shared cache. A search is never cached.
	CacheMaxAge time.Duration
	// AllowedOrigins are the web origins whose pages may read the API from
	// a browser. Empty sends no CORS header.
	AllowedOrigins []string
	DB             RDAPDatabase
	Redis          EPPRedis
}

// ExploreRate is a token bucket: tokens per second and its size.
type ExploreRate struct {
	PerSecond int
	Burst     int
}

// ExploreRates limit clients by network (ADR 0022 decision 3): per address
// (IPv4 /32, IPv6 /64) and per aggregate (IPv4 /24, IPv6 /48).
type ExploreRates struct {
	PerAddress   ExploreRate
	PerAggregate ExploreRate
}

var exploreDefaults = Explore{
	Port:     DefaultExplorePort,
	OpsPort:  DefaultExploreOpsPort,
	LogLevel: slog.LevelInfo,
	Timeouts: RDAPTimeouts{
		Read:  5 * time.Second,
		Write: 10 * time.Second,
		Idle:  60 * time.Second,
		Drain: 20 * time.Second,
	},
	Rates: ExploreRates{
		PerAddress:   ExploreRate{PerSecond: 5, Burst: 30},
		PerAggregate: ExploreRate{PerSecond: 20, Burst: 120},
	},
	CacheMaxAge: 5 * time.Minute,
	Redis:       EPPRedis{Host: "localhost", Port: "6379"},
	DB:          RDAPDatabase{MaxOpenConns: 10, User: "postgres", Pass: "postgres", Host: "localhost", Port: "5432", Name: "domain_os", SSLMode: "disable"},
}

// LoadExplore reads the Explore binary's environment. A value that is set
// but unusable is an error, so a typo stops the process at start.
func LoadExplore() (Explore, error) {
	cfg := exploreDefaults
	var errs []error
	collect := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}

	collect(setPort(&cfg.Port, "EXPLORE_PORT", os.Getenv("EXPLORE_PORT")))
	collect(setPort(&cfg.OpsPort, "EXPLORE_OPS_PORT", os.Getenv("EXPLORE_OPS_PORT")))
	level, err := parseLogLevel(os.Getenv("LOG_LEVEL"))
	collect(err)
	cfg.LogLevel = level

	cfg.Proxy.Enabled, err = parseBoolDefaultFalse("EXPLORE_PROXY_PROTOCOL", os.Getenv("EXPLORE_PROXY_PROTOCOL"))
	collect(err)
	cfg.Proxy.TrustedCIDRs, err = parseCIDRList("EXPLORE_PROXY_TRUSTED_CIDRS", os.Getenv("EXPLORE_PROXY_TRUSTED_CIDRS"))
	collect(err)

	collect(setDuration(&cfg.Timeouts.Read, "EXPLORE_READ_TIMEOUT", os.Getenv("EXPLORE_READ_TIMEOUT")))
	collect(setDuration(&cfg.Timeouts.Write, "EXPLORE_WRITE_TIMEOUT", os.Getenv("EXPLORE_WRITE_TIMEOUT")))
	collect(setDuration(&cfg.Timeouts.Idle, "EXPLORE_IDLE_TIMEOUT", os.Getenv("EXPLORE_IDLE_TIMEOUT")))
	collect(setDuration(&cfg.Timeouts.Drain, "EXPLORE_DRAIN_TIMEOUT", os.Getenv("EXPLORE_DRAIN_TIMEOUT")))

	collect(setPositiveInt(&cfg.Rates.PerAddress.PerSecond, "EXPLORE_RATE_PER_ADDRESS", os.Getenv("EXPLORE_RATE_PER_ADDRESS")))
	collect(setPositiveInt(&cfg.Rates.PerAddress.Burst, "EXPLORE_BURST_PER_ADDRESS", os.Getenv("EXPLORE_BURST_PER_ADDRESS")))
	collect(setPositiveInt(&cfg.Rates.PerAggregate.PerSecond, "EXPLORE_RATE_PER_AGGREGATE", os.Getenv("EXPLORE_RATE_PER_AGGREGATE")))
	collect(setPositiveInt(&cfg.Rates.PerAggregate.Burst, "EXPLORE_BURST_PER_AGGREGATE", os.Getenv("EXPLORE_BURST_PER_AGGREGATE")))
	collect(setDuration(&cfg.CacheMaxAge, "EXPLORE_CACHE_MAX_AGE", os.Getenv("EXPLORE_CACHE_MAX_AGE")))
	cfg.AllowedOrigins, err = parseOrigins("EXPLORE_ALLOWED_ORIGINS", os.Getenv("EXPLORE_ALLOWED_ORIGINS"))
	collect(err)

	cfg.Redis.Host = valueOr(os.Getenv("REDIS_HOST"), cfg.Redis.Host)
	cfg.Redis.Port = valueOr(os.Getenv("REDIS_PORT"), cfg.Redis.Port)
	cfg.Redis.Password = os.Getenv("REDIS_PASSWORD")

	collect(setPositiveInt(&cfg.DB.MaxOpenConns, "EXPLORE_DB_MAX_OPEN_CONNS", os.Getenv("EXPLORE_DB_MAX_OPEN_CONNS")))
	cfg.DB.User = valueOr(os.Getenv("DB_USER"), cfg.DB.User)
	cfg.DB.Pass = valueOr(os.Getenv("DB_PASS"), cfg.DB.Pass)
	cfg.DB.Host = valueOr(os.Getenv("DB_HOST"), cfg.DB.Host)
	cfg.DB.Port = valueOr(os.Getenv("DB_PORT"), cfg.DB.Port)
	cfg.DB.Name = valueOr(os.Getenv("DB_NAME"), cfg.DB.Name)
	cfg.DB.SSLMode = valueOr(os.Getenv("DB_SSLMODE"), cfg.DB.SSLMode)

	collect(cfg.validate())
	if len(errs) > 0 {
		return Explore{}, errors.Join(errs...)
	}
	return cfg, nil
}

// validate checks the rules that span more than one variable.
func (c Explore) validate() error {
	var errs []error
	if c.Proxy.Enabled && len(c.Proxy.TrustedCIDRs) == 0 {
		errs = append(errs, errors.New("EXPLORE_PROXY_PROTOCOL=true requires EXPLORE_PROXY_TRUSTED_CIDRS: a PROXY header is only believed from the load balancer"))
	}
	if c.Port == c.OpsPort {
		errs = append(errs, fmt.Errorf("EXPLORE_PORT and EXPLORE_OPS_PORT are both %d", c.Port))
	}
	for _, scope := range []struct {
		name string
		rate ExploreRate
	}{{"ADDRESS", c.Rates.PerAddress}, {"AGGREGATE", c.Rates.PerAggregate}} {
		if scope.rate.Burst < scope.rate.PerSecond {
			errs = append(errs, fmt.Errorf("EXPLORE_BURST_PER_%s (%d) is below EXPLORE_RATE_PER_%s (%d)", scope.name, scope.rate.Burst, scope.name, scope.rate.PerSecond))
		}
	}
	return errors.Join(errs...)
}

// parseOrigins reads a comma-separated list of web origins: a scheme and a
// host, with nothing after them.
func parseOrigins(name, raw string) ([]string, error) {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Scheme+"://"+u.Host != item {
			return nil, fmt.Errorf("%s: %q is not a web origin (https://host, with no path)", name, item)
		}
		out = append(out, item)
	}
	return out, nil
}
