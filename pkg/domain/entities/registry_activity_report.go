package entities

import (
	"fmt"
	"strings"
)

// The registry functions activity report (Registry Agreement,
// Specification 3): what a gTLD registry reports to ICANN about a month of
// its services as a whole, not per registrar. It is one row of counts: the
// registrars that are operational, the WHOIS, RDAP and DNS queries
// answered, and how often each EPP command was run.
//
// Like the transactions report it is reference data (ADR 0027, ADR 0029):
// a copy of what someone else published, which decides nothing in the
// registry. None of it is public: Explore reads the transactions report
// only.

const (
	// RegistryActivityZFAField is the one field of the report that need
	// not be a count: zone file access passwords, which a registry that
	// gives access through ICANN's Centralized Zone Data Service reports
	// as RegistryActivityZFACentralized.
	RegistryActivityZFAField = "zfa-passwords"
	// RegistryActivityZFACentralized is what such a registry writes there.
	RegistryActivityZFACentralized = "CZDS"

	// registryActivityFieldMax bounds a field's name, in bytes.
	registryActivityFieldMax = 64
	// registryActivityFieldsMax bounds how many fields a report has. The
	// report has had 39 at most; the bound only keeps a file of thousands of columns
	// from becoming thousands of rows.
	registryActivityFieldsMax = 200
)

// RegistryActivityValue is one field of an activity report.
type RegistryActivityValue struct {
	// Field is the column's name as the report's header writes it, such
	// as "srs-dom-create".
	Field string `json:"field"`
	// Value is the count. It is 0 when Text is set.
	Value int64 `json:"value"`
	// Text is what the registry wrote where it gave no count: only
	// RegistryActivityZFACentralized, under RegistryActivityZFAField.
	Text string `json:"text,omitempty"`
}

// RegistryActivityReport is one registry functions activity report as
// parsed: one TLD, one month.
type RegistryActivityReport struct {
	// TLD is the TLD's A-label.
	TLD   string      `json:"tld"`
	Month ReportMonth `json:"month"`
	// Values are the report's fields, in the order of its header.
	Values []RegistryActivityValue `json:"values"`
}

// NewRegistryActivityReport validates a parsed activity report. It refuses
// (ErrRegistryReportRowInvalid) a report with no field or too many, a field
// whose name is not lower-case letters, digits and hyphens, a field listed
// twice, a negative count, and text anywhere but
// RegistryActivityZFACentralized under RegistryActivityZFAField.
//
// The report has no total to check its counts against, so unlike a
// transactions report it is never quarantined: it is a report or it is
// refused.
func NewRegistryActivityReport(tld string, month ReportMonth, values []RegistryActivityValue) (*RegistryActivityReport, error) {
	name, err := NormalizeReferenceTLDName(tld)
	if err != nil {
		return nil, err
	}
	if !month.Valid() {
		return nil, fmt.Errorf("%w: %s", ErrReportMonthInvalid, month)
	}
	if len(values) == 0 || len(values) > registryActivityFieldsMax {
		return nil, fmt.Errorf("%w: an activity report of %d fields", ErrRegistryReportRowInvalid, len(values))
	}
	report := &RegistryActivityReport{TLD: name, Month: month, Values: make([]RegistryActivityValue, 0, len(values))}
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if !validRegistryActivityField(v.Field) {
			return nil, fmt.Errorf("%w: %q is not the name of a field", ErrRegistryReportRowInvalid, v.Field)
		}
		if seen[v.Field] {
			return nil, fmt.Errorf("%w: %s is listed twice", ErrRegistryReportRowInvalid, v.Field)
		}
		seen[v.Field] = true
		if v.Value < 0 {
			return nil, fmt.Errorf("%w: %s is %d", ErrRegistryReportRowInvalid, v.Field, v.Value)
		}
		if v.Text != "" && (v.Field != RegistryActivityZFAField || v.Text != RegistryActivityZFACentralized || v.Value != 0) {
			return nil, fmt.Errorf("%w: %s is %q, not a count", ErrRegistryReportRowInvalid, v.Field, v.Text)
		}
		report.Values = append(report.Values, v)
	}
	return report, nil
}

func validRegistryActivityField(field string) bool {
	if field == "" || len(field) > registryActivityFieldMax || strings.HasPrefix(field, "-") || strings.HasSuffix(field, "-") {
		return false
	}
	for _, c := range []byte(field) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// Value returns the count of a field and whether the report has it as a
// count.
func (r *RegistryActivityReport) Value(field string) (int64, bool) {
	for _, v := range r.Values {
		if v.Field == field {
			return v.Value, v.Text == ""
		}
	}
	return 0, false
}
