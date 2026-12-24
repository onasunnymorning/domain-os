// Package reference fetches the ecosystem reference sources (ADR 0027):
// what ICANN and IANA publish about TLDs and their operators. It is the
// application layer's reference fetcher; nothing here stores anything.
package reference

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Config is where each source is published. The values are deployment
// settings (ADR 0018: environment, read at the composition root). An empty
// URL means the installation turned that source off.
type Config struct {
	// GTLDsURL is ICANN's gtlds.json.
	GTLDsURL string
	// RootTLDsURL is IANA's tlds-alpha-by-domain.txt.
	RootTLDsURL string
	// RDAPBootstrapURL is IANA's RDAP bootstrap file for domains.
	RDAPBootstrapURL string
	// RootRDAPURL is IANA's RDAP service for the root, without the
	// /domain/<tld> a request adds.
	RootRDAPURL string
	// PublicSuffixListURL is the Public Suffix List, a community list.
	PublicSuffixListURL string
	// RegistrarsURL is IANA's registrar ID registry, registrar-ids.xml.
	RegistrarsURL string
	// AccreditedRegistrarsURL is ICANN's list of accredited registrars, as
	// the CSV its site exports.
	AccreditedRegistrarsURL string
	// Spec5URL is ICANN's reserved names of Specification 5,
	// ReservedNames.xml.
	Spec5URL string
	// Timeout bounds one download; zero means DefaultTimeout.
	Timeout time.Duration
	// MaxBytes bounds one download; zero means DefaultMaxBytes.
	MaxBytes int64
}

const (
	DefaultTimeout = 2 * time.Minute
	// DefaultMaxBytes bounds one download. gtlds.json is about half a
	// megabyte; the body is held in memory while it is parsed.
	DefaultMaxBytes int64 = 16 << 20
	// userAgent names the client and nothing about the installation.
	userAgent = "domain-os-reference/1"
)

// The refusals are the domain's sentinels (INV-09).
var (
	ErrDisabled    = entities.ErrReferenceSourceDisabled
	ErrFetch       = entities.ErrReferenceFetch
	ErrTooLarge    = entities.ErrReferenceResponseLarge
	ErrNotModified = entities.ErrReferenceNotModified
)

// Sources downloads and parses the reference sources. It implements the
// application layer's reference fetcher port.
type Sources struct {
	cfg  Config
	http *http.Client
	now  func() time.Time
}

// NewSources builds the fetcher; client may be nil for a default client
// with the configured timeout that follows a redirect only to the same host
// and scheme.
func NewSources(cfg Config, client *http.Client) *Sources {
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.MaxBytes == 0 {
		cfg.MaxBytes = DefaultMaxBytes
	}
	if client == nil {
		client = &http.Client{Timeout: cfg.Timeout, CheckRedirect: sameOrigin}
	}
	return &Sources{cfg: cfg, http: client, now: func() time.Time { return time.Now().UTC() }}
}

// sameOrigin refuses a redirect that leaves the request's host or scheme.
func sameOrigin(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	first := via[0].URL
	if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		return fmt.Errorf("redirect from %s to %s refused", redacted(first.String()), redacted(req.URL.String()))
	}
	return nil
}

// Enabled reports whether the installation fetches this source.
func (s *Sources) Enabled(source string) bool {
	return s.url(source) != ""
}

func (s *Sources) url(source string) string {
	switch source {
	case entities.ReferenceSourceICANNGTLDs:
		return s.cfg.GTLDsURL
	case entities.ReferenceSourceIANATLDs:
		return s.cfg.RootTLDsURL
	case entities.ReferenceSourceIANARDAPBootstrap:
		return s.cfg.RDAPBootstrapURL
	case entities.ReferenceSourceIANARDAP:
		return s.cfg.RootRDAPURL
	case entities.ReferenceSourcePublicSuffixList:
		return s.cfg.PublicSuffixListURL
	case entities.ReferenceSourceIANARegistrars:
		return s.cfg.RegistrarsURL
	case entities.ReferenceSourceICANNRegistrars:
		return s.cfg.AccreditedRegistrarsURL
	case entities.ReferenceSourceICANNSpec5:
		return s.cfg.Spec5URL
	default:
		return ""
	}
}

// redacted is a URL as the status and the errors show it: without the
// userinfo, query string or fragment it carries, any of which can hold a
// credential for a mirror. What it returns is stored and served to every
// authenticated caller, so a URL that cannot be parsed is not shown at all.
func redacted(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(unparseable URL)"
	}
	u.User = nil
	u.RawQuery, u.ForceQuery = "", false
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

// utf8BOM is what some publishers and tools prepend to a text file.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// get downloads one source. With a stored generation it asks only for
// something newer (If-Modified-Since), and a publisher that has nothing
// newer is ErrNotModified.
func (s *Sources) get(ctx context.Context, source, accept string, stored *entities.ReferenceSetStatus) ([]byte, error) {
	target := s.url(source)
	if target == "" {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, source)
	}
	var since time.Time
	if stored != nil {
		since = stored.GeneratedAt
	}
	return s.download(ctx, source, target, accept, since, s.cfg.MaxBytes)
}

// download makes one capped request. A non-zero since makes it conditional.
func (s *Sources) download(ctx context.Context, source, target, accept string, since time.Time, maxBytes int64) ([]byte, error) {
	body, _, err := s.fetch(ctx, source, target, accept, condition{since: since}, maxBytes)
	return body, err
}

// condition is what makes a request conditional: the validator the server
// gave with the stored copy, or failing that the time the stored copy was
// generated. Zero means the request is not conditional.
type condition struct {
	since time.Time
	etag  string
}

// fetch makes one capped request and returns the body with the response's
// headers. With an entity tag it asks only for something else
// (If-None-Match); with a time and no tag, only for something newer
// (If-Modified-Since). A publisher that has nothing else is ErrNotModified.
func (s *Sources) fetch(ctx context.Context, source, target, accept string, cond condition, maxBytes int64) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", userAgent)
	switch {
	case cond.etag != "":
		// The tag is exact where a time is not: a publisher's server may date
		// a file a few seconds after the time the file states for itself.
		req.Header.Set("If-None-Match", cond.etag)
	case !cond.since.IsZero():
		req.Header.Set("If-Modified-Since", cond.since.UTC().Format(http.TimeFormat))
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		return nil, nil, fmt.Errorf("%w: %s", ErrNotModified, source)
	case http.StatusNotFound:
		return nil, nil, fmt.Errorf("%w: %w: %s answered %s", ErrFetch, entities.ErrReferenceNotFound, redacted(target), resp.Status)
	default:
		return nil, nil, fmt.Errorf("%w: %s answered %s", ErrFetch, redacted(target), resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	if int64(len(body)) > maxBytes {
		return nil, nil, fmt.Errorf("%w: %s", ErrTooLarge, redacted(target))
	}
	return bytes.TrimPrefix(body, utf8BOM), resp.Header, nil
}

// getList downloads one of the two registry files in IANA's XML format (the
// registrar IDs and the reserved names), conditionally on what is stored. It
// returns the body, when the server says the file last changed (zero when it
// does not say) and the address as a status shows it.
func (s *Sources) getList(ctx context.Context, source string, stored *entities.ReferenceSetStatus) (body []byte, modified time.Time, shown string, err error) {
	target := s.url(source)
	if target == "" {
		return nil, time.Time{}, "", fmt.Errorf("%w: %s", ErrDisabled, source)
	}
	var cond condition
	if stored != nil {
		cond.since = stored.GeneratedAt
	}
	body, header, err := s.fetch(ctx, source, target, "application/xml", cond, s.cfg.MaxBytes)
	if err != nil {
		return nil, time.Time{}, "", err
	}
	if t, perr := http.ParseTime(header.Get("Last-Modified")); perr == nil {
		modified = t.UTC()
	}
	return body, modified, redacted(target), nil
}

// listGeneratedAt is when a registry file was last changed: what the server
// said, else the date the file carries in its updated element, else now. A
// date is a whole day, so it is only used when the server gave no time.
func listGeneratedAt(modified time.Time, updated string, now time.Time) time.Time {
	if !modified.IsZero() {
		return modified
	}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(updated)); err == nil {
		return t.UTC()
	}
	return now.UTC()
}
