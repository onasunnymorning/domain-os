package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// The lists that can be exported (ADR 0031, decision 5). Each source reads
// its page through the repository method the list endpoint itself uses, so
// an export and the screen cannot disagree.

// exportDomainLister is what the domains source reads through.
type exportDomainLister interface {
	ListDomains(ctx context.Context, params queries.ListItemsQuery) ([]*entities.Domain, string, error)
}

// DomainExportSource exports the domains list.
type DomainExportSource struct {
	domains exportDomainLister
	now     func() time.Time
}

var _ interfaces.ExportSource = (*DomainExportSource)(nil)

// NewDomainExportSource builds the source; now may be nil for the machine's
// clock. It decides which grace periods are still running.
func NewDomainExportSource(domains exportDomainLister, now func() time.Time) *DomainExportSource {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &DomainExportSource{domains: domains, now: now}
}

// Kind implements interfaces.ExportSource.
func (*DomainExportSource) Kind() entities.ExportKind { return entities.ExportKindDomains }

// Header implements interfaces.ExportSource.
func (*DomainExportSource) Header() []string {
	return []string{"Domain Name", "TLD", "Registrar (ClID)", "Created At", "Expiry Date", "Status", "Grace periods"}
}

// Page implements interfaces.ExportSource.
func (s *DomainExportSource) Page(ctx context.Context, filter json.RawMessage, cursor string, size int) ([][]string, string, error) {
	var f queries.ListDomainsFilter
	if err := json.Unmarshal(filter, &f); err != nil {
		return nil, "", fmt.Errorf("%w: the domains filter: %w", entities.ErrExportInvalid, err)
	}
	domains, next, err := s.domains.ListDomains(ctx, queries.ListItemsQuery{PageSize: size, PageCursor: cursor, Filter: f})
	if err != nil {
		return nil, "", err
	}
	now := s.now()
	rows := make([][]string, 0, len(domains))
	for _, d := range domains {
		rows = append(rows, []string{
			d.Name.String(),
			d.TLDName.String(),
			d.ClID.String(),
			exportTime(d.CreatedAt),
			exportTime(d.ExpiryDate),
			strings.Join(d.Status.StringSlice(), "; "),
			strings.Join(runningGracePeriods(d.RGPStatus, now), "; "),
		})
	}
	return rows, next, nil
}

// runningGracePeriods names the grace periods and deadlines of a domain
// that have not passed.
func runningGracePeriods(rgp entities.DomainRGPStatus, now time.Time) []string {
	var out []string
	for _, p := range []struct {
		name string
		end  time.Time
	}{
		{"add grace", rgp.AddPeriodEnd},
		{"renew grace", rgp.RenewPeriodEnd},
		{"auto-renew grace", rgp.AutoRenewPeriodEnd},
		{"transfer grace", rgp.TransferPeriodEnd},
		{"transfer lock", rgp.TransferLockPeriodEnd},
		{"redemption", rgp.RedemptionPeriodEnd},
		{"purge scheduled", rgp.PurgeDate},
		{"restore report due", rgp.PendingRestoreEnd},
	} {
		if p.end.After(now) {
			out = append(out, p.name)
		}
	}
	return out
}

func exportTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// exportRegistrarLister is what the registrars source reads through.
type exportRegistrarLister interface {
	List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error)
}

// RegistrarExportSource exports the system registrars list.
type RegistrarExportSource struct {
	registrars exportRegistrarLister
}

var _ interfaces.ExportSource = (*RegistrarExportSource)(nil)

// NewRegistrarExportSource builds the source.
func NewRegistrarExportSource(registrars exportRegistrarLister) *RegistrarExportSource {
	return &RegistrarExportSource{registrars: registrars}
}

// Kind implements interfaces.ExportSource.
func (*RegistrarExportSource) Kind() entities.ExportKind { return entities.ExportKindRegistrars }

// Header implements interfaces.ExportSource.
func (*RegistrarExportSource) Header() []string {
	return []string{"Client ID", "Name", "IANA ID", "Family", "Status", "Connection", "Auto-renew", "Domains", "TLDs"}
}

// Page implements interfaces.ExportSource.
func (s *RegistrarExportSource) Page(ctx context.Context, filter json.RawMessage, cursor string, size int) ([][]string, string, error) {
	var f queries.ListRegistrarsFilter
	if err := json.Unmarshal(filter, &f); err != nil {
		return nil, "", fmt.Errorf("%w: the registrars filter: %w", entities.ErrExportInvalid, err)
	}
	registrars, next, err := s.registrars.List(ctx, queries.ListItemsQuery{PageSize: size, PageCursor: cursor, Filter: f})
	if err != nil {
		return nil, "", err
	}
	rows := make([][]string, 0, len(registrars))
	for _, r := range registrars {
		ianaID, family, autorenew := "", "", "Disabled"
		if r.GurID != 0 {
			ianaID = strconv.Itoa(r.GurID)
		}
		if r.Family != nil {
			family = r.Family.Name
		}
		if r.Autorenew {
			autorenew = "Enabled"
		}
		rows = append(rows, []string{
			r.ClID.String(), r.Name, ianaID, family, string(r.Status), string(r.Connection), autorenew,
			strconv.Itoa(r.DomainCount), strings.Join(r.TLDList, " "),
		})
	}
	return rows, next, nil
}

// exportContactLister is what the contacts source reads through.
type exportContactLister interface {
	ListContacts(ctx context.Context, params queries.ListItemsQuery) ([]*entities.ContactListItem, string, error)
}

// ContactExportSource exports the contacts list (ADR 0033): the rows the
// list shows, so no authorisation code and no postal detail.
type ContactExportSource struct {
	contacts exportContactLister
}

var _ interfaces.ExportSource = (*ContactExportSource)(nil)

// NewContactExportSource builds the source.
func NewContactExportSource(contacts exportContactLister) *ContactExportSource {
	return &ContactExportSource{contacts: contacts}
}

// Kind implements interfaces.ExportSource.
func (*ContactExportSource) Kind() entities.ExportKind { return entities.ExportKindContacts }

// Header implements interfaces.ExportSource.
func (*ContactExportSource) Header() []string {
	return []string{"Contact ID", "RoID", "Name", "Organisation", "Email", "Country", "Registrar (ClID)", "Created At", "Updated At", "Usage"}
}

// Page implements interfaces.ExportSource.
func (s *ContactExportSource) Page(ctx context.Context, filter json.RawMessage, cursor string, size int) ([][]string, string, error) {
	var f queries.ListContactsFilter
	if err := json.Unmarshal(filter, &f); err != nil {
		return nil, "", fmt.Errorf("%w: the contacts filter: %w", entities.ErrExportInvalid, err)
	}
	contacts, next, err := s.contacts.ListContacts(ctx, queries.ListItemsQuery{PageSize: size, PageCursor: cursor, Filter: f})
	if err != nil {
		return nil, "", err
	}
	rows := make([][]string, 0, len(contacts))
	for _, c := range contacts {
		usage := "unused"
		if c.Used {
			usage = "in use"
		}
		rows = append(rows, []string{
			c.ID.String(), c.RoID.String(), c.Name, c.Org, c.Email, c.CC, c.ClID.String(),
			exportTime(c.CreatedAt), exportTime(c.UpdatedAt), usage,
		})
	}
	return rows, next, nil
}

// exportHostLister is what the hosts source reads through.
type exportHostLister interface {
	ListHosts(ctx context.Context, params queries.ListItemsQuery) ([]*entities.HostListItem, string, error)
}

// HostExportSource exports the hosts list (ADR 0034): the rows the list
// shows.
type HostExportSource struct {
	hosts exportHostLister
}

var _ interfaces.ExportSource = (*HostExportSource)(nil)

// NewHostExportSource builds the source.
func NewHostExportSource(hosts exportHostLister) *HostExportSource {
	return &HostExportSource{hosts: hosts}
}

// Kind implements interfaces.ExportSource.
func (*HostExportSource) Kind() entities.ExportKind { return entities.ExportKindHosts }

// Header implements interfaces.ExportSource.
func (*HostExportSource) Header() []string {
	return []string{"Host Name", "RoID", "Registrar (ClID)", "Addresses", "Created At", "Updated At", "Domains", "Usage"}
}

// Page implements interfaces.ExportSource.
func (s *HostExportSource) Page(ctx context.Context, filter json.RawMessage, cursor string, size int) ([][]string, string, error) {
	var f queries.ListHostsFilter
	if err := json.Unmarshal(filter, &f); err != nil {
		return nil, "", fmt.Errorf("%w: the hosts filter: %w", entities.ErrExportInvalid, err)
	}
	hosts, next, err := s.hosts.ListHosts(ctx, queries.ListItemsQuery{PageSize: size, PageCursor: cursor, Filter: f})
	if err != nil {
		return nil, "", err
	}
	rows := make([][]string, 0, len(hosts))
	for _, h := range hosts {
		addresses := make([]string, len(h.Addresses))
		for i, a := range h.Addresses {
			addresses[i] = a.String()
		}
		// A row stops counting at the list's cap and says so.
		domains := strconv.FormatInt(h.Domains, 10)
		if h.DomainsCapped {
			domains += "+"
		}
		usage := "unused"
		if h.Used {
			usage = "in use"
		}
		rows = append(rows, []string{
			h.Name.String(), h.RoID.String(), h.ClID.String(), strings.Join(addresses, "; "),
			exportTime(h.CreatedAt), exportTime(h.UpdatedAt), domains, usage,
		})
	}
	return rows, next, nil
}
