package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Reference is where the ecosystem reference sources are published (ADR
// 0027), read once at start (INV-17). Every URL defaults to its publisher's;
// "off" disables a source, for an installation that must not make outbound
// requests.
type Reference struct {
	// GTLDsURL is ICANN's gtlds.json; empty when the source is off.
	GTLDsURL        string
	RefreshInterval time.Duration
}

const (
	DefaultICANNGTLDsURL = "https://www.icann.org/resources/registries/gtlds/v2/gtlds.json"
	// ReferenceSourceOff is the value that disables a source.
	ReferenceSourceOff = "off"
	// DefaultReferenceRefreshInterval is how often the sources are fetched
	// when REFERENCE_REFRESH_INTERVAL is unset or invalid. ICANN regenerates
	// gtlds.json about daily.
	DefaultReferenceRefreshInterval = 24 * time.Hour
	// MinReferenceRefreshInterval is the shortest interval accepted: ICANN
	// serves gtlds.json with an eight-hour cache lifetime, and asking more
	// often than that only costs the publisher.
	MinReferenceRefreshInterval = 8 * time.Hour
)

// LoadReference reads ICANN_GTLDS_URL and REFERENCE_REFRESH_INTERVAL. The
// error, if any, says why a set interval was not used as written; the
// returned configuration is always usable.
func LoadReference() (Reference, error) {
	cfg := Reference{GTLDsURL: referenceURL("ICANN_GTLDS_URL", DefaultICANNGTLDsURL)}
	interval, err := parseReferenceRefreshInterval(os.Getenv("REFERENCE_REFRESH_INTERVAL"))
	cfg.RefreshInterval = interval
	return cfg, err
}

// referenceURL is a source's URL: the variable, its default when unset, and
// empty when the variable says off.
func referenceURL(name, def string) string {
	v := envOr(name, def)
	if strings.EqualFold(v, ReferenceSourceOff) {
		return ""
	}
	return v
}

func parseReferenceRefreshInterval(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultReferenceRefreshInterval, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return DefaultReferenceRefreshInterval, fmt.Errorf("REFERENCE_REFRESH_INTERVAL=%q is not a positive duration; using %s", raw, DefaultReferenceRefreshInterval)
	}
	if d < MinReferenceRefreshInterval {
		return MinReferenceRefreshInterval, fmt.Errorf("REFERENCE_REFRESH_INTERVAL=%q is below the minimum; using %s", raw, MinReferenceRefreshInterval)
	}
	return d, nil
}
