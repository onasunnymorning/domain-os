/**
 * The Registrars directory as data: one row per registrar, the filter that
 * narrows the list, and the list as CSV. Pure functions; the page draws them.
 */

import type { PortfolioAnalytics } from '@/lib/api/analytics';
import type { RegistrarListItem } from '@/lib/types/registrar';
import { toCSV } from './table';

export interface RegistrarRow {
  clid: string;
  name: string;
  /** IANA ID; 0 when it has none. */
  gurid: number;
  status: string;
  /** Domains sponsored, in every TLD. */
  domains: number;
  /** Net adds over the last 30 days, in every TLD; null until the figures are in. */
  net30: number | null;
  /** The TLDs it is accredited in, by name. */
  tlds: string[];
}

export const REGISTRAR_STATUS_LABEL: Record<string, string> = {
  ok: 'Active',
  readonly: 'Read-only',
  terminated: 'Terminated',
};

export function registrarStatusLabel(status: string): string {
  return REGISTRAR_STATUS_LABEL[status] ?? status;
}

export function buildRegistrarRows(
  registrars: RegistrarListItem[],
  analytics: PortfolioAnalytics | undefined
): RegistrarRow[] {
  const net = new Map<string, number>();
  for (const r of analytics?.registrars ?? []) {
    net.set(r.registrar_clid, (net.get(r.registrar_clid) ?? 0) + r.net_adds);
  }
  // Largest sponsor first. The registry's own reserved registrars, which
  // seldom hold a domain, fall to the end of the list.
  return registrars
    .map((r) => ({
    clid: r.ClID,
    name: r.Name,
    gurid: r.GurID ?? 0,
    status: r.Status,
    domains: r.DomainCount ?? 0,
    // A registrar the figures do not mention had no movement.
    net30: analytics ? (net.get(r.ClID) ?? 0) : null,
      tlds: [...(r.TLDList ?? [])].sort(),
    }))
    .sort((x, y) => y.domains - x.domains || x.name.localeCompare(y.name));
}

export interface RegistrarFilter {
  q: string;
  tld: string;
  status: string;
}

export function filterRegistrarRows(rows: RegistrarRow[], f: RegistrarFilter): RegistrarRow[] {
  const q = f.q.trim().toLowerCase();
  return rows.filter(
    (r) =>
      (!q || r.name.toLowerCase().includes(q) || r.clid.toLowerCase().includes(q) || String(r.gurid) === q) &&
      (!f.tld || r.tlds.includes(f.tld)) &&
      (!f.status || r.status === f.status)
  );
}

export function registrarRowsToCSV(rows: RegistrarRow[]): string {
  return toCSV(
    ['Registrar', 'ID', 'IANA ID', 'Status', 'Domains', '30d net adds', 'Accredited TLDs'],
    rows.map((r) => [
      r.name,
      r.clid,
      r.gurid || null,
      registrarStatusLabel(r.status),
      r.domains,
      r.net30,
      r.tlds.map((t) => `.${t}`).join(' '),
    ])
  );
}
