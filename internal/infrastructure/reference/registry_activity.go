package reference

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ICANN publishes each gTLD registry's monthly registry functions activity
// report next to its transactions report, at
//
//	https://www.icann.org/sites/default/files/mrr/{tld}/{tld}-activity-{YYYYMM}-en.csv
//
// Nothing here fetches it: this is the parser, and the file's TLD and month
// come from whoever fetched it, since the file states neither (ADR 0029).
//
// The files, as seen on 2026-12-24: UTF-8 with no byte order mark; a header
// of 38 columns (Registry Agreement, Specification 3) and one row of
// counts for the whole TLD. Registries write them differently: .accountants
// quotes every field, .accountant none. Both end the header with CRLF and
// leave the row without a line end. Every field is a count but
// zfa-passwords, where both write "CZDS": zone file access is given through
// ICANN's Centralized Zone Data Service, so there are no passwords to count.

// registryActivityHeader is the report's header. A file is read only when
// its header is this one, column for column: an older report with fewer
// columns, or a newer one with more, is refused until it is added here.
var registryActivityHeader = []string{
	"operational-registrars", "zfa-passwords", "whois-43-queries", "web-whois-queries", "searchable-whois-queries",
	"dns-udp-queries-received", "dns-udp-queries-responded", "dns-tcp-queries-received", "dns-tcp-queries-responded",
	"srs-dom-check", "srs-dom-create", "srs-dom-delete", "srs-dom-info", "srs-dom-renew",
	"srs-dom-rgp-restore-report", "srs-dom-rgp-restore-request",
	"srs-dom-transfer-approve", "srs-dom-transfer-cancel", "srs-dom-transfer-query", "srs-dom-transfer-reject", "srs-dom-transfer-request",
	"srs-dom-update",
	"srs-host-check", "srs-host-create", "srs-host-delete", "srs-host-info", "srs-host-update",
	"srs-cont-check", "srs-cont-create", "srs-cont-delete", "srs-cont-info",
	"srs-cont-transfer-approve", "srs-cont-transfer-cancel", "srs-cont-transfer-query", "srs-cont-transfer-reject", "srs-cont-transfer-request",
	"srs-cont-update", "rdap-queries",
}

// RegistryActivityParserVersion names this parser in every file version it
// reads (ADR 0029 decision 4). It changes when the same bytes would be read
// differently.
const RegistryActivityParserVersion = "1"

// ParseRegistryActivity reads one registry functions activity report. tld
// and month say what the file is a report of.
//
// The file is refused whole, each refusal with its own sentinel, when it is
// over entities.RegistryReportMaxBytes or not UTF-8 CSV; when its header is
// not the report's 38 columns; when it does not have exactly one row under
// the header; and when that row has another number of fields or a field
// that is not a non-negative integer. zfa-passwords alone may also be
// "CZDS" (entities.RegistryActivityZFACentralized).
func ParseRegistryActivity(body []byte, tld string, month entities.ReportMonth) (*entities.RegistryActivityReport, error) {
	if len(body) > entities.RegistryReportMaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", entities.ErrReferenceResponseLarge, len(body), entities.RegistryReportMaxBytes)
	}
	body = bytes.TrimPrefix(body, utf8BOM)
	if !utf8.Valid(body) {
		return nil, fmt.Errorf("%w: the registry report is not UTF-8 text", entities.ErrReferenceMalformed)
	}
	r := csv.NewReader(bytes.NewReader(body))
	// The row's length is checked against the header below, so that a
	// short row is refused as a row and not as unreadable CSV.
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: the file is empty", entities.ErrRegistryReportHeader)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: the registry report: %w", entities.ErrReferenceMalformed, err)
	}
	if !slices.Equal(header, registryActivityHeader) {
		return nil, fmt.Errorf("%w: %s", entities.ErrRegistryReportHeader, describeReportHeaderDifference(header, registryActivityHeader, "registry functions activity"))
	}

	var values []entities.RegistryActivityValue
	rows := 0
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: the registry report: %w", entities.ErrReferenceMalformed, err)
		}
		if rows++; rows > 1 {
			return nil, fmt.Errorf("%w: the activity report has more than one row under its header", entities.ErrRegistryReportRowInvalid)
		}
		line, _ := r.FieldPos(0)
		if len(row) != len(registryActivityHeader) {
			return nil, fmt.Errorf("%w: line %d has %d fields, the header has %d", entities.ErrRegistryReportRowInvalid, line, len(row), len(registryActivityHeader))
		}
		values = make([]entities.RegistryActivityValue, 0, len(row))
		for i, raw := range row {
			field := registryActivityHeader[i]
			if field == entities.RegistryActivityZFAField && strings.EqualFold(strings.TrimSpace(raw), entities.RegistryActivityZFACentralized) {
				values = append(values, entities.RegistryActivityValue{Field: field, Text: entities.RegistryActivityZFACentralized})
				continue
			}
			n, err := reportCount(raw)
			if err != nil {
				return nil, fmt.Errorf("%w: line %d: %s is %q, not a non-negative integer", entities.ErrRegistryReportRowInvalid, line, field, raw)
			}
			values = append(values, entities.RegistryActivityValue{Field: field, Value: n})
		}
	}
	if rows == 0 {
		return nil, fmt.Errorf("%w: the activity report has no row under its header", entities.ErrRegistryReportRowInvalid)
	}
	return entities.NewRegistryActivityReport(tld, month, values)
}
