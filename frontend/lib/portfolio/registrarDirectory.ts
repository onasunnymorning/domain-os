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
  /** Domains sponsored, in every TLD or in the one the list is narrowed to; null when not known yet. */
  domains: number | null;
  /** Net adds over the last 30 days, over the same TLDs as `domains`; null until the figures are in. */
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

/**
 * With `tld` empty the figures cover every TLD. With a TLD named they are that
 * TLD's alone, so "registrars in .club" shows who moved .club, not who moved
 * elsewhere. Per-TLD figures come only from the analytics answer: until it is
 * in, a narrowed row has no domain count to show.
 */
export function buildRegistrarRows(
  registrars: RegistrarListItem[],
  analytics: PortfolioAnalytics | undefined,
  tld = ''
): RegistrarRow[] {
  const net = new Map<string, number>();
  const held = new Map<string, number>();
  for (const r of analytics?.registrars ?? []) {
    if (tld && r.tld !== tld) continue;
    net.set(r.registrar_clid, (net.get(r.registrar_clid) ?? 0) + r.net_adds);
    held.set(r.registrar_clid, (held.get(r.registrar_clid) ?? 0) + r.domains_under_management);
  }
  // Largest sponsor first. The registry's own reserved registrars, which
  // seldom hold a domain, fall to the end of the list.
  return registrars
    .map((r) => ({
      clid: r.ClID,
      name: r.Name,
      gurid: r.GurID ?? 0,
      status: r.Status,
      domains: tld ? (analytics ? (held.get(r.ClID) ?? 0) : null) : (r.DomainCount ?? 0),
      // A registrar the figures do not mention had no movement.
      net30: analytics ? (net.get(r.ClID) ?? 0) : null,
      tlds: [...(r.TLDList ?? [])].sort(),
    }))
    .sort((x, y) => (y.domains ?? 0) - (x.domains ?? 0) || x.name.localeCompare(y.name));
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
