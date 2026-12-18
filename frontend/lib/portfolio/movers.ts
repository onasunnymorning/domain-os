/**
 * Turns the analytics answer into the lists and sentences the overview shows.
 * Pure functions, so the arithmetic is tested without a page around it.
 */

import type { Movement, PortfolioAnalytics } from '@/lib/api/analytics';
import { formatCount } from './format';

export interface Mover {
  id: string;
  name: string;
  /** Domains under management at the end of the period. */
  count: number;
  /** Share of the list's total, 0 to 1. */
  share: number;
  net: number;
  /** Net adds as a fraction of what was held when the period opened. */
  netFraction: number | null;
}

/** Net adds relative to where the period started; null when it started from nothing. */
export function netFraction(m: Pick<Movement, 'net_adds' | 'domains_under_management'>): number | null {
  const opened = m.domains_under_management - m.net_adds;
  return opened > 0 ? m.net_adds / opened : null;
}

/**
 * Largest movement first, whichever way it went: a list of movers is for
 * finding what changed, and a loss of 60 matters more than a gain of 5. Ties
 * go to the larger holder, then to the name, so the order never flickers.
 */
function byMovement(a: Mover, b: Mover): number {
  return (
    Math.abs(b.net) - Math.abs(a.net) || b.count - a.count || a.name.localeCompare(b.name)
  );
}

function share(count: number, total: number): number {
  return total > 0 ? count / total : 0;
}

/** One mover per TLD. */
export function tldMovers(data: PortfolioAnalytics): Mover[] {
  const total = data.totals.domains_under_management;
  return data.tlds
    .map((t) => ({
      id: t.tld,
      name: `.${t.tld}`,
      count: t.domains_under_management,
      share: share(t.domains_under_management, total),
      net: t.net_adds,
      netFraction: netFraction(t),
    }))
    .sort(byMovement);
}

/**
 * One mover per registrar, summed over the TLDs in the answer. `names` maps a
 * registrar's ID to its name; an ID without one is shown as it is.
 */
export function registrarMovers(data: PortfolioAnalytics, names: Record<string, string> = {}): Mover[] {
  const total = data.totals.domains_under_management;
  const byRegistrar = new Map<string, { net: number; count: number }>();
  for (const r of data.registrars) {
    const sum = byRegistrar.get(r.registrar_clid) ?? { net: 0, count: 0 };
    sum.net += r.net_adds;
    sum.count += r.domains_under_management;
    byRegistrar.set(r.registrar_clid, sum);
  }
  return [...byRegistrar.entries()]
    .map(([clid, sum]) => ({
      id: clid,
      name: names[clid] || clid || 'No registrar',
      count: sum.count,
      share: share(sum.count, total),
      net: sum.net,
      netFraction: netFraction({ net_adds: sum.net, domains_under_management: sum.count }),
    }))
    .sort(byMovement);
}

/**
 * The overview in one sentence, for a small screen: "Your portfolio added 29
 * domains in the last 30 days."
 */
export function headline(net: number, subject: string, periodPhrase: string): string {
  if (net === 0) return `${subject} held steady ${periodPhrase}.`;
  const n = Math.abs(net);
  const noun = n === 1 ? 'domain' : 'domains';
  return `${subject} ${net > 0 ? 'added' : 'lost'} ${formatCount(n)} ${noun} ${periodPhrase}.`;
}
