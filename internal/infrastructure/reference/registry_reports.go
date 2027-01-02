package reference

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistryReportsConfig is where ICANN publishes the monthly registry
// reports and how this installation asks for them (ADR 0029 decision 8).
// The values are deployment settings, read at the composition root (ADR
// 0018).
type RegistryReportsConfig struct {
	// BaseURL is the address the reports are under, without the
	// /{tld}/{tld}-{kind}-{YYYYMM}-en.csv a request adds. Empty means
	// the installation turned the source off.
	BaseURL string
	// Contact is how the publisher can reach whoever runs this
	// installation: an address or a URL, sent in the User-Agent. Empty
	// sends none.
	Contact string
	// Spacing is the time left between two requests. Less than
	// entities.RegistryReportFetchSpacing, zero included, means that
	// minimum: it can be raised and never lowered.
	Spacing time.Duration
	// Timeout bounds one download; zero means DefaultTimeout.
	Timeout time.Duration
}

// RequestGate lets one holder through at a time, among everything that
// shares it. The fetcher holds it from before a request until the spacing
// after it has passed, so a gate shared by several processes spaces the
// requests of all of them.
type RequestGate interface {
	// Acquire waits for the gate and returns what gives it back.
	Acquire(ctx context.Context) (release func(), err error)
}

// RegistryReports asks ICANN for monthly registry reports, one request at
// a time and never less than the crawl delay apart. It implements the
// application layer's registry report fetcher port.
type RegistryReports struct {
	cfg  RegistryReportsConfig
	base *url.URL
	http *http.Client
	now  func() time.Time
	wait func(ctx context.Context, d time.Duration) error
	// turn is held from before a request until the spacing after it has
	// passed: one request at a time in this process.
	turn chan struct{}
	// gate, when set, is held for as long: one request at a time among
	// the processes that share it.
	gate RequestGate
}

// RegistryReportsOption changes how the fetcher is built.
type RegistryReportsOption func(*RegistryReports)

// WithRegistryReportsGate shares the spacing with whoever else holds gate:
// the other workers of the installation.
func WithRegistryReportsGate(gate RequestGate) RegistryReportsOption {
	return func(f *RegistryReports) { f.gate = gate }
}

// WithRegistryReportsClock replaces the clock and the pause between two
// requests (tests).
func WithRegistryReportsClock(now func() time.Time, wait func(ctx context.Context, d time.Duration) error) RegistryReportsOption {
	return func(f *RegistryReports) { f.now, f.wait = now, wait }
}

// NewRegistryReports builds the fetcher; client may be nil for a default
// client with the configured timeout. Whatever the client, a redirect is
// followed by the fetcher itself and only on the host first asked (see
// get). A base address that is not an http or https URL
// turns the source off, as an empty one does.
func NewRegistryReports(cfg RegistryReportsConfig, client *http.Client, opts ...RegistryReportsOption) *RegistryReports {
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.Spacing < entities.RegistryReportFetchSpacing {
		cfg.Spacing = entities.RegistryReportFetchSpacing
	}
	if cfg.Spacing > entities.RegistryReportFetchSpacingMax {
		cfg.Spacing = entities.RegistryReportFetchSpacingMax
	}
	cfg.Contact = userAgentContact(cfg.Contact)
	if client == nil {
		client = &http.Client{Timeout: cfg.Timeout}
	}
	own := *client
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	f := &RegistryReports{cfg: cfg, http: &own, now: time.Now, wait: waitFor, turn: make(chan struct{}, 1)}
	if base, err := url.Parse(strings.TrimSpace(cfg.BaseURL)); err == nil && (base.Scheme == "http" || base.Scheme == "https") && base.Host != "" {
		f.base = base
	}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

func waitFor(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// userAgentContactMax bounds the contact sent in the User-Agent.
const userAgentContactMax = 200

// userAgentContact is the contact as a header can carry it, or empty: a
// value with a control character, a non-ASCII one or a parenthesis would
// break out of the comment it is sent in.
func userAgentContact(raw string) string {
	contact := strings.TrimSpace(raw)
	if contact == "" || len(contact) > userAgentContactMax {
		return ""
	}
	for _, c := range []byte(contact) {
		if c <= ' ' || c >= 0x7f || c == '(' || c == ')' || c == '\\' {
			return ""
		}
	}
	return contact
}

// Enabled reports whether the installation fetches the reports.
func (f *RegistryReports) Enabled() bool { return f.base != nil }

// Spacing is the time this fetcher leaves between two requests.
func (f *RegistryReports) Spacing() time.Duration { return f.cfg.Spacing }

// userAgent names the client and, when the installation set one, how to
// reach whoever runs it.
func (f *RegistryReports) userAgent() string {
	if f.cfg.Contact == "" {
		return userAgent
	}
	return userAgent + " (+" + f.cfg.Contact + ")"
}

// reportURL is where a TLD's report of one kind for a month is.
func (f *RegistryReports) reportURL(tld, kind string, month entities.ReportMonth) string {
	return f.base.JoinPath(tld, tld+"-"+kind+"-"+month.Compact()+"-en.csv").String()
}

// Fetch makes one request for the report a reference names and reads what
// it gets, with the parser of the reference's kind. See
// interfaces.RegistryReportFetcher for the errors.
func (f *RegistryReports) Fetch(ctx context.Context, ref entities.RegistryReportRef, registrar func(ianaID int) bool) (*entities.ReceivedRegistryReport, error) {
	if f.base == nil {
		return nil, fmt.Errorf("%w: registry reports", ErrDisabled)
	}
	name, err := entities.NormalizeReferenceTLDName(ref.TLD)
	if err != nil {
		return nil, err
	}
	kind, err := entities.ParseRegistryReportKind(ref.ReportKind())
	if err != nil {
		return nil, err
	}
	month := ref.Month
	if !month.Valid() {
		return nil, fmt.Errorf("%w: %s", entities.ErrReportMonthInvalid, month)
	}
	target := f.reportURL(name, kind, month)
	body, retrievedAt, err := f.spaced(ctx, target)
	if err != nil {
		return nil, err
	}
	if kind == entities.RegistryReportKindActivity {
		report, err := ParseRegistryActivity(body, name, month)
		if err != nil {
			return nil, err
		}
		return entities.NewReceivedRegistryActivityReport(report, body, redacted(target), retrievedAt, RegistryActivityParserVersion)
	}
	report, err := ParseRegistryTransactions(body, name, month, registrar)
	if err != nil {
		return nil, err
	}
	return entities.NewReceivedRegistryReport(report, body, redacted(target), retrievedAt, RegistryTransactionsParserVersion)
}

// spaced makes one request, alone and apart from the one before it: it
// takes this process's turn and the shared gate, makes the request, and
// gives both back only when the spacing has passed. The pause after the
// request is kept even when the caller has given up, since the next
// request, from here or from another worker, is let through by its end.
func (f *RegistryReports) spaced(ctx context.Context, target string) ([]byte, time.Time, error) {
	select {
	case f.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, time.Time{}, fmt.Errorf("%w: %w", ErrFetch, ctx.Err())
	}
	defer func() { <-f.turn }()
	if f.gate != nil {
		release, err := f.gate.Acquire(ctx)
		if err != nil {
			return nil, time.Time{}, fmt.Errorf("%w: waiting for the turn to ask: %w", ErrFetch, err)
		}
		defer release()
	}
	body, err := f.get(ctx, target)
	retrievedAt := f.now().UTC()
	// Nothing to do with an error here: the pause is not bound to the
	// caller's context, so it ends only when the time has passed.
	_ = f.wait(context.WithoutCancel(ctx), f.cfg.Spacing)
	return body, retrievedAt, err
}

// registryReportRedirectsMax is how many redirects one request for a report
// follows.
const registryReportRedirectsMax = 5

// get makes the request and returns the body as received, byte for byte:
// it is kept as the evidence for every number read from it.
//
// A redirect is followed only to the host first asked, port included, and
// always over the scheme first asked, whichever the redirect names. ICANN answers a month it does not have with
// a redirect to the same path under /en over plain http, which leads back
// to https and ends in a 404: followed over https that is the answer "not
// published", where refusing the redirect made every such month a failure.
// The hops of one request are not spaced: they are one answer.
func (f *RegistryReports) get(ctx context.Context, target string) ([]byte, error) {
	first, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	at := first
	for hops := 0; ; hops++ {
		body, next, err := f.getOnce(ctx, at)
		if err != nil || next == nil {
			return body, err
		}
		if hops == registryReportRedirectsMax {
			return nil, fmt.Errorf("%w: too many redirects from %s", ErrFetch, redacted(target))
		}
		if !strings.EqualFold(next.Host, first.Host) {
			return nil, fmt.Errorf("%w: redirect from %s to %s refused", ErrFetch, redacted(target), redacted(next.String()))
		}
		next.Scheme = first.Scheme
		at = next
	}
}

// getOnce makes one request. It returns the body of a 200, or where a
// redirect points.
func (f *RegistryReports) getOnce(ctx context.Context, at *url.URL) (body []byte, next *url.URL, err error) {
	target := at.String()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	req.Header.Set("Accept", "text/csv")
	req.Header.Set("User-Agent", f.userAgent())
	resp, err := f.http.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil, fmt.Errorf("%w: %s answered %s", entities.ErrRegistryReportNotPublished, redacted(target), resp.Status)
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		next, err := resp.Location()
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %s answered %s with no address to follow", ErrFetch, redacted(target), resp.Status)
		}
		return nil, next, nil
	default:
		return nil, nil, fmt.Errorf("%w: %s answered %s", ErrFetch, redacted(target), resp.Status)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, entities.RegistryReportMaxBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	if len(body) > entities.RegistryReportMaxBytes {
		return nil, nil, fmt.Errorf("%w: %s", ErrTooLarge, redacted(target))
	}
	return body, nil, nil
}
