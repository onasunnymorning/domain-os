package config

import (
	"errors"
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
	GTLDsURL string
	// RootTLDsURL is IANA's tlds-alpha-by-domain.txt; empty when off.
	RootTLDsURL string
	// RDAPBootstrapURL is IANA's RDAP bootstrap file for domains; empty
	// when off.
	RDAPBootstrapURL string
	// RootRDAPURL is IANA's RDAP service for the root, without the
	// /domain/<tld> a request adds; empty when off.
	RootRDAPURL string
	// PublicSuffixListURL is the Public Suffix List, a community list
	// maintained at publicsuffix.org; empty when off.
	PublicSuffixListURL string
	// IANARegistrarsURL is IANA's registrar ID registry; empty when off.
	IANARegistrarsURL string
	// ICANNSpec5URL is ICANN's reserved names of Specification 5; empty
	// when off.
	ICANNSpec5URL   string
	RefreshInterval time.Duration
	// RootRDAPInterval is how old a TLD's RDAP record may get before the
	// walk fetches it again.
	RootRDAPInterval time.Duration
}

const (
	DefaultICANNGTLDsURL        = "https://www.icann.org/resources/registries/gtlds/v2/gtlds.json"
	DefaultIANATLDsURL          = "https://data.iana.org/TLD/tlds-alpha-by-domain.txt"
	DefaultIANARDAPBootstrapURL = "https://data.iana.org/rdap/dns.json"
	DefaultIANARDAPURL          = "https://rdap.iana.org"
	// DefaultPublicSuffixListURL is the one address the list's maintainers
	// ask that it be pulled from.
	DefaultPublicSuffixListURL = "https://publicsuffix.org/list/public_suffix_list.dat"
	DefaultIANARegistrarsURL   = "https://www.iana.org/assignments/registrar-ids/registrar-ids.xml"
	DefaultICANNSpec5URL       = "https://www.icann.org/sites/default/files/packages/reserved-names/ReservedNames.xml"
	// DefaultReferenceRDAPInterval is how old a TLD's record from IANA's
	// RDAP service may get when IANA_RDAP_INTERVAL is unset or invalid. The
	// walk is one request per TLD, about 1,440 of them, and a delegation
	// changes rarely.
	DefaultReferenceRDAPInterval = 7 * 24 * time.Hour
	// MinReferenceRDAPInterval is the shortest interval accepted: asking for
	// every TLD's record more than once a day only costs the publisher.
	MinReferenceRDAPInterval = 24 * time.Hour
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

// LoadReference reads the sources' URLs (ICANN_GTLDS_URL, IANA_TLDS_URL,
// IANA_RDAP_BOOTSTRAP_URL, IANA_RDAP_URL, PUBLIC_SUFFIX_LIST_URL,
// IANA_REGISTRARS_URL, ICANN_SPEC5_URL) and the two intervals
// (REFERENCE_REFRESH_INTERVAL, IANA_RDAP_INTERVAL). The error, if any, says
// why a set interval was not used as written; the returned configuration is
// always usable.
func LoadReference() (Reference, error) {
	cfg := Reference{
		GTLDsURL:            referenceURL("ICANN_GTLDS_URL", DefaultICANNGTLDsURL),
		RootTLDsURL:         referenceURL("IANA_TLDS_URL", DefaultIANATLDsURL),
		RDAPBootstrapURL:    referenceURL("IANA_RDAP_BOOTSTRAP_URL", DefaultIANARDAPBootstrapURL),
		RootRDAPURL:         referenceURL("IANA_RDAP_URL", DefaultIANARDAPURL),
		PublicSuffixListURL: referenceURL("PUBLIC_SUFFIX_LIST_URL", DefaultPublicSuffixListURL),
		IANARegistrarsURL:   referenceURL("IANA_REGISTRARS_URL", DefaultIANARegistrarsURL),
		ICANNSpec5URL:       referenceURL("ICANN_SPEC5_URL", DefaultICANNSpec5URL),
	}
	var refreshErr, rdapErr error
	cfg.RefreshInterval, refreshErr = parseReferenceRefreshInterval(os.Getenv("REFERENCE_REFRESH_INTERVAL"))
	var rdapOff bool
	cfg.RootRDAPInterval, rdapOff, rdapErr = parseReferenceRDAPInterval(os.Getenv("IANA_RDAP_INTERVAL"))
	if rdapOff {
		// The interval says off as a URL does: the walk is not made.
		cfg.RootRDAPURL = ""
	}
	return cfg, errors.Join(refreshErr, rdapErr)
}

// parseReferenceRDAPInterval reads IANA_RDAP_INTERVAL: a duration of at
// least a day, or off, which disables the walk.
func parseReferenceRDAPInterval(raw string) (interval time.Duration, off bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultReferenceRDAPInterval, false, nil
	}
	if strings.EqualFold(raw, ReferenceSourceOff) {
		return DefaultReferenceRDAPInterval, true, nil
	}
	d, perr := time.ParseDuration(raw)
	if perr != nil || d <= 0 {
		return DefaultReferenceRDAPInterval, false, fmt.Errorf("IANA_RDAP_INTERVAL=%q is not a positive duration; using %s", raw, DefaultReferenceRDAPInterval)
	}
	if d < MinReferenceRDAPInterval {
		return MinReferenceRDAPInterval, false, fmt.Errorf("IANA_RDAP_INTERVAL=%q is below the minimum; using %s", raw, MinReferenceRDAPInterval)
	}
	return d, false, nil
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
