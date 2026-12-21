package reference

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The 2026 round applications arrive as the CSV that ICANN's New gTLD
// Program site exports ("Download CSV" on entities.GTLDApplicationsPage),
// uploaded by an administrator: the site's robots.txt disallows the API
// behind it, so nothing here fetches (ADR 0027 decision 7). A fetcher can
// take the upload's place later by producing the same
// entities.GTLDApplicationSet.
//
// The export, as seen on 2026-12-20: UTF-8 with a byte order mark, CRLF
// line ends, a disclaimer on the first line, a blank line, then the header
// and one row per application.

// The columns this registry stores. A file without all of them is refused:
// it is not the export, or the export has changed and the parser has to.
const (
	applicationsFirstColumn = "Priority"

	colApplicationString    = "Primary String"
	colApplicationULabel    = "Primary String Unicode Label"
	colApplicationVariants  = "TLD Variants"
	colApplicationBrand     = "TLD Type: Brand"
	colApplicationCommunity = "TLD Type: Community"
	colApplicationGeoSelf   = "TLD Type: Geo (Self-Designated)"
	colApplicationGeo       = "TLD Type: Geo (String Review Confirmed)"
	colApplicationIDN       = "TLD Type: IDN"
	colApplicationID        = "Application ID"
	colApplicationApplicant = "Applicant Name"
	colApplicationType      = "Application Type"
	colApplicationStatus    = "Application Status"
	colApplicationStage     = "Application Processing Stage"
	colApplicationLocation  = "Location"
	colApplicationRegion    = "Region"

	// applicationsLabelPrefix marks the flag columns ("Label: Objection").
	// They are read by prefix and stored by name, so a label ICANN adds or
	// drops needs no change here.
	applicationsLabelPrefix = "Label:"
)

var applicationsColumns = []string{
	colApplicationString, colApplicationULabel, colApplicationVariants,
	colApplicationBrand, colApplicationCommunity, colApplicationGeoSelf, colApplicationGeo, colApplicationIDN,
	colApplicationID, colApplicationApplicant, colApplicationType, colApplicationStatus, colApplicationStage,
	colApplicationLocation, colApplicationRegion,
}

// ParseGTLDApplicationsCSV reads the site's CSV export. file is the
// uploaded file's name and now the upload time, which is the set's age.
//
// A file over entities.GTLDApplicationsUploadMax, one that is not UTF-8 CSV,
// one with no header row, one whose header lacks a stored column and one
// with no rows are refused whole, each with its own sentinel. A row that is
// not a valid application is left out and counted; a file that loses more
// rows than it keeps is refused.
func ParseGTLDApplicationsCSV(body []byte, file string, now time.Time) (*entities.GTLDApplicationSet, error) {
	if len(body) > entities.GTLDApplicationsUploadMax {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", entities.ErrReferenceUploadLarge, len(body), entities.GTLDApplicationsUploadMax)
	}
	body = bytes.TrimPrefix(body, utf8BOM)
	if !utf8.Valid(body) {
		return nil, fmt.Errorf("%w: the applications file is not UTF-8 text", entities.ErrReferenceMalformed)
	}
	r := csv.NewReader(bytes.NewReader(body))
	// The disclaimer is a row of one field, so rows differ in length; each
	// data row is checked against the header below.
	r.FieldsPerRecord = -1

	// The header is the first row that starts with the export's first
	// column, wherever the disclaimer above it ends.
	var header []string
	for header == nil {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: no row starts with %q", entities.ErrReferenceUploadNoHeader, applicationsFirstColumn)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: the applications file: %w", entities.ErrReferenceMalformed, err)
		}
		if len(row) > 1 && strings.TrimSpace(row[0]) == applicationsFirstColumn {
			header = row
		}
	}
	index := make(map[string]int, len(header))
	var labels []applicationsLabelColumn
	for i, name := range header {
		name = strings.TrimSpace(name)
		if name == "" {
			// A spreadsheet that re-saved the export can leave unnamed
			// columns; nothing is read from them.
			continue
		}
		if _, twice := index[name]; twice {
			return nil, fmt.Errorf("%w: the applications file has two %q columns", entities.ErrReferenceMalformed, name)
		}
		index[name] = i
		if label, ok := strings.CutPrefix(name, applicationsLabelPrefix); ok {
			if label = strings.TrimSpace(label); label != "" {
				labels = append(labels, applicationsLabelColumn{name: label, at: i})
			}
		}
	}
	var missing []string
	for _, name := range applicationsColumns {
		if _, ok := index[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: %s", entities.ErrReferenceUploadColumnsMissing, strings.Join(missing, ", "))
	}

	var (
		applications []entities.GTLDApplication
		problems     []string
		rejected     int
	)
	reject := func(line int, err error) {
		rejected++
		if len(problems) < applicationsProblemsKept {
			problems = append(problems, fmt.Sprintf("line %d: %s", line, err))
		}
	}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// A row the CSV reader cannot read leaves the rest unreadable
			// too: where the next row starts is no longer known.
			return nil, fmt.Errorf("%w: the applications file: %w", entities.ErrReferenceMalformed, err)
		}
		line, _ := r.FieldPos(0)
		if len(row) != len(header) {
			reject(line, fmt.Errorf("%d fields, the header has %d", len(row), len(header)))
			continue
		}
		a, err := applicationFromRow(row, index, labels)
		if err != nil {
			reject(line, err)
			continue
		}
		applications = append(applications, *a)
	}
	return entities.NewGTLDApplicationSet(applications, rejected, problems, file, now)
}

// applicationsProblemsKept is how many rejected rows are described.
const applicationsProblemsKept = 10

type applicationsLabelColumn struct {
	name string
	at   int
}

func applicationFromRow(row []string, index map[string]int, labels []applicationsLabelColumn) (*entities.GTLDApplication, error) {
	field := func(column string) string { return row[index[column]] }
	a := entities.GTLDApplication{
		ApplicationID:   field(colApplicationID),
		Name:            field(colApplicationString),
		ULabel:          field(colApplicationULabel),
		Applicant:       field(colApplicationApplicant),
		Type:            field(colApplicationType),
		Status:          field(colApplicationStatus),
		ProcessingStage: field(colApplicationStage),
		Location:        field(colApplicationLocation),
		Region:          field(colApplicationRegion),
	}
	var err error
	for column, flag := range map[string]*bool{
		colApplicationBrand: &a.Brand, colApplicationCommunity: &a.Community,
		colApplicationGeoSelf: &a.GeoSelfDesignated, colApplicationGeo: &a.GeoConfirmed, colApplicationIDN: &a.IDN,
	} {
		if *flag, err = applicationsFlag(column, field(column)); err != nil {
			return nil, err
		}
	}
	for _, label := range labels {
		set, err := applicationsFlag(applicationsLabelPrefix+" "+label.name, row[label.at])
		if err != nil {
			return nil, err
		}
		if set {
			a.Labels = append(a.Labels, label.name)
		}
	}
	if a.Variants, err = parseApplicationVariants(field(colApplicationVariants)); err != nil {
		return nil, err
	}
	return entities.NewGTLDApplication(a)
}

// applicationsFlag reads TRUE or FALSE, in any case. An empty cell is
// false; anything else is not a flag, and the row is not read as if it
// were.
func applicationsFlag(column, raw string) (bool, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "TRUE":
		return true, nil
	case "FALSE", "":
		return false, nil
	}
	return false, fmt.Errorf("%w: %s is %q, neither TRUE nor FALSE", entities.ErrReferenceEntryInvalid, column, raw)
}

// parseApplicationVariants reads the "TLD Variants" cell: each variant as
// its A-label followed by its U-label in brackets, "xn--3ds831g (在線)".
// Every row of the export seen so far has one variant at most; several are
// read when separated by a comma, a semicolon or a line break.
func parseApplicationVariants(raw string) ([]entities.GTLDApplicationVariant, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' })
	variants := make([]entities.GTLDApplicationVariant, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		v := entities.GTLDApplicationVariant{Name: part}
		if open := strings.IndexByte(part, '('); open >= 0 {
			if !strings.HasSuffix(part, ")") {
				return nil, fmt.Errorf("%w: variant %q", entities.ErrReferenceEntryInvalid, part)
			}
			v.Name, v.ULabel = strings.TrimSpace(part[:open]), strings.TrimSpace(part[open+1:len(part)-1])
		}
		variants = append(variants, v)
	}
	return variants, nil
}
