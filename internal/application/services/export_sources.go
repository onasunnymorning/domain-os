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
