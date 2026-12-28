package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func TestContactsToQueryParams(t *testing.T) {
	tests := []struct {
		name     string
		filter   ListContactsFilter
		expected string
	}{
		{
			name:     "empty filter returns empty string",
			filter:   ListContactsFilter{},
			expected: "",
		},
		{
			name: "only RoidGreaterThan",
			filter: ListContactsFilter{
				RoidGreaterThan: "123",
			},
			expected: "&roid_greater_than=123",
		},
		{
			name: "only RoidLessThan",
			filter: ListContactsFilter{
				RoidLessThan: "456",
			},
			expected: "&roid_less_than=456",
		},
		{
			name: "only IDEquals",
			filter: ListContactsFilter{
				IDEquals: "idValue",
			},
			expected: "&id_equals=idValue",
		},
		{
			name: "only Search",
			filter: ListContactsFilter{
				Search: "email@example.com",
			},
			expected: "&q=email%40example.com",
		},
		{
			name: "only ClidEquals",
			filter: ListContactsFilter{
				ClidEquals: "clidVal",
			},
			expected: "&clid_equals=clidVal",
		},
		{
			name: "multiple fields",
			filter: ListContactsFilter{
				RoidGreaterThan: "123",
				RoidLessThan:    "456",
				Search:          "jane doe",
				IDEquals:        "idValue",
				ClidEquals:      "clidVal",
				CountryEquals:   "MX",
				Statuses:        []string{"ok", "serverDeleteProhibited"},
				Usage:           entities.ContactUsageUnused,
				CreatedBefore:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				SortOrder:       "desc",
			},
			expected: "&roid_greater_than=123&roid_less_than=456&q=jane+doe&id_equals=idValue&clid_equals=clidVal&country_equals=MX&status=ok%2CserverDeleteProhibited&usage=unused&created_before=2026-12-01T00%3A00%3A00Z&sort_order=desc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.filter.ToQueryParams()
			if got != tt.expected {
				t.Errorf("ToQueryParams() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestContactsFilterValidate(t *testing.T) {
	valid := []ListContactsFilter{
		{},
		{Search: "abc"},
		{Search: "  jané  "},
		{CountryEquals: "mx"},
		{Statuses: []string{"ok", "clientUpdateProhibited"}},
		{Usage: entities.ContactUsageUnused},
		{SortOrder: "desc"},
	}
	for _, f := range valid {
		if err := f.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", f, err)
		}
	}
	invalid := map[string]ListContactsFilter{
		"a search too short to use the index": {Search: "ab"},
		"a search of spaces":                  {Search: " a  "},
		"an unknown country":                  {CountryEquals: "XX"},
		"an unknown status":                   {Statuses: []string{"clientHold"}},
		"linked, which is not stored":         {Statuses: []string{"linked"}},
		"an unknown usage":                    {Usage: "orphaned"},
		"an unknown order":                    {SortOrder: "newest"},
	}
	for name, f := range invalid {
		if err := f.Validate(); !errors.Is(err, entities.ErrInvalidContactFilter) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidContactFilter", name, err)
		}
	}
}

func TestContactsFilterIsEmpty(t *testing.T) {
	if !(ListContactsFilter{SortOrder: "desc"}).IsEmpty() {
		t.Error("an order alone is not a criterion")
	}
	if (ListContactsFilter{Usage: entities.ContactUsageUnused}).IsEmpty() {
		t.Error("a usage is a criterion")
	}
}

func TestContactsFilterDescribe(t *testing.T) {
	if got := (ListContactsFilter{}).Describe(); len(got) != 0 {
		t.Fatalf("the whole list in its usual order has nothing to say, got %v", got)
	}
	f := ListContactsFilter{
		Search:        "example.com",
		ClidEquals:    "rar-a",
		CountryEquals: "de",
		Statuses:      []string{"ok", "clientHold"},
		Usage:         entities.ContactUsageUnused,
		CreatedBefore: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		SortOrder:     "desc",
	}
	want := []string{
		"ID, email, name or organisation contains example.com",
		"Registrar rar-a",
		"Country DE",
		"Status ok, clientHold",
		"Unused",
		"Created before 2026-12-01T00:00:00Z",
		"Newest first",
	}
	got := f.Describe()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("phrase %d: got %q, want %q", i, got[i], want[i])
		}
	}
	if got := (ListContactsFilter{Usage: entities.ContactUsageUsed}).Describe(); len(got) != 1 || got[0] != "In use" {
		t.Errorf("got %v", got)
	}
}
