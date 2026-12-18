/**
 * The TLDs directory as data: one row per TLD, the facets that narrow the
 * list, and the list as CSV. Pure functions; the page only draws them.
 */

import type { PortfolioAnalytics } from '@/lib/api/analytics';
import type { TLD } from '@/lib/api/tlds';
import type { Phase } from '@/lib/types/phase';
import { formatPrice, tldTypeLabel } from './tldFacts';

export type TLDStatus = 'GA' | 'Launch' | 'none';
export type DNSState = 'enabled' | 'disabled';

export interface TLDRow {
  name: string;
  /** The API's type: generic, country-code, second-level. */
  type: string;
  typeLabel: string;
  status: TLDStatus;
  /** The current phase's name; empty when no phase is running. */
  phaseName: string;
  domains: number;
  registrars: number;
  /** Net adds over the last 30 days; null until the figures are in. */
  net30: number | null;
  dns: DNSState;
  /** "$12 / $14.50"; empty when the phase has no price. */
  createRenew: string;
  premiumList: string;
}

export const STATUS_LABEL: Record<TLDStatus, string> = {
  GA: 'GA',
  Launch: 'Launch',
  none: 'No phase',
};

export const DNS_LABEL: Record<DNSState, string> = { enabled: 'Enabled', disabled: 'Disabled' };

/**
 * `phases` holds the current phase of each TLD that has answered so far (null
 * when it has none); a TLD still waiting is listed without a phase rather
 * than held back.
 */
export function buildTLDRows(
  tlds: TLD[],
  phases: Record<string, Phase | null | undefined>,
  analytics: PortfolioAnalytics | undefined
): TLDRow[] {
  const net = new Map(analytics?.tlds.map((t) => [t.tld, t.net_adds]));
  return tlds.map((tld) => {
    const phase = phases[tld.Name] ?? undefined;
    const price = phase?.prices?.[0];
    return {
      name: tld.Name,
      type: tld.Type,
      typeLabel: tldTypeLabel(tld.Type),
      status: phase ? (phase.type === 'Launch' ? 'Launch' : 'GA') : 'none',
      phaseName: phase?.name ?? '',
      domains: tld.DomainCount ?? 0,
      registrars: tld.RegistrarCount ?? 0,
      // A TLD the figures do not mention had no movement.
      net30: analytics ? (net.get(tld.Name) ?? 0) : null,
      dns: tld.EnableDNS ? 'enabled' : 'disabled',
      createRenew: price
        ? `${formatPrice(price.registrationAmount, price.currency)} / ${formatPrice(price.renewalAmount, price.currency)}`
        : '',
      premiumList: phase?.premiumListName ?? '',
    };
  });
}

export interface TLDFilter {
  q: string;
  type: string;
  status: string;
  dns: string;
}

export const NO_FILTER: TLDFilter = { q: '', type: '', status: '', dns: '' };

export function isFiltered(f: TLDFilter): boolean {
  return Boolean(f.q || f.type || f.status || f.dns);
}

export function filterTLDRows(rows: TLDRow[], f: TLDFilter): TLDRow[] {
  const q = f.q.trim().toLowerCase().replace(/^\./, '');
  return rows.filter(
    (r) =>
      (!q || r.name.toLowerCase().includes(q)) &&
      (!f.type || r.type === f.type) &&
      (!f.status || r.status === f.status) &&
      (!f.dns || r.dns === f.dns)
  );
}

export interface FacetOption {
  value: string;
  label: string;
  count: number;
}

/** The values a facet offers, each with how many TLDs carry it, most first. */
export function facet(rows: TLDRow[], value: (r: TLDRow) => string, label: (v: string) => string): FacetOption[] {
  const counts = new Map<string, number>();
  for (const r of rows) counts.set(value(r), (counts.get(value(r)) ?? 0) + 1);
  return [...counts.entries()]
    .map(([v, count]) => ({ value: v, label: label(v), count }))
    .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label));
}

/**
 * A cell for a CSV file. Quoted when it holds a comma, a quote or a line
 * break, and never allowed to open with a character a spreadsheet would run
 * as a formula.
 */
function csvCell(value: string | number | null): string {
  let text = value === null ? '' : String(value);
  if (typeof value === 'string' && /^[=+\-@\t\r]/.test(text)) text = `'${text}`;
  return /[",\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

export function tldRowsToCSV(rows: TLDRow[]): string {
  const header = ['TLD', 'Type', 'Status', 'Phase', 'Domains', '30d net adds', 'Registrars', 'DNS', 'Create / Renew', 'Premium list'];
  const lines = rows.map((r) =>
    [
      r.name,
      r.typeLabel,
      STATUS_LABEL[r.status],
      r.phaseName,
      r.domains,
      r.net30,
      r.registrars,
      DNS_LABEL[r.dns],
      r.createRenew,
      r.premiumList,
    ]
      .map(csvCell)
      .join(',')
  );
  return [header.join(','), ...lines].join('\r\n') + '\r\n';
}
