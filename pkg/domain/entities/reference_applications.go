package entities

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// The 2026 round of new gTLD applications (ADR 0027): the strings applied
// for and who applied for them, as ICANN shows them on its New gTLD Program
// site. The site offers no file and disallows automated access to its API,
// so the registry never fetches it: an administrator downloads the site's
// CSV export and uploads it. Like every reference source it suggests and
// never decides.

const (
	// ReferenceSourceICANNGTLDApplications is ICANN's list of 2026 round
	// applications, uploaded as the CSV its site exports.
	ReferenceSourceICANNGTLDApplications = "icann-gtld-applications"
	// GTLDApplicationsPage is where an administrator downloads the CSV.
	GTLDApplicationsPage = "https://newgtldprogram-aps.icann.org/applications"
	// GTLDApplicationsUploadMax bounds an uploaded export, in bytes. The
	// export of 2026-12-20 is under 1 MB with 2,783 applications.
	GTLDApplicationsUploadMax = 8 << 20
	// GTLDApplicationStatusActive is the status of an application still in
	// the round. Suggestions are made from these only; an application with
	// any other status (Withdrawn, Deactivated, or one ICANN adds later) is
	// history.
	GTLDApplicationStatusActive = "Active"
)

// ReferenceSourceUploaded reports whether a source is uploaded by an
// administrator instead of fetched (ADR 0027 decision 7). No refresh
// touches such a source, and no setting turns it off: it makes no outbound
// request.
func ReferenceSourceUploaded(source string) bool {
	return source == ReferenceSourceICANNGTLDApplications
}

var (
	// ErrReferenceUploadLarge refuses an upload over the source's limit.
	ErrReferenceUploadLarge = errors.New("the uploaded reference data file is larger than the limit")
	// ErrReferenceUploadNoHeader refuses a file in which no header row was
	// found: it is not the publisher's export.
	ErrReferenceUploadNoHeader = errors.New("the uploaded reference data file has no header row")
	// ErrReferenceUploadColumnsMissing refuses a file whose header lacks a
	// column this registry stores.
	ErrReferenceUploadColumnsMissing = errors.New("the uploaded reference data file lacks a required column")
	// ErrReferenceUploadEmpty refuses a file with a header and no records:
	// storing it would replace everything stored with nothing.
	ErrReferenceUploadEmpty = errors.New("the uploaded reference data file has no records")
)

// What an application may hold. A row past these is left out and counted.
const (
	gtldApplicationIDMax       = 32
	gtldApplicationTextMax     = 255
	gtldApplicationWordMax     = 64
	gtldApplicationVariantsMax = 16
	gtldApplicationLabelsMax   = 64
	// gtldApplicationProblemsMax is how many rejected rows a set describes;
	// the rest are only counted.
	gtldApplicationProblemsMax = 10
	referenceFileNameMax       = 200
)

// GTLDApplicationVariant is a variant of an applied-for IDN string.
type GTLDApplicationVariant struct {
	// Name is the variant as an A-label.
	Name string `json:"name"`
	// ULabel is its Unicode form.
	ULabel string `json:"uLabel,omitempty"`
}

// GTLDApplication is one application of the 2026 round: one applicant
// applying for one string. A string can have many, and an applicant's
// replacement string is an application of its own.
type GTLDApplication struct {
	// ApplicationID is ICANN's identifier, unique in the round.
	ApplicationID string `json:"applicationId"`
	// Name is the applied-for string as an A-label, lower-case.
	Name string `json:"name"`
	// ULabel is the Unicode form of an IDN string, empty otherwise.
	ULabel string `json:"uLabel,omitempty"`
	// Variants are the variants applied for with the string.
	Variants []GTLDApplicationVariant `json:"variants"`
	// The five "TLD Type" flags of the export.
	Brand             bool `json:"brand"`
	Community         bool `json:"community"`
	GeoSelfDesignated bool `json:"geoSelfDesignated"`
	GeoConfirmed      bool `json:"geoConfirmed"`
	IDN               bool `json:"idn"`
	// Applicant is the applicant's name as ICANN writes it.
	Applicant string `json:"applicant"`
	// Type is the application type ("New gTLD", "Replacement String", ...),
	// kept as ICANN writes it: the list is ICANN's and may grow.
	Type string `json:"type,omitempty"`
	// Status is the application status ("Active", "Withdrawn",
	// "Deactivated", ...), kept as ICANN writes it.
	Status          string `json:"status"`
	ProcessingStage string `json:"processingStage,omitempty"`
	// Location is the applicant's country, as a two-letter code; whatever
	// else the export holds there is left out.
	Location string `json:"location,omitempty"`
	// Region is ICANN's region for the applicant (EUR, NA, AP, AF, LAC).
	Region string `json:"region,omitempty"`
	// Labels are the names of the export's "Label:" columns that are true
	// for this application ("Change Request", "Applicant Support", ...),
	// sorted. They are stored as names so a label ICANN adds needs no
	// change here.
	Labels []string `json:"labels"`
}

// NewGTLDApplication validates and normalises one application (INV-08). The
// ID, the string, the applicant and the status are required; the string
// must be one DNS label, and so must every variant. Text is trimmed, an IDN
// string with no U-label gets the one its A-label decodes to, labels are
// sorted and listed once, a U-label that is not the string in Unicode is
// replaced by the one the A-label decodes to, and a location that is not a
// two-letter code is dropped, not refused.
func NewGTLDApplication(a GTLDApplication) (*GTLDApplication, error) {
	a.ApplicationID = strings.TrimSpace(a.ApplicationID)
	if a.ApplicationID == "" {
		return nil, fmt.Errorf("%w: an application with no ID", ErrReferenceEntryInvalid)
	}
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: application %s: %s", ErrReferenceEntryInvalid, a.ApplicationID, fmt.Sprintf(format, args...))
	}
	if len(a.ApplicationID) > gtldApplicationIDMax || strings.IndexFunc(a.ApplicationID, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, fmt.Errorf("%w: %q is not an application ID", ErrReferenceEntryInvalid, a.ApplicationID)
	}
	name, err := NormalizeReferenceTLDName(a.Name)
	if err != nil {
		return nil, invalid("%s", err)
	}
	a.Name = name
	a.ULabel = referenceULabel(name, a.ULabel)

	variants := make([]GTLDApplicationVariant, 0, len(a.Variants))
	seen := map[string]bool{name: true}
	for _, v := range a.Variants {
		vn, err := NormalizeReferenceTLDName(v.Name)
		if err != nil {
			return nil, invalid("variant: %s", err)
		}
		if seen[vn] {
			continue
		}
		seen[vn] = true
		variants = append(variants, GTLDApplicationVariant{Name: vn, ULabel: referenceULabel(vn, v.ULabel)})
	}
	if len(variants) > gtldApplicationVariantsMax {
		return nil, invalid("%d variants, more than this registry stores", len(variants))
	}
	sort.Slice(variants, func(i, j int) bool { return variants[i].Name < variants[j].Name })
	a.Variants = variants

	a.Applicant = referenceLine(a.Applicant)
	a.Type = referenceLine(a.Type)
	a.Status = referenceLine(a.Status)
	a.ProcessingStage = referenceLine(a.ProcessingStage)
	a.Region = strings.ToUpper(strings.TrimSpace(a.Region))
	if a.Applicant == "" {
		return nil, invalid("no applicant")
	}
	if a.Status == "" {
		return nil, invalid("no status")
	}
	a.Location = strings.ToUpper(strings.TrimSpace(a.Location))
	if len(a.Location) != 2 || a.Location[0] < 'A' || a.Location[0] > 'Z' || a.Location[1] < 'A' || a.Location[1] > 'Z' {
		a.Location = ""
	}

	labels := make([]string, 0, len(a.Labels))
	listed := map[string]bool{}
	for _, l := range a.Labels {
		l = referenceLine(l)
		if l == "" || listed[l] {
			continue
		}
		if len(l) > gtldApplicationWordMax {
			return nil, invalid("a label is longer than this registry stores")
		}
		if strings.IndexFunc(l, unicode.IsControl) >= 0 {
			return nil, invalid("a label holds a control character")
		}
		listed[l] = true
		labels = append(labels, l)
	}
	if len(labels) > gtldApplicationLabelsMax {
		return nil, invalid("%d labels, more than this registry stores", len(labels))
	}
	sort.Strings(labels)
	a.Labels = labels

	if len(a.Applicant) > gtldApplicationTextMax || len(a.ULabel) > gtldApplicationTextMax ||
		len(a.Type) > gtldApplicationWordMax || len(a.Status) > gtldApplicationWordMax ||
		len(a.ProcessingStage) > gtldApplicationWordMax || len(a.Region) > gtldApplicationWordMax {
		return nil, invalid("a field is longer than this registry stores")
	}
	for _, text := range []string{a.Applicant, a.Type, a.Status, a.ProcessingStage, a.Region} {
		if !utf8.ValidString(text) || strings.IndexFunc(text, unicode.IsControl) >= 0 {
			return nil, invalid("a field holds a control character")
		}
	}
	return &a, nil
}

// referenceULabel is the U-label to store for an A-label: the one given,
// when it is that name in Unicode, and otherwise the one an IDN name
// decodes to; empty for a name that is not an IDN. A given U-label that is
// some other name is not kept: it would be shown beside a string it does
// not belong to.
func referenceULabel(name, given string) string {
	given = strings.TrimSpace(given)
	if given != "" && given != name {
		if ascii, err := idna.Lookup.ToASCII(strings.ToLower(given)); err == nil && ascii == name {
			return given
		}
	}
	if strings.HasPrefix(name, "xn--") {
		if u, err := idna.ToUnicode(name); err == nil && u != name {
			return u
		}
	}
	return ""
}

// referenceLine is a text cell as one line: trimmed, with a line break or a
// tab inside it, and any run of spaces, read as one space. An export that
// wraps a long name does not lose the row for it.
func referenceLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// Active reports whether the application is still in the round. Only these
// feed a suggestion.
func (a GTLDApplication) Active() bool { return a.Status == GTLDApplicationStatusActive }

// GTLDApplicationSet is one uploaded export: the applications, when it was
// uploaded and under which file name.
type GTLDApplicationSet struct {
	Applications []GTLDApplication
	// UploadedAt is the set's age: the export says nothing about when ICANN
	// generated it, so the upload is the only time known.
	UploadedAt time.Time
	// File is the uploaded file's name, shown as where the set came from.
	File string
	// Rejected counts the rows left out because they were not valid, and
	// Problems says why for the first few.
	Rejected int
	Problems []string
}

// NewGTLDApplicationSet builds the set from applications already validated.
// It refuses a set with no applications (entities.ErrReferenceUploadEmpty),
// one that lost more rows than it kept, and one that lists an application
// ID twice. The applications are sorted by string, then by ID.
func NewGTLDApplicationSet(applications []GTLDApplication, rejected int, problems []string, file string, now time.Time) (*GTLDApplicationSet, error) {
	if len(applications) == 0 && rejected == 0 {
		return nil, ErrReferenceUploadEmpty
	}
	if rejected > len(applications) {
		return nil, fmt.Errorf("%w: %d rejected, %d kept%s", ErrReferenceEntriesRejects, rejected, len(applications), firstProblem(problems))
	}
	sorted := make([]GTLDApplication, len(applications))
	copy(sorted, applications)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Name != sorted[j].Name {
			return sorted[i].Name < sorted[j].Name
		}
		return sorted[i].ApplicationID < sorted[j].ApplicationID
	})
	ids := make(map[string]bool, len(sorted))
	for _, a := range sorted {
		if ids[a.ApplicationID] {
			return nil, fmt.Errorf("%w: application %s is listed twice", ErrReferenceMalformed, a.ApplicationID)
		}
		ids[a.ApplicationID] = true
	}
	if len(problems) > gtldApplicationProblemsMax {
		problems = problems[:gtldApplicationProblemsMax]
	}
	return &GTLDApplicationSet{Applications: sorted, UploadedAt: now.UTC(), File: ReferenceFileName(file), Rejected: rejected, Problems: problems}, nil
}

func firstProblem(problems []string) string {
	if len(problems) == 0 {
		return ""
	}
	return "; the first: " + problems[0]
}

// ReferenceFileName is an uploaded file's name as it is stored and shown:
// its last path element, without control characters, cut to a length the
// header row holds. Empty when nothing usable is left.
func ReferenceFileName(raw string) string {
	name := path.Base(strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/"))
	if name == "." || name == "/" {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	for len(name) > referenceFileNameMax {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

// Status is the set's freshness as it would be stored. The upload time
// stands for both times, and the URL says it was an upload and of which
// file.
func (s *GTLDApplicationSet) Status() ReferenceSetStatus {
	return ReferenceSetStatus{
		Source: ReferenceSourceICANNGTLDApplications, GeneratedAt: s.UploadedAt, FetchedAt: s.UploadedAt,
		URL: "upload:" + s.File, Entries: len(s.Applications), Rejected: s.Rejected,
	}
}

// ReferenceOperatorApplication is an applicant's active application as the
// operator search carries it.
type ReferenceOperatorApplication struct {
	ApplicationID string `json:"applicationId"`
	// Name is the applied-for string as an A-label.
	Name   string `json:"name"`
	ULabel string `json:"uLabel,omitempty"`
}
