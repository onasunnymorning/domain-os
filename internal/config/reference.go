package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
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
	// ICANNRegistrarsURL is ICANN's list of accredited registrars, as the
	// CSV its site exports; empty when off.
	ICANNRegistrarsURL string
	// ICANNSpec5URL is ICANN's reserved names of Specification 5; empty
	// when off.
	ICANNSpec5URL   string
	RefreshInterval time.Duration
	// RootRDAPInterval is how old a TLD's RDAP record may get before the
	// walk fetches it again.
	RootRDAPInterval time.Duration
	// RegistryReportsURL is where ICANN publishes the monthly registry
	// reports (ADR 0029), without the /{tld}/{file} a request adds; empty
	// when off.
	RegistryReportsURL string
	// RegistryReportsContact is how ICANN can reach whoever runs this
	// installation, sent in the User-Agent of a request for a report;
	// empty sends none.
	RegistryReportsContact string
	// RegistryReportsSpacing is the time left between two requests for a
	// report, never less than MinRegistryReportsSpacing.
	RegistryReportsSpacing time.Duration
	// RegistryReportsInterval is how often refresh-registry-reports asks
	// for the reports that are due.
	RegistryReportsInterval time.Duration
	// RegistrarLookupRDAP lets a registrar lookup ask the RDAP services
	// IANA's files name: the registry's and the registrar's own.
	RegistrarLookupRDAP bool
	// RegistrarLookupWHOISServer is the registry WHOIS service a registrar
	// lookup asks for a registrar's record by name, as host:port; empty
	// when off.
	RegistrarLookupWHOISServer string
	// RegistrarLookupInterval is how old a registrar's stored lookup may
	// get before it is asked for again.
	RegistrarLookupInterval time.Duration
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
	// DefaultICANNRegistrarsURL is the "Download CSV" of ICANN's list of
	// accredited registrars.
	DefaultICANNRegistrarsURL = "https://www.icann.org/en/contracted-parties/accredited-registrars/list-of-accredited-registrars/csvdownload"
	DefaultICANNSpec5URL      = "https://www.icann.org/sites/default/files/packages/reserved-names/ReservedNames.xml"
	// DefaultReferenceRDAPInterval is how old a TLD's record from IANA's
	// RDAP service may get when IANA_RDAP_INTERVAL is unset or invalid. The
	// walk is one request per TLD, about 1,440 of them, and a delegation
	// changes rarely.
	DefaultReferenceRDAPInterval = 7 * 24 * time.Hour
	// MinReferenceRDAPInterval is the shortest interval accepted: asking for
	// every TLD's record more than once a day only costs the publisher.
	MinReferenceRDAPInterval = 24 * time.Hour
	// DefaultICANNRegistryReportsURL is where ICANN publishes each gTLD
	// registry's monthly reports, one directory per TLD.
	DefaultICANNRegistryReportsURL = "https://www.icann.org/sites/default/files/mrr"
	// MinRegistryReportsSpacing is the least time between two requests for
	// a registry report, and the default: the Crawl-delay of ICANN's
	// robots.txt. It is entities.RegistryReportFetchSpacing, which the
	// fetcher enforces whatever is configured.
	MinRegistryReportsSpacing = 10 * time.Second
	// MaxRegistryReportsSpacing is the most that may be configured
	// (entities.RegistryReportFetchSpacingMax).
	MaxRegistryReportsSpacing = 5 * time.Minute
	// DefaultRegistryReportsInterval is how often the reports that are due
	// are asked for when ICANN_REGISTRY_REPORTS_INTERVAL is unset or
	// invalid. A TLD gets one report a month.
	DefaultRegistryReportsInterval = 7 * 24 * time.Hour
	// MinRegistryReportsInterval is the shortest interval accepted.
	MinRegistryReportsInterval = 24 * time.Hour
	// registryReportsContactMax bounds the contact sent in a User-Agent.
	registryReportsContactMax = 200
	// DefaultRegistrarWHOISServer is Verisign's WHOIS service for
	// .com and .net, the one registry WHOIS that answers for a registrar by
	// name with its address.
	DefaultRegistrarWHOISServer = "whois.verisign-grs.com:43"
	// DefaultRegistrarLookupInterval is how old a registrar's stored lookup
	// may get when REGISTRAR_LOOKUP_INTERVAL is unset or invalid
	// (entities.DefaultRegistrarLookupInterval).
	DefaultRegistrarLookupInterval = 7 * 24 * time.Hour
	// MinRegistrarLookupInterval is the shortest interval accepted
	// (entities.MinRegistrarLookupInterval).
	MinRegistrarLookupInterval = 24 * time.Hour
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
// IANA_REGISTRARS_URL, ICANN_REGISTRARS_URL, ICANN_SPEC5_URL), the two
// intervals (REFERENCE_REFRESH_INTERVAL, IANA_RDAP_INTERVAL) and what a
// registrar lookup may ask (REGISTRAR_LOOKUP_RDAP,
// REGISTRAR_LOOKUP_WHOIS_SERVER, REGISTRAR_LOOKUP_INTERVAL). The error, if
// any, says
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
		ICANNRegistrarsURL:  referenceURL("ICANN_REGISTRARS_URL", DefaultICANNRegistrarsURL),
		ICANNSpec5URL:       referenceURL("ICANN_SPEC5_URL", DefaultICANNSpec5URL),
		RegistryReportsURL:  referenceURL("ICANN_REGISTRY_REPORTS_URL", DefaultICANNRegistryReportsURL),
	}
	var refreshErr, rdapErr error
	cfg.RefreshInterval, refreshErr = parseReferenceRefreshInterval(os.Getenv("REFERENCE_REFRESH_INTERVAL"))
	var rdapOff bool
	cfg.RootRDAPInterval, rdapOff, rdapErr = parseReferenceRDAPInterval(os.Getenv("IANA_RDAP_INTERVAL"))
	if rdapOff {
		// The interval says off as a URL does: the walk is not made.
		cfg.RootRDAPURL = ""
	}
	var contactErr, spacingErr, reportsErr error
	cfg.RegistryReportsContact, contactErr = parseRegistryReportsContact(os.Getenv("ICANN_REGISTRY_REPORTS_CONTACT"))
	cfg.RegistryReportsSpacing, spacingErr = parseRegistryReportsSpacing(os.Getenv("ICANN_REGISTRY_REPORTS_SPACING"))
	cfg.RegistryReportsInterval, reportsErr = parseRegistryReportsInterval(os.Getenv("ICANN_REGISTRY_REPORTS_INTERVAL"))
	var lookupRDAPErr, whoisErr, lookupErr error
	cfg.RegistrarLookupRDAP, lookupRDAPErr = parseRegistrarLookupRDAP(os.Getenv("REGISTRAR_LOOKUP_RDAP"))
	cfg.RegistrarLookupWHOISServer, whoisErr = parseRegistrarLookupWHOISServer(os.Getenv("REGISTRAR_LOOKUP_WHOIS_SERVER"))
	cfg.RegistrarLookupInterval, lookupErr = parseRegistrarLookupInterval(os.Getenv("REGISTRAR_LOOKUP_INTERVAL"))
	return cfg, errors.Join(refreshErr, rdapErr, contactErr, spacingErr, reportsErr, lookupRDAPErr, whoisErr, lookupErr)
}

// parseRegistrarLookupRDAP reads REGISTRAR_LOOKUP_RDAP: on when unset or
// on (true, yes, 1), off when it says off (false, no, 0). Anything else is
// an error, and off: whoever set it meant to say something, and the worker
// does not ask addresses it was not clearly allowed to.
func parseRegistrarLookupRDAP(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "on", "true", "yes", "1":
		return true, nil
	case ReferenceSourceOff, "false", "no", "0":
		return false, nil
	default:
		return false, fmt.Errorf("REGISTRAR_LOOKUP_RDAP=%q is neither on nor off; registrar lookups ask no RDAP service", raw)
	}
}

// parseRegistrarLookupWHOISServer reads REGISTRAR_LOOKUP_WHOIS_SERVER: a
// host, or host:port, with port 43 when none is given; empty when it says
// off. A value that is neither is an error, and the service is then off:
// a WHOIS query is not sent to an address nobody can read.
func parseRegistrarLookupWHOISServer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultRegistrarWHOISServer, nil
	}
	if strings.EqualFold(raw, ReferenceSourceOff) {
		return "", nil
	}
	server := raw
	if !strings.Contains(server, ":") {
		server += ":43"
	}
	host, port, err := net.SplitHostPort(server)
	if n, perr := strconv.Atoi(port); err != nil || host == "" || perr != nil || n < 1 || n > 65535 || strings.ContainsAny(raw, " /@") {
		return "", fmt.Errorf("REGISTRAR_LOOKUP_WHOIS_SERVER=%q is not a host or host:port; the WHOIS service is off", raw)
	}
	return server, nil
}

func parseRegistrarLookupInterval(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultRegistrarLookupInterval, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return DefaultRegistrarLookupInterval, fmt.Errorf("REGISTRAR_LOOKUP_INTERVAL=%q is not a positive duration; using %s", raw, DefaultRegistrarLookupInterval)
	}
	if d < MinRegistrarLookupInterval {
		return MinRegistrarLookupInterval, fmt.Errorf("REGISTRAR_LOOKUP_INTERVAL=%q is below the minimum; using %s", raw, MinRegistrarLookupInterval)
	}
	return d, nil
}

// parseRegistryReportsContact reads ICANN_REGISTRY_REPORTS_CONTACT: an
// address or a URL with nothing a User-Agent comment cannot carry. A value
// that cannot be sent is left out, and the error says so.
func parseRegistryReportsContact(raw string) (string, error) {
	contact := strings.TrimSpace(raw)
	if contact == "" {
		return "", nil
	}
	if len(contact) > registryReportsContactMax {
		return "", fmt.Errorf("ICANN_REGISTRY_REPORTS_CONTACT is longer than %d characters; sending no contact", registryReportsContactMax)
	}
	for _, c := range []byte(contact) {
		if c <= ' ' || c >= 0x7f || c == '(' || c == ')' || c == '\\' {
			return "", errors.New("ICANN_REGISTRY_REPORTS_CONTACT has a space, a parenthesis, a backslash or a character outside ASCII; sending no contact")
		}
	}
	return contact, nil
}

// parseRegistryReportsSpacing reads ICANN_REGISTRY_REPORTS_SPACING: a
// duration that can raise the spacing and never lower it.
func parseRegistryReportsSpacing(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return MinRegistryReportsSpacing, nil
	}
	d, err := time.ParseDuration(raw)
	switch {
	case err != nil || d <= 0:
		return MinRegistryReportsSpacing, fmt.Errorf("ICANN_REGISTRY_REPORTS_SPACING=%q is not a positive duration; using %s", raw, MinRegistryReportsSpacing)
	case d < MinRegistryReportsSpacing:
		return MinRegistryReportsSpacing, fmt.Errorf("ICANN_REGISTRY_REPORTS_SPACING=%q is below the crawl delay ICANN asks for; using %s", raw, MinRegistryReportsSpacing)
	case d > MaxRegistryReportsSpacing:
		return MaxRegistryReportsSpacing, fmt.Errorf("ICANN_REGISTRY_REPORTS_SPACING=%q is above the maximum; using %s", raw, MaxRegistryReportsSpacing)
	}
	return d, nil
}

// parseRegistryReportsInterval reads ICANN_REGISTRY_REPORTS_INTERVAL.
func parseRegistryReportsInterval(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultRegistryReportsInterval, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return DefaultRegistryReportsInterval, fmt.Errorf("ICANN_REGISTRY_REPORTS_INTERVAL=%q is not a positive duration; using %s", raw, DefaultRegistryReportsInterval)
	}
	if d < MinRegistryReportsInterval {
		return MinRegistryReportsInterval, fmt.Errorf("ICANN_REGISTRY_REPORTS_INTERVAL=%q is below the minimum; using %s", raw, MinRegistryReportsInterval)
	}
	return d, nil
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
