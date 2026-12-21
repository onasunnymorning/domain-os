package reference

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// IANA's root data (ADR 0027): the list of delegated TLDs, the RDAP
// bootstrap file, and IANA's RDAP record of each TLD.

// FetchRootTLDList downloads and parses IANA's tlds-alpha-by-domain.txt.
// stored is what this installation holds of it, nil when nothing: with it,
// a list IANA has not regenerated since is entities.ErrReferenceNotModified.
func (s *Sources) FetchRootTLDList(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.RootTLDList, error) {
	body, err := s.get(ctx, entities.ReferenceSourceIANATLDs, "text/plain", stored)
	if err != nil {
		return nil, err
	}
	return ParseRootTLDList(body, redacted(s.cfg.RootTLDsURL), s.now())
}

// rootListUpdated finds when the list was generated in its first line:
// "# Version 2026121901, Last Updated Sun Dec 20 07:07:02 2026 UTC".
var rootListUpdated = regexp.MustCompile(`Last Updated\s+(.+?)\s*$`)

// ParseRootTLDList reads tlds-alpha-by-domain.txt: a comment line that says
// when the list was generated, then one TLD per line as an upper-case
// A-label. A line that is not a TLD is left out and counted; a list with no
// generation time, or that loses more lines than it keeps, is refused.
func ParseRootTLDList(body []byte, source string, now time.Time) (*entities.RootTLDList, error) {
	var generatedAt time.Time
	tlds := make([]entities.RootTLD, 0, 1600)
	rejected := 0
	lines := bufio.NewScanner(bytes.NewReader(body))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		switch {
		case line == "":
		case strings.HasPrefix(line, "#"):
			if m := rootListUpdated.FindStringSubmatch(line); m != nil && generatedAt.IsZero() {
				// The day of the month is padded with a space, not a zero.
				t, err := time.Parse("Mon Jan 2 15:04:05 2006 MST", strings.Join(strings.Fields(m[1]), " "))
				if err != nil {
					return nil, fmt.Errorf("%w: tlds-alpha-by-domain.txt: last updated %q", entities.ErrReferenceMalformed, m[1])
				}
				generatedAt = t.UTC()
			}
		default:
			// A line with anything but one label is not from this file: an
			// HTML error page must not become a list of TLDs.
			tld, err := entities.NewRootTLD(line)
			if err != nil || strings.ContainsAny(line, " \t<>") {
				rejected++
				continue
			}
			tlds = append(tlds, *tld)
		}
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("%w: tlds-alpha-by-domain.txt: %w", entities.ErrReferenceMalformed, err)
	}
	return entities.NewRootTLDList(tlds, rejected, generatedAt, source, now)
}

// RDAPBootstrapVersion is the version of the bootstrap file this parser
// reads (RFC 9224).
const RDAPBootstrapVersion = "1.0"

// rdapBootstrapFile is the RDAP bootstrap file for domains: each service is
// a pair, the TLDs it serves and its base URLs.
type rdapBootstrapFile struct {
	Version     string       `json:"version"`
	Publication string       `json:"publication"`
	Services    [][][]string `json:"services"`
}

// FetchRDAPBootstrap downloads and parses IANA's RDAP bootstrap file for
// domains, conditionally as FetchRootTLDList does.
func (s *Sources) FetchRDAPBootstrap(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.RDAPBootstrap, error) {
	body, err := s.get(ctx, entities.ReferenceSourceIANARDAPBootstrap, "application/json", stored)
	if err != nil {
		return nil, err
	}
	return ParseRDAPBootstrap(body, redacted(s.cfg.RDAPBootstrapURL), s.now())
}

// ParseRDAPBootstrap reads the bootstrap file. Each TLD gets the first
// https URL of its service, or the first URL when none is https. A TLD
// whose service has no usable URL is left out and counted; a file of
// another version or with no publication time is refused.
func ParseRDAPBootstrap(body []byte, source string, now time.Time) (*entities.RDAPBootstrap, error) {
	var file rdapBootstrapFile
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("%w: RDAP bootstrap file: %w", entities.ErrReferenceMalformed, err)
	}
	if file.Version != RDAPBootstrapVersion {
		return nil, fmt.Errorf("%w: RDAP bootstrap file version %q, this registry reads version %s", entities.ErrReferenceMalformed, file.Version, RDAPBootstrapVersion)
	}
	generatedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(file.Publication))
	if err != nil {
		return nil, fmt.Errorf("%w: RDAP bootstrap file publication %q", entities.ErrReferenceMalformed, file.Publication)
	}
	services := make([]entities.RDAPService, 0, 1400)
	rejected := 0
	for _, service := range file.Services {
		if len(service) != 2 {
			rejected++
			continue
		}
		base := ""
		for _, u := range service[1] {
			if strings.HasPrefix(strings.ToLower(u), "https://") {
				base = u
				break
			}
			if base == "" {
				base = u
			}
		}
		for _, name := range service[0] {
			svc, err := entities.NewRDAPService(name, base)
			if err != nil {
				rejected++
				continue
			}
			services = append(services, *svc)
		}
	}
	return entities.NewRDAPBootstrap(services, rejected, generatedAt, source, now)
}

// rootRDAPMaxBytes bounds one RDAP record; IANA's are a few kilobytes.
const rootRDAPMaxBytes int64 = 1 << 20

// rdapDomain is the part of an RDAP domain object (RFC 9083) that IANA's
// records of the root use.
type rdapDomain struct {
	ObjectClassName string `json:"objectClassName"`
	LDHName         string `json:"ldhName"`
	Nameservers     []struct {
		LDHName string `json:"ldhName"`
	} `json:"nameservers"`
	SecureDNS struct {
		DSData []struct {
			KeyTag     int    `json:"keyTag"`
			Algorithm  int    `json:"algorithm"`
			DigestType int    `json:"digestType"`
			Digest     string `json:"digest"`
		} `json:"dsData"`
	} `json:"secureDNS"`
	Entities []struct {
		Roles      []string        `json:"roles"`
		VCardArray json.RawMessage `json:"vcardArray"`
	} `json:"entities"`
	Events []struct {
		Action string `json:"eventAction"`
		Date   string `json:"eventDate"`
	} `json:"events"`
	Links []struct {
		Rel   string `json:"rel"`
		Href  string `json:"href"`
		Title string `json:"title"`
		Type  string `json:"type"`
	} `json:"links"`
}

// RootRDAPSource is where the walk's records come from, as the status shows
// it; empty when the source is off.
func (s *Sources) RootRDAPSource() string {
	if s.cfg.RootRDAPURL == "" {
		return ""
	}
	return redacted(s.cfg.RootRDAPURL)
}

// FetchRootTLDRecord asks IANA's RDAP service for one TLD's record. It is
// one request; the caller paces them.
func (s *Sources) FetchRootTLDRecord(ctx context.Context, name string) (*entities.RootTLDRecord, error) {
	base := s.cfg.RootRDAPURL
	if base == "" {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, entities.ReferenceSourceIANARDAP)
	}
	label, err := entities.NormalizeReferenceTLDName(name)
	if err != nil {
		return nil, err
	}
	// The record's path is joined onto the base URL's path, so a base URL
	// with a query string (a mirror's key) keeps it.
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("%w: the RDAP base URL cannot be parsed", ErrFetch)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/domain/" + label
	u.RawPath = ""
	body, err := s.download(ctx, entities.ReferenceSourceIANARDAP, u.String(), "application/rdap+json", time.Time{}, min(s.cfg.MaxBytes, rootRDAPMaxBytes))
	if err != nil {
		return nil, err
	}
	return ParseRootTLDRecord(body, label, s.now())
}

// ParseRootTLDRecord reads IANA's RDAP record of a TLD. An answer that is
// not a domain object, or is one for another name, is refused.
func ParseRootTLDRecord(body []byte, name string, now time.Time) (*entities.RootTLDRecord, error) {
	var d rdapDomain
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, fmt.Errorf("%w: RDAP record of %s: %w", entities.ErrReferenceMalformed, name, err)
	}
	if d.ObjectClassName != "domain" || !strings.EqualFold(strings.Trim(d.LDHName, "."), name) {
		return nil, fmt.Errorf("%w: RDAP record of %s is a %q named %q", entities.ErrReferenceMalformed, name, d.ObjectClassName, d.LDHName)
	}
	record := entities.RootTLDRecord{Name: name, FetchedAt: now}
	for _, ns := range d.Nameservers {
		record.Nameservers = append(record.Nameservers, ns.LDHName)
	}
	for _, ds := range d.SecureDNS.DSData {
		record.DSRecords = append(record.DSRecords, entities.RootDSRecord{KeyTag: ds.KeyTag, Algorithm: ds.Algorithm, DigestType: ds.DigestType, Digest: ds.Digest})
	}
	for _, e := range d.Entities {
		card := readVCard(e.VCardArray)
		for _, role := range e.Roles {
			switch role {
			case "registrant":
				// The manager is an organisation and has no other name.
				if record.Manager == "" {
					record.Manager = firstOf(card.org, card.fn)
				}
			case "administrative":
				if record.Administrative == nil {
					record.Administrative = card.contact()
				}
			case "technical":
				if record.Technical == nil {
					record.Technical = card.contact()
				}
			}
		}
	}
	for _, ev := range d.Events {
		if ev.Action != "registration" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, ev.Date); err == nil {
			t = t.UTC()
			record.RegisteredOn = &t
		}
	}
	for _, l := range d.Links {
		// IANA links the registry's own site as "related", titled
		// "Registration URL"; the notices' links are not in this list.
		if l.Rel == "related" && (l.Title == "Registration URL" || l.Type == "text/html") {
			record.RegistryURL = l.Href
			break
		}
	}
	return entities.NewRootTLDRecord(record)
}

// vcard is what a jCard (RFC 7095) says that a root contact keeps.
type vcard struct{ fn, org, email, phone string }

func (c vcard) contact() *entities.RootTLDContact {
	return &entities.RootTLDContact{Name: c.fn, Organisation: c.org, Email: c.email, Phone: c.phone}
}

func firstOf(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// readVCard reads a vcardArray: ["vcard", [[name, parameters, type, value],
// ...]]. What does not have that shape is skipped. The phone is the first
// number that is not a fax.
func readVCard(raw json.RawMessage) vcard {
	var c vcard
	var array []json.RawMessage
	if err := json.Unmarshal(raw, &array); err != nil || len(array) < 2 {
		return c
	}
	var properties [][]json.RawMessage
	if err := json.Unmarshal(array[1], &properties); err != nil {
		return c
	}
	for _, p := range properties {
		if len(p) < 4 {
			continue
		}
		var name string
		if err := json.Unmarshal(p[0], &name); err != nil {
			continue
		}
		value := vcardText(p[3])
		switch strings.ToLower(name) {
		case "fn":
			c.fn = firstOf(c.fn, value)
		case "org":
			c.org = firstOf(c.org, value)
		case "email":
			c.email = firstOf(c.email, value)
		case "tel":
			if !strings.Contains(strings.ToLower(string(p[1])), `"fax"`) {
				c.phone = firstOf(c.phone, strings.TrimPrefix(value, "tel:"))
			}
		}
	}
	return c
}

// vcardText is a property's value as text: a string, or the first of a
// list of strings (a structured org).
func vcardText(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		return list[0]
	}
	return ""
}
