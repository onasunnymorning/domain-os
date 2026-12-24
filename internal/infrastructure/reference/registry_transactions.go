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

// ICANN publishes each gTLD registry's monthly per-registrar transactions
// report three months after the month it covers, one CSV file per TLD and
// month, at
//
//	https://www.icann.org/sites/default/files/mrr/{tld}/{tld}-transactions-{YYYYMM}-en.csv
//
// Nothing here fetches it: this is the parser, and the file's TLD and month
// come from whoever fetched it, since the file states neither (ADR 0029).
//
// The files, as seen on 2026-12-21: UTF-8 with no byte order mark; a header
// of 39 columns (Registry Agreement, Specification 3); one row per
// registrar accredited for the TLD, most of them with no domains; and a
// last row named "Totals" with an empty iana-id. Registries write them
// differently: .accountants quotes every field, .accountant only the
// registrars' names. Both end lines with CRLF and leave the last line
// without a line end. The CSV reader takes all of it.

// registryTransactionsHeader is the report's header. A file is read only
// when its header is exactly this, in this order.
var registryTransactionsHeader = []string{
	"registrar-name", "iana-id", "total-domains", "total-nameservers",
	"net-adds-1-yr", "net-adds-2-yr", "net-adds-3-yr", "net-adds-4-yr", "net-adds-5-yr",
	"net-adds-6-yr", "net-adds-7-yr", "net-adds-8-yr", "net-adds-9-yr", "net-adds-10-yr",
	"net-renews-1-yr", "net-renews-2-yr", "net-renews-3-yr", "net-renews-4-yr", "net-renews-5-yr",
	"net-renews-6-yr", "net-renews-7-yr", "net-renews-8-yr", "net-renews-9-yr", "net-renews-10-yr",
	"transfer-gaining-successful", "transfer-gaining-nacked", "transfer-losing-successful", "transfer-losing-nacked",
	"transfer-disputed-won", "transfer-disputed-lost", "transfer-disputed-nodecision",
	"deleted-domains-grace", "deleted-domains-nograce", "restored-domains", "restored-noreport",
	"agp-exemption-requests", "agp-exemptions-granted", "agp-exempted-domains", "attempted-adds",
}

// RegistryTransactionsParserVersion names this parser in every file version
// it reads (ADR 0029 decision 4). It changes when the same bytes would be
// read differently: another column kept, another rule for what is refused
// or quarantined. A version stored under an older one can then be found;
// reading it again from its original is a step of its own, which storing
// the same bytes a second time is not.
const RegistryTransactionsParserVersion = "1"

// Where the columns that are read sit in registryTransactionsHeader. Every
// column from total-domains on is a count.
const (
	colTransactionsName   = 0
	colTransactionsIANAID = 1
	colTransactionsTotal  = 2
)

// ParseRegistryTransactions reads one per-registrar transactions report.
// tld and month say what the file is a report of; registrar answers whether
// IANA's list has an ID as a registrar (entities.RegistryReportRegistrars),
// so that nothing is looked up here.
//
// The file is refused whole, each refusal with its own sentinel, when it is
// over entities.RegistryReportMaxBytes or not UTF-8 CSV; when its header is
// not the report's 39 columns; when a row has another number of fields, an
// IANA ID that is not a positive number, or a count that is not a
// non-negative integer; when an IANA ID is listed twice; and when it does
// not have exactly one Totals row.
//
// The Totals row becomes the report's ReportedTotal and is never a row. A
// file whose rows do not add up to it is not refused: it comes back with
// Problems, to be quarantined (entities.NewRegistryTransactionsReport).
func ParseRegistryTransactions(body []byte, tld string, month entities.ReportMonth, registrar func(ianaID int) bool) (*entities.RegistryTransactionsReport, error) {
	if len(body) > entities.RegistryReportMaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", entities.ErrReferenceResponseLarge, len(body), entities.RegistryReportMaxBytes)
	}
	body = bytes.TrimPrefix(body, utf8BOM)
	if !utf8.Valid(body) {
		return nil, fmt.Errorf("%w: the registry report is not UTF-8 text", entities.ErrReferenceMalformed)
	}
	r := csv.NewReader(bytes.NewReader(body))
	// Each row's length is checked against the header below, so that a
	// short row is refused as a row and not as unreadable CSV.
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: the file is empty", entities.ErrRegistryReportHeader)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: the registry report: %w", entities.ErrReferenceMalformed, err)
	}
	if !slices.Equal(header, registryTransactionsHeader) {
		return nil, fmt.Errorf("%w: %s", entities.ErrRegistryReportHeader, describeHeaderDifference(header))
	}

	var (
		rows          []entities.RegistryReportRow
		reportedTotal int64
		totalsRows    int
	)
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: the registry report: %w", entities.ErrReferenceMalformed, err)
		}
		line, _ := r.FieldPos(0)
		if len(row) != len(registryTransactionsHeader) {
			return nil, fmt.Errorf("%w: line %d has %d fields, the header has %d", entities.ErrRegistryReportRowInvalid, line, len(row), len(registryTransactionsHeader))
		}
		// Every count is checked, not only the one that is kept: a file
		// with a negative or fractional count anywhere is not a report
		// this parser understands.
		var total int64
		for i := colTransactionsTotal; i < len(row); i++ {
			n, err := reportCount(row[i])
			if err != nil {
				return nil, fmt.Errorf("%w: line %d: %s is %q, not a non-negative integer", entities.ErrRegistryReportRowInvalid, line, registryTransactionsHeader[i], row[i])
			}
			if i == colTransactionsTotal {
				total = n
			}
		}
		name, id := strings.TrimSpace(row[colTransactionsName]), strings.TrimSpace(row[colTransactionsIANAID])
		if id == "" {
			// The only row without an ID is the Totals row. Another row
			// without one cannot be attributed and is not skipped.
			if name != entities.RegistryReportTotalsName {
				return nil, fmt.Errorf("%w: line %d: %q has no IANA ID", entities.ErrRegistryReportRowInvalid, line, name)
			}
			totalsRows++
			reportedTotal = total
			continue
		}
		ianaID, err := reportCount(id)
		if err != nil || ianaID < 1 {
			return nil, fmt.Errorf("%w: line %d: iana-id is %q, not a positive number", entities.ErrRegistryReportRowInvalid, line, row[colTransactionsIANAID])
		}
		rows = append(rows, entities.RegistryReportRow{IANAID: int(ianaID), ReportedName: name, TotalDomains: total})
	}
	if totalsRows != 1 {
		return nil, fmt.Errorf("%w: it has %d", entities.ErrRegistryReportTotals, totalsRows)
	}
	return entities.NewRegistryTransactionsReport(tld, month, reportedTotal, rows, registrar)
}

// reportCountDigits bounds a count's length: twelve digits is far past any
// TLD and leaves the sum of a file's rows well inside an int64.
const reportCountDigits = 12

// reportCount reads a non-negative integer written in digits only: no
// sign, no decimal point, no thousands separator.
func reportCount(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > reportCountDigits {
		return 0, fmt.Errorf("%w: %q", entities.ErrRegistryReportRowInvalid, raw)
	}
	var n int64
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%w: %q", entities.ErrRegistryReportRowInvalid, raw)
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}

// describeHeaderDifference says where a header first departs from the
// transactions report's, for the person who has to find out what changed.
func describeHeaderDifference(header []string) string {
	return describeReportHeaderDifference(header, registryTransactionsHeader, "per-registrar transactions")
}

// describeReportHeaderDifference says where a header first departs from
// the one a report of this name has.
func describeReportHeaderDifference(header, want []string, report string) string {
	if len(header) != len(want) {
		return fmt.Sprintf("%d columns, the %s report has %d", len(header), report, len(want))
	}
	for i, column := range want {
		if header[i] != column {
			return fmt.Sprintf("column %d is %q, expected %q", i+1, header[i], column)
		}
	}
	return "no difference"
}
