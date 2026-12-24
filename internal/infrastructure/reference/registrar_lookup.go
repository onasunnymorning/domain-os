package reference

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarLookupConfig is which services a registrar lookup may ask (ADR
// 0027, "What is asked about one registrar"). The values are deployment
// settings, read at the composition root.
type RegistrarLookupConfig struct {
	// RDAP lets a lookup ask the RDAP services IANA's files name: the
	// registry's and the registrar's own.
	RDAP bool
	// WHOISServer is the registry WHOIS service asked for a registrar's
	// record by name, as host:port; empty when it is off.
	WHOISServer string
	// Timeout bounds one request; zero means DefaultRegistrarLookupTimeout.
	Timeout time.Duration
}

const (
	// DefaultRegistrarLookupTimeout bounds one request of a lookup. An RDAP
	// record is a few kilobytes; a service that takes longer is not
	// answering.
	DefaultRegistrarLookupTimeout = 20 * time.Second
	// registrarRDAPMaxBytes bounds an RDAP answer.
	registrarRDAPMaxBytes int64 = 1 << 20
	// registrarWHOISMaxBytes bounds a WHOIS answer: a registrar's record
	// with the legal notice under it is about 3 KB.
	registrarWHOISMaxBytes = 64 << 10
)

// RegistrarLookups asks the public services about one registrar. It
// implements the application layer's registrar lookup port. Unlike Sources
// it asks addresses nobody here configured: an RDAP service's address comes
// from IANA's files. Its HTTP client therefore connects only to public
// addresses, and never through a proxy.
type RegistrarLookups struct {
	cfg  RegistrarLookupConfig
	http *http.Client
	dial func(ctx context.Context, network, address string) (net.Conn, error)
	now  func() time.Time
}

// NewRegistrarLookups builds the fetcher. client may be nil for the default
// one: it refuses to connect to an address that is not public, follows a
// redirect only to the same host and uses no proxy.
func NewRegistrarLookups(cfg RegistrarLookupConfig, client *http.Client) *RegistrarLookups {
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultRegistrarLookupTimeout
	}
	if client == nil {
		dialer := &net.Dialer{Timeout: cfg.Timeout, Control: publicAddressOnly}
		client = &http.Client{
			Timeout:       cfg.Timeout,
			CheckRedirect: sameOrigin,
			Transport: &http.Transport{
				DialContext:           dialer.DialContext,
				TLSHandshakeTimeout:   cfg.Timeout,
				ResponseHeaderTimeout: cfg.Timeout,
				MaxIdleConns:          2,
				IdleConnTimeout:       30 * time.Second,
			},
		}
	}
	whois := &net.Dialer{Timeout: cfg.Timeout}
	return &RegistrarLookups{cfg: cfg, http: client, dial: whois.DialContext, now: func() time.Time { return time.Now().UTC() }}
}

// publicAddressOnly refuses a connection to an address that is not a public
// unicast one. It runs after the name was resolved, so a public name that
// points at a private address is refused too.
func publicAddressOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", entities.ErrRegistrarLookupAddress, err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return fmt.Errorf("%w: %s is not a public address", entities.ErrRegistrarLookupAddress, host)
	}
	for _, network := range notPublicNetworks {
		if network.Contains(ip) {
			return fmt.Errorf("%w: %s is not a public address", entities.ErrRegistrarLookupAddress, host)
		}
	}
	return nil
}

// notPublicNetworks are ranges net.IP takes for global unicast that a
// lookup must not connect to: shared and protocol-assignment IPv4 space,
// and the IPv6 ranges that stand for an IPv4 address (NAT64, 6to4, Teredo),
// through which a private IPv4 address could be reached under an IPv6 one.
var notPublicNetworks = func() []*net.IPNet {
	var networks []*net.IPNet
	for _, cidr := range []string{"100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32"} {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			panic("reference: " + cidr + " is not a network: " + err.Error())
		}
		networks = append(networks, network)
	}
	return networks
}()

// Enabled reports whether the installation lets a lookup ask this service.
func (l *RegistrarLookups) Enabled(source string) bool {
	switch source {
	case entities.RegistrarLookupRegistryRDAP, entities.RegistrarLookupRegistrarRDAP:
		return l.cfg.RDAP
	case entities.RegistrarLookupRegistryWHOIS:
		return l.cfg.WHOISServer != ""
	default:
		return false
	}
}

// FetchRegistrarFromRDAP asks the RDAP service at base for the record of
// domain, and returns what it says about the domain's sponsoring registrar.
// It is one request. A service that has no such domain, or whose record
// names no registrar, is entities.ErrReferenceNotFound; an address the
// worker may not ask is entities.ErrRegistrarLookupAddress.
func (l *RegistrarLookups) FetchRegistrarFromRDAP(ctx context.Context, base, domain string) (*entities.RegistrarLookupAnswer, error) {
	if !l.cfg.RDAP {
		return nil, fmt.Errorf("%w: RDAP for registrar lookups", ErrDisabled)
	}
	target, err := entities.RegistrarLookupRDAPURL(base, domain)
	if err != nil {
		return nil, err
	}
	// The address is IANA's and not this installation's: RegistrarLookupRDAPURL
	// has refused anything but https on a public host name, and the client
	// connects only to public addresses (publicAddressOnly).
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil) // #nosec G704 -- see above: scheme, host and resolved address are checked
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	req.Header.Set("Accept", "application/rdap+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := l.http.Do(req) // #nosec G704 -- the request's address was checked where it was built
	if err != nil {
		if errors.Is(err, entities.ErrRegistrarLookupAddress) {
			return nil, fmt.Errorf("%w: %s", entities.ErrRegistrarLookupAddress, target)
		}
		return nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s answered %s", entities.ErrReferenceNotFound, target, resp.Status)
	default:
		return nil, fmt.Errorf("%w: %s answered %s", ErrFetch, target, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, registrarRDAPMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	if int64(len(body)) > registrarRDAPMaxBytes {
		return nil, fmt.Errorf("%w: %s", ErrTooLarge, target)
	}
	named, facts, err := ParseRegistrarRDAP(bytes.TrimPrefix(body, utf8BOM), domain)
	if err != nil {
		return nil, err
	}
	return &entities.RegistrarLookupAnswer{Asked: target, FetchedAt: l.now(), Outcome: entities.RegistrarLookupAnswered, NamedGurID: named, Facts: facts}, nil
}

// rdapRegistrarDomain is what a domain's RDAP record (RFC 9083) says about
// who sponsors it.
type rdapRegistrarDomain struct {
	ObjectClassName string                `json:"objectClassName"`
	LDHName         string                `json:"ldhName"`
	Entities        []rdapRegistrarEntity `json:"entities"`
}

type rdapRegistrarEntity struct {
	Roles     []string `json:"roles"`
	PublicIDs []struct {
		Type       string `json:"type"`
		Identifier string `json:"identifier"`
	} `json:"publicIds"`
	VCardArray json.RawMessage       `json:"vcardArray"`
	Entities   []rdapRegistrarEntity `json:"entities"`
}

func (e rdapRegistrarEntity) is(role string) bool {
	for _, r := range e.Roles {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

// ParseRegistrarRDAP reads a domain's RDAP record for its sponsoring
// registrar: the IANA ID the record gives for it (zero when it gives none),
// its name and its abuse contact. Only the registrar entity and the abuse
// entity inside it are read: the registrant and every other contact of the
// domain are left alone. An answer that is not the record of that domain is
// entities.ErrReferenceMalformed; a record that names no registrar is
// entities.ErrReferenceNotFound.
func ParseRegistrarRDAP(body []byte, domain string) (int, *entities.RegistrarLookupFacts, error) {
	var d rdapRegistrarDomain
	if err := json.Unmarshal(body, &d); err != nil {
		return 0, nil, fmt.Errorf("%w: RDAP record of %s: %w", entities.ErrReferenceMalformed, domain, err)
	}
	if d.ObjectClassName != "domain" || !strings.EqualFold(strings.Trim(d.LDHName, "."), domain) {
		return 0, nil, fmt.Errorf("%w: RDAP record of %s is a %q named %q", entities.ErrReferenceMalformed, domain, d.ObjectClassName, d.LDHName)
	}
	for _, e := range d.Entities {
		if !e.is("registrar") {
			continue
		}
		named := 0
		for _, id := range e.PublicIDs {
			if !strings.EqualFold(strings.TrimSpace(id.Type), "IANA Registrar ID") {
				continue
			}
			if n, err := strconv.Atoi(strings.TrimSpace(id.Identifier)); err == nil && n > 0 {
				named = n
				break
			}
		}
		card := readVCard(e.VCardArray)
		facts := &entities.RegistrarLookupFacts{Name: firstOf(card.fn, card.org)}
		for _, sub := range e.Entities {
			if !sub.is("abuse") {
				continue
			}
			abuse := readVCard(sub.VCardArray)
			facts.AbuseEmail, facts.AbusePhone = firstOf(facts.AbuseEmail, abuse.email), firstOf(facts.AbusePhone, abuse.phone)
		}
		return named, facts, nil
	}
	return 0, nil, fmt.Errorf("%w: the RDAP record of %s names no registrar", entities.ErrReferenceNotFound, domain)
}

// FetchRegistrarFromWHOIS asks the configured registry WHOIS service for
// its record of the registrar with this name. It is one query on one
// connection. A service that has no registrar of that name, or more than
// one, is entities.ErrReferenceNotFound.
func (l *RegistrarLookups) FetchRegistrarFromWHOIS(ctx context.Context, name string) (*entities.RegistrarLookupAnswer, error) {
	server := l.cfg.WHOISServer
	if server == "" {
		return nil, fmt.Errorf("%w: WHOIS for registrar lookups", ErrDisabled)
	}
	query, err := entities.RegistrarWHOISQuery(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, l.cfg.Timeout)
	defer cancel()
	conn, err := l.dial(ctx, "tcp", server)
	if err != nil {
		return nil, fmt.Errorf("%w: WHOIS at %s: %w", ErrFetch, server, err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, query+"\r\n"); err != nil {
		return nil, fmt.Errorf("%w: WHOIS at %s: %w", ErrFetch, server, err)
	}
	body, err := io.ReadAll(io.LimitReader(conn, registrarWHOISMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: WHOIS at %s: %w", ErrFetch, server, err)
	}
	if len(body) > registrarWHOISMaxBytes {
		return nil, fmt.Errorf("%w: WHOIS at %s", ErrTooLarge, server)
	}
	facts, err := ParseRegistrarWHOIS(body, name)
	if err != nil {
		return nil, err
	}
	return &entities.RegistrarLookupAnswer{Asked: server, FetchedAt: l.now(), Outcome: entities.RegistrarLookupAnswered, Facts: facts}, nil
}

// ParseRegistrarWHOIS reads a registry WHOIS answer to "registrar <name>",
// in the form Verisign's service for .com and .net gives: one "Registrar:"
// line, then the registrar's address, phone, fax, email, WHOIS server and
// URL, then its contacts. Reading stops at the first contact: the people a
// registrar named to the registry are never read, let alone kept. An answer
// with no registrar, with more than one, or with one of another name is
// entities.ErrReferenceNotFound; an empty one is
// entities.ErrReferenceMalformed.
func ParseRegistrarWHOIS(body []byte, name string) (*entities.RegistrarLookupFacts, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("%w: the WHOIS service answered nothing", entities.ErrReferenceMalformed)
	}
	registrars := 0
	facts := &entities.RegistrarLookupFacts{}
	reading := false
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 4096), registrarWHOISMaxBytes+1)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, ">>>") {
			// The data ends here; the legal notice follows.
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch {
		case key == "registrar":
			registrars++
			facts.Name, reading = value, registrars == 1
			continue
		case strings.HasSuffix(key, "contact"):
			reading = false
			continue
		case !reading || value == "":
			continue
		}
		switch key {
		case "street":
			facts.Street = append(facts.Street, value)
		case "city":
			facts.City = value
		case "state/province":
			facts.StateProvince = value
		case "postal code":
			facts.PostalCode = value
		case "country":
			facts.CountryCode = value
		case "phone number":
			facts.Phone = value
		case "fax number":
			facts.Fax = value
		case "email":
			facts.Email = value
		case "registrar whois server":
			facts.WhoisServer = value
		case "registrar url":
			facts.URL = value
		}
	}
	switch {
	case registrars == 0:
		return nil, fmt.Errorf("%w: the WHOIS service has no registrar named %q", entities.ErrReferenceNotFound, name)
	case registrars > 1:
		return nil, fmt.Errorf("%w: the WHOIS service has %d registrars for %q, and a name does not say which", entities.ErrReferenceNotFound, registrars, name)
	case !entities.SameRegistrarName(facts.Name, name):
		return nil, fmt.Errorf("%w: the WHOIS service answered about %q, not %q", entities.ErrReferenceNotFound, facts.Name, name)
	}
	return facts, nil
}
