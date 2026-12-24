package reference

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ICANN's list of accredited registrars (ADR 0027), as the CSV its site
// exports ("Download CSV" on the list's page). The site's robots.txt
// disallows nothing and asks for ten seconds between requests; this is one
// request, and the reference service asks no more than once a day
// (entities.ReferenceSourceDaily).
//
// The export, as seen on 2026-12-24: UTF-8 with a byte order mark, every
// text field quoted, a header and one row per accredited registrar (3,330
// of them). The site builds it for each request: the response carries no
// Last-Modified and no entity tag, so the request is never conditional and
// the list's age is the fetch time.

// The columns of the export. A file without all of them is refused: it is
// not the export, or the export has changed and the parser has to.
const (
	colRegistrarName    = "Registrar Name"
	colRegistrarGurID   = "IANA Number"
	colRegistrarCountry = "Country/Territory"
	colRegistrarContact = "Public Contact"
	colRegistrarLink    = "Link"
)

var accreditedRegistrarColumns = []string{colRegistrarName, colRegistrarGurID, colRegistrarCountry, colRegistrarContact, colRegistrarLink}

// FetchAccreditedRegistrars downloads and parses ICANN's list of accredited
// registrars. One request: the caller keeps the once-a-day rule.
func (s *Sources) FetchAccreditedRegistrars(ctx context.Context) (*entities.AccreditedRegistrarSet, error) {
	const source = entities.ReferenceSourceICANNRegistrars
	target := s.url(source)
	if target == "" {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, source)
	}
	body, _, err := s.fetch(ctx, source, target, "text/csv", condition{}, s.cfg.MaxBytes)
	if err != nil {
		return nil, err
	}
	return ParseAccreditedRegistrarsCSV(body, redacted(target), s.now())
}

// ParseAccreditedRegistrarsCSV reads the site's CSV export. source is where
// it was fetched, as a status shows it, and now the fetch time.
//
// A file that is not UTF-8 CSV, one whose first row lacks a column of the
// export and one with no rows are refused whole
// (entities.ErrReferenceMalformed). A row that is not a valid entry is left
// out and counted; a file that loses more rows than it keeps is refused.
func ParseAccreditedRegistrarsCSV(body []byte, source string, now time.Time) (*entities.AccreditedRegistrarSet, error) {
	malformed := func(format string, args ...any) error {
		return fmt.Errorf("%w: the accredited registrars file: %s", entities.ErrReferenceMalformed, fmt.Sprintf(format, args...))
	}
	body = bytes.TrimPrefix(body, utf8BOM)
	if !utf8.Valid(body) {
		return nil, malformed("it is not UTF-8 text")
	}
	r := csv.NewReader(bytes.NewReader(body))
	// Rows are checked against the header below, so that a short row is
	// counted and does not refuse the file.
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, malformed("no header row: %v", err)
	}
	column := make(map[string]int, len(header))
	for i, name := range header {
		column[strings.TrimSpace(name)] = i
	}
	for _, name := range accreditedRegistrarColumns {
		if _, ok := column[name]; !ok {
			// An error page or a changed export: say which column, never
			// what the file holds instead.
			return nil, malformed("it has no %q column", name)
		}
	}

	registrars := make([]entities.AccreditedRegistrar, 0, 4096)
	rejected := 0
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// A quote left open is a download cut short, not a bad row.
			return nil, malformed("%v", err)
		}
		if len(row) != len(header) {
			rejected++
			continue
		}
		gurID, err := strconv.Atoi(strings.TrimSpace(row[column[colRegistrarGurID]]))
		if err != nil {
			rejected++
			continue
		}
		name, phone, email := entities.ParseRegistrarPublicContact(row[column[colRegistrarContact]])
		entry, err := entities.NewAccreditedRegistrar(entities.AccreditedRegistrar{
			GurID: gurID, Name: row[column[colRegistrarName]], Country: row[column[colRegistrarCountry]],
			ContactName: name, ContactPhone: phone, ContactEmail: email, URL: row[column[colRegistrarLink]],
		})
		if err != nil {
			rejected++
			continue
		}
		registrars = append(registrars, *entry)
	}
	return entities.NewAccreditedRegistrarSet(registrars, rejected, source, now)
}
