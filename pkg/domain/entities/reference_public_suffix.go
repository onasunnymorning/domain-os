package entities

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

// The Public Suffix List (ADR 0027): the names under which the public can
// register, second-level zones such as co.uk and com.au included. It is the
// one reference source that is not an authority's: volunteers maintain it at
// publicsuffix.org, and registries ask for their zones to be added. It is
// stored and shown as a community list and never as the word of ICANN, IANA
// or a registry.

// ReferenceSourcePublicSuffixList is the Public Suffix List's ICANN section.
// The private section (github.io and the like) is not registry data and is
// not kept.
const ReferenceSourcePublicSuffixList = "public-suffix-list"

// The markers that delimit the ICANN section of the list. The section is
// found by them and never by a line number.
const (
	PublicSuffixICANNBegin = "// ===BEGIN ICANN DOMAINS==="
	PublicSuffixICANNEnd   = "// ===END ICANN DOMAINS==="
)

var (
	// ErrPublicSuffixListNoSection refuses a file in which the ICANN section
	// cannot be found: a marker is missing (a download cut short has the
	// first and not the second), repeated or out of order.
	ErrPublicSuffixListNoSection = errors.New("the Public Suffix List has no ICANN section between its markers")
	// ErrPublicSuffixListEmpty refuses a list whose ICANN section holds no
	// rule: it would replace everything stored with nothing.
	ErrPublicSuffixListEmpty = errors.New("the Public Suffix List's ICANN section has no rules")
	// ErrReferenceAskedToday says why a source that is asked no more than
	// once a day (ReferenceSourceDaily) is left alone after its request
	// today failed: it is not asked again until tomorrow. A refresh reports
	// it on the source, which is skipped; it does not fail the run.
	ErrReferenceAskedToday = errors.New("the reference data source was already asked today")
)

// ReferenceSourceDaily reports whether a source's publisher asks to be
// fetched no more than once a day. A refresh leaves such a source alone when
// it was already asked on the same day (ReferenceAskedOnDay), whoever
// started the refresh. ICANN's list of accredited registrars is one too: its
// site builds the export for each request, so nothing says whether it
// changed, and a day is as often as the list is worth asking for.
func ReferenceSourceDaily(source string) bool {
	return source == ReferenceSourcePublicSuffixList || source == ReferenceSourceICANNRegistrars
}

// ReferenceSourceFailureUsesDay reports whether a request to a once-a-day
// source that failed still counts as the day's one request. It does for the
// Public Suffix List, whose maintainers ask for no more than one request a
// day whatever comes of it. It does not for ICANN's list of accredited
// registrars: the once a day there is this registry's own economy, ICANN's
// site does answer 502 now and then, and a list that failed to arrive is
// worth asking for again.
func ReferenceSourceFailureUsesDay(source string) bool {
	return source == ReferenceSourcePublicSuffixList
}

// ReferenceAskedOnDay reports whether asked falls on the same UTC calendar
// day as now. A day is a calendar day so that a daily schedule always gets
// its one request, whatever second of the day it fires on.
func ReferenceAskedOnDay(asked, now time.Time) bool {
	if asked.IsZero() {
		return false
	}
	ay, am, ad := asked.UTC().Date()
	ny, nm, nd := now.UTC().Date()
	return ay == ny && am == nm && ad == nd
}

// PublicSuffixKind is the kind of a rule of the list.
type PublicSuffixKind string

const (
	// PublicSuffixNormal is a rule that names a suffix: co.uk.
	PublicSuffixNormal PublicSuffixKind = "normal"
	// PublicSuffixWildcard is a rule for every name directly below one:
	// *.ck makes every second-level name under ck a suffix.
	PublicSuffixWildcard PublicSuffixKind = "wildcard"
	// PublicSuffixException takes one name out of a wildcard: !www.ck is not
	// a suffix although *.ck says every name under ck is.
	PublicSuffixException PublicSuffixKind = "exception"
)

const (
	// publicSuffixCommentMax bounds the heading kept with a rule, in bytes.
	publicSuffixCommentMax = 1000
	// PublicSuffixZonesMax bounds the zones a lookup returns for one TLD.
	// The longest list on 2026-12-21 is no's, 717.
	PublicSuffixZonesMax = 2000
)

// PublicSuffix is one rule of the Public Suffix List's ICANN section.
type PublicSuffix struct {
	// Rule is the rule as the list writes it, with the name as an A-label:
	// co.uk, *.ck, !www.ck. It identifies the rule.
	Rule string `json:"rule"`
	// Suffix is the name the rule is about, as an A-label, lower-case and
	// without the wildcard or exception marker: co.uk, ck, www.ck.
	Suffix string `json:"suffix"`
	// ULabel is the Unicode form of Suffix when it has one, as the list
	// writes it; empty for a name that is all ASCII.
	ULabel string `json:"uLabel,omitempty"`
	// TLD is the top-level domain the suffix is under: its last label.
	TLD  string           `json:"tld"`
	Kind PublicSuffixKind `json:"kind"`
	// Comment is the comment heading the rule's block in the list, one line
	// per line: usually the registry's name and where its policy is. The
	// lines that say who submitted or confirmed the block, and any line with
	// an email address in it, are left out.
	Comment string `json:"comment,omitempty"`
}

// NewPublicSuffix validates and normalises one rule of the list (INV-08).
// rule is the rule as listed: a name in ASCII or Unicode, with "*." before
// it for a wildcard or "!" for an exception. heading is the comment lines
// heading its block, without their "//". The name must be a domain name of
// valid labels; a wildcard anywhere but in front, and an exception for a
// top-level name, are refused.
func NewPublicSuffix(rule string, heading []string) (*PublicSuffix, error) {
	raw := strings.TrimSpace(rule)
	refuse := func(why string) (*PublicSuffix, error) {
		return nil, fmt.Errorf("%w: public suffix rule %q: %s", ErrReferenceEntryInvalid, rule, why)
	}
	p := &PublicSuffix{Kind: PublicSuffixNormal}
	name, marker := raw, ""
	switch {
	case strings.HasPrefix(raw, "!"):
		p.Kind, marker, name = PublicSuffixException, "!", raw[1:]
	case strings.HasPrefix(raw, "*."):
		p.Kind, marker, name = PublicSuffixWildcard, "*.", raw[2:]
	}
	if name == "" || strings.ContainsAny(name, "*!/ \t") || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return refuse("not a domain name")
	}
	suffix, err := NormalizeReferenceDomainName(name)
	if err != nil {
		return refuse(err.Error())
	}
	labels := strings.Split(suffix, ".")
	if p.Kind == PublicSuffixException && len(labels) < 2 {
		return refuse("an exception needs a name below a top-level domain")
	}
	p.Suffix, p.TLD, p.Rule = suffix, labels[len(labels)-1], marker+suffix
	if u := strings.ToLower(name); u != suffix {
		// Listed in Unicode: that form is kept as the list writes it.
		p.ULabel = u
	} else if strings.Contains(suffix, "xn--") {
		if u, err := idna.ToUnicode(suffix); err == nil && u != suffix {
			p.ULabel = u
		}
	}
	p.Comment = publicSuffixComment(heading)
	return p, nil
}

// publicSuffixEmail finds an email address in a line of a heading.
var publicSuffixEmail = regexp.MustCompile(`[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+`)

// publicSuffixComment joins the lines of a block's heading. A line that says
// who submitted or confirmed the block says nothing about the zone, and a
// line with an email address in it names a person, often a volunteer or a
// registry's employee: neither is kept. The comment is cut at a line end
// once it is longer than this registry stores.
func publicSuffixComment(heading []string) string {
	var b strings.Builder
	for _, line := range heading {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		if line == "" || strings.HasPrefix(lower, "submitted by") || strings.HasPrefix(lower, "confirmed by") || publicSuffixEmail.MatchString(line) {
			continue
		}
		if b.Len()+len(line)+1 > publicSuffixCommentMax {
			break
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	return b.String()
}

// Labels is how many labels the suffix has: 1 for a top-level domain, 2 for
// a second-level zone.
func (p PublicSuffix) Labels() int {
	return strings.Count(p.Suffix, ".") + 1
}

// NormalizeReferenceDomainName turns a name a caller or a publisher wrote
// into the A-label form the reference tables are keyed by, as
// NormalizeReferenceTLDName does for one label: trimmed, without a leading
// or trailing dot, lower-case, converted from Unicode. It takes a name of
// one label or more, so a second-level zone such as co.uk passes.
func NormalizeReferenceDomainName(raw string) (string, error) {
	name := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "."))
	if name == "" {
		return "", fmt.Errorf("%w: empty name", ErrReferenceEntryInvalid)
	}
	ascii, err := idna.Lookup.ToASCII(name)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", ErrReferenceEntryInvalid, raw, err)
	}
	if len(ascii) > 253 {
		return "", fmt.Errorf("%w: %q is longer than a domain name", ErrReferenceEntryInvalid, raw)
	}
	for _, label := range strings.Split(ascii, ".") {
		if label == "" || len(label) > 63 {
			return "", fmt.Errorf("%w: %q is not a domain name", ErrReferenceEntryInvalid, raw)
		}
	}
	return ascii, nil
}

// PublicSuffixSet is the ICANN section of the list as fetched.
type PublicSuffixSet struct {
	Suffixes []PublicSuffix
	// GeneratedAt is the list's own VERSION time, or the fetch time for a
	// list that states none.
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
	// ETag is the validator the publisher's server gave with the file, sent
	// back with the next request so an unchanged list is not downloaded
	// again.
	ETag string
	// Rejected counts the rules left out: not valid, or listed twice.
	Rejected int
}

// NewPublicSuffixSet builds the set from rules already validated. It refuses
// a set with no rules (ErrPublicSuffixListEmpty) and one that lost more
// rules than it kept. A rule listed twice is kept once and counted as
// rejected: the list is maintained by hand, and one repeated line must not
// cost the whole refresh. The rules are sorted by suffix. A zero generatedAt
// means the list states no version: the fetch time stands for it.
func NewPublicSuffixSet(suffixes []PublicSuffix, rejected int, generatedAt time.Time, url, etag string, now time.Time) (*PublicSuffixSet, error) {
	sorted := make([]PublicSuffix, 0, len(suffixes))
	seen := make(map[string]bool, len(suffixes))
	for _, p := range suffixes {
		if seen[p.Rule] {
			rejected++
			continue
		}
		seen[p.Rule] = true
		sorted = append(sorted, p)
	}
	if len(sorted) == 0 {
		return nil, ErrPublicSuffixListEmpty
	}
	if rejected > len(sorted) {
		return nil, fmt.Errorf("%w: the Public Suffix List: %d rejected, %d kept", ErrReferenceEntriesRejects, rejected, len(sorted))
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Suffix != sorted[j].Suffix {
			return sorted[i].Suffix < sorted[j].Suffix
		}
		return sorted[i].Rule < sorted[j].Rule
	})
	if generatedAt.IsZero() {
		generatedAt = now
	}
	return &PublicSuffixSet{Suffixes: sorted, GeneratedAt: generatedAt.UTC(), FetchedAt: now.UTC(), URL: url, ETag: referenceETag(etag), Rejected: rejected}, nil
}

// referenceETag is an entity tag as it may be stored and sent back: what the
// server gave, or nothing when it is not a short line of printable ASCII.
func referenceETag(etag string) string {
	etag = strings.TrimSpace(etag)
	if len(etag) > 255 {
		return ""
	}
	for _, c := range etag {
		if c < 0x20 || c > 0x7e {
			return ""
		}
	}
	return etag
}

// Status is the set's freshness as it would be stored.
func (s *PublicSuffixSet) Status() ReferenceSetStatus {
	return ReferenceSetStatus{Source: ReferenceSourcePublicSuffixList, GeneratedAt: s.GeneratedAt, FetchedAt: s.FetchedAt, URL: s.URL, Entries: len(s.Suffixes), Rejected: s.Rejected, ETag: s.ETag}
}

// PublicSuffixFacts is what the Public Suffix List says about one name.
type PublicSuffixFacts struct {
	// Listed is true when the list has the name as a suffix: by a rule that
	// names it, or by the wildcard of the name above it, and with no
	// exception taking it out. A wildcard of the name's own (*.ck for ck) is
	// about the names below it and does not list the name itself.
	Listed bool `json:"listed"`
	// Rules are the rules about the name: its own, whatever their kind, and
	// the wildcard of the name above it when there is one. Empty for a name
	// the list does not mention.
	Rules []PublicSuffix `json:"rules"`
	// Zones are the second-level zones the list has under a top-level
	// domain, by name, without their comments. Empty for a name that is not
	// top-level and for a TLD with none. A TLD whose own rule is a wildcard
	// has every second-level name as a zone, and none is listed here.
	Zones []PublicSuffix `json:"zones"`
}

// NewPublicSuffixFacts reads the list's answer for name (an A-label, as
// NormalizeReferenceDomainName returns it) out of candidate rules: those
// about the name itself and those about the name above it. Rules about
// anything else are ignored. zones are the second-level zones under the
// name when it is top-level.
func NewPublicSuffixFacts(name string, candidates, zones []PublicSuffix) *PublicSuffixFacts {
	parent := ""
	if dot := strings.Index(name, "."); dot >= 0 {
		parent = name[dot+1:]
	}
	facts := &PublicSuffixFacts{Rules: []PublicSuffix{}, Zones: []PublicSuffix{}}
	listed, excepted := false, false
	for _, r := range candidates {
		switch {
		case r.Suffix == name:
			facts.Rules = append(facts.Rules, r)
			// The name's own wildcard is about the names below it.
			listed = listed || r.Kind == PublicSuffixNormal
			excepted = excepted || r.Kind == PublicSuffixException
		case parent != "" && r.Suffix == parent && r.Kind == PublicSuffixWildcard:
			facts.Rules = append(facts.Rules, r)
			listed = true
		}
	}
	facts.Listed = listed && !excepted
	for _, z := range zones {
		z.Comment = ""
		facts.Zones = append(facts.Zones, z)
	}
	return facts
}
