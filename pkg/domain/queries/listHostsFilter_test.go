package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func TestHostToQueryParams(t *testing.T) {
	tests := []struct {
		name     string
		filter   ListHostsFilter
		expected string
	}{
		{name: "empty filter returns empty string", filter: ListHostsFilter{}, expected: ""},
		{name: "only RoidGreaterThan", filter: ListHostsFilter{RoidGreaterThan: "1234_HOST-APEX"}, expected: "&roid_greater_than=1234_HOST-APEX"},
		{name: "only RoidLessThan", filter: ListHostsFilter{RoidLessThan: "1235_HOST-APEX"}, expected: "&roid_less_than=1235_HOST-APEX"},
		{name: "only ClidEquals", filter: ListHostsFilter{ClidEquals: "client123"}, expected: "&clid_equals=client123"},
		{name: "only Search", filter: ListHostsFilter{Search: "cloud flare"}, expected: "&q=cloud+flare"},
		{
			name: "multiple fields",
			filter: ListHostsFilter{
				RoidGreaterThan: "1234_HOST-APEX",
				Search:          "cloudflare",
				NameEquals:      "ns1.cloudflare.com",
				ClidEquals:      "client123",
				Address:         "2001:db8::1",
				Statuses:        []string{"ok", "serverDeleteProhibited"},
				Usage:           entities.HostUsageUnused,
				CreatedBefore:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				SortOrder:       "desc",
			},
			expected: "&roid_greater_than=1234_HOST-APEX&q=cloudflare&name_equals=ns1.cloudflare.com&clid_equals=client123&address=2001%3Adb8%3A%3A1&status=ok%2CserverDeleteProhibited&usage=unused&created_before=2026-12-01T00%3A00%3A00Z&sort_order=desc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.ToQueryParams(); got != tt.expected {
				t.Errorf("ToQueryParams() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestHostsFilterValidate(t *testing.T) {
	valid := []ListHostsFilter{
		{},
		{Search: "ns1"},
		{Search: "  ns1  "},
		{Address: "192.0.2.1"},
		{Address: "2001:db8::1"},
		{Statuses: []string{"ok", "pendingDelete"}},
		{Usage: entities.HostUsageUsed},
		{Usage: entities.HostUsageUnused},
		{SortOrder: "asc"},
		{SortOrder: "desc"},
	}
	for _, f := range valid {
		if err := f.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", f, err)
		}
	}

	invalid := []ListHostsFilter{
		{Search: "ns"},
		{Search: " n "},
		{Address: "not-an-address"},
		{Address: "192.0.2.0/24"},
		{Statuses: []string{"linked"}},
		{Statuses: []string{"ok", "nonsense"}},
		{Usage: "sometimes"},
		{SortOrder: "sideways"},
	}
	for _, f := range invalid {
		if err := f.Validate(); !errors.Is(err, entities.ErrInvalidHostFilter) {
			t.Errorf("Validate(%+v) = %v, want ErrInvalidHostFilter", f, err)
		}
	}
}

func TestHostsFilterIsEmpty(t *testing.T) {
	if !(ListHostsFilter{}).IsEmpty() {
		t.Error("an unset filter is empty")
	}
	if !(ListHostsFilter{SortOrder: "desc"}).IsEmpty() {
		t.Error("the order is not a criterion")
	}
	for _, f := range []ListHostsFilter{
		{Search: "ns1"}, {NameEquals: "ns1.example.com"}, {ClidEquals: "a"}, {Address: "192.0.2.1"},
		{Statuses: []string{"ok"}}, {Usage: entities.HostUsageUsed}, {CreatedAfter: time.Now()}, {RoidLessThan: "1_HOST-APEX"},
	} {
		if f.IsEmpty() {
			t.Errorf("%+v narrows the list and is not empty", f)
		}
	}
}

func TestHostsFilterHostName(t *testing.T) {
	if got := (ListHostsFilter{NameEquals: " NS1.Example.COM. "}).HostName(); got != "ns1.example.com" {
		t.Errorf("HostName() = %q, want ns1.example.com", got)
	}
}

func TestHostsFilterDescribe(t *testing.T) {
	if got := (ListHostsFilter{}).Describe(); len(got) != 0 {
		t.Errorf("the whole list is described by nothing, got %v", got)
	}
	got := ListHostsFilter{Search: "cloudflare", ClidEquals: "rar-a", Usage: entities.HostUsageUnused, SortOrder: "desc"}.Describe()
	want := []string{"Name contains cloudflare", "Registrar rar-a", "Unused", "Newest first"}
	if len(got) != len(want) {
		t.Fatalf("Describe() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Describe()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestHostNamesFilter(t *testing.T) {
	for _, f := range []ListHostNamesFilter{{}, {Search: "cloud"}, {Shared: true}, {Usage: entities.HostUsageUnused}, {SortBy: entities.HostNameSortHosts}} {
		if err := f.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", f, err)
		}
	}
	for _, f := range []ListHostNamesFilter{{Search: "ab"}, {Usage: "x"}, {SortBy: "name"}} {
		if err := f.Validate(); !errors.Is(err, entities.ErrInvalidHostFilter) {
			t.Errorf("Validate(%+v) = %v, want ErrInvalidHostFilter", f, err)
		}
	}
	if got := (ListHostNamesFilter{}).Sort(); got != entities.HostNameSortDomains {
		t.Errorf("the default order is by domains, got %q", got)
	}
	if got := (ListHostNamesFilter{Search: "cloud", Shared: true, Usage: entities.HostUsageUsed, SortBy: entities.HostNameSortHosts}).ToQueryParams(); got != "&q=cloud&shared=true&usage=used&sort_by=hosts" {
		t.Errorf("ToQueryParams() = %q", got)
	}
}
