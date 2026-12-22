/**
 * The addresses of Explore's pages. A comparison is its address: the selected
 * TLDs in order, the month, and the application it was opened from. A copied
 * link therefore opens the same view for anyone (ADR 0029).
 *
 * What is typed into the search is never part of an address. It would be
 * copied with a shared link, kept in the browser's history, and sent to
 * analytics with the page view.
 */

export const EXPLORE_HOME = '/explore';
export const EXPLORE_COMPARE = '/explore/compare';

/** The API compares one to five TLDs. */
export const MAX_COMPARED_TLDS = 5;

export interface ComparisonView {
  /** A-labels or U-labels as the address has them, in order. */
  tlds: string[];
  /** "YYYY-MM"; absent, the API answers for the latest month all of them have. */
  month?: string;
  /** The application the comparison was opened from, for the way back. */
  from?: string;
}

/** ICANN's application IDs are capitals, digits and hyphens. Anything else in `from` is dropped. */
const APPLICATION_ID = /^[A-Z0-9][A-Z0-9-]{0,39}$/;

/** A month as the API takes it. Anything else in `month` is dropped, and the latest shared month is asked for. */
const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;

export function applicationHref(applicationId: string): string {
  return `${EXPLORE_HOME}/applications/${encodeURIComponent(applicationId)}`;
}

/** What a visitor types for a TLD, as the address holds it: no dot, no spaces, lower case. */
export function normaliseTLD(text: string): string {
  return text.trim().replace(/^\.+/, '').toLowerCase();
}

export function comparisonViewFromParams(params: URLSearchParams): ComparisonView {
  const tlds: string[] = [];
  for (const part of (params.get('tlds') ?? '').split(',')) {
    const tld = normaliseTLD(part);
    if (tld && !tlds.includes(tld)) tlds.push(tld);
  }
  const month = params.get('month') ?? '';
  const from = params.get('from') ?? '';
  return {
    tlds,
    ...(MONTH.test(month) ? { month } : {}),
    ...(APPLICATION_ID.test(from) ? { from } : {}),
  };
}

/** The commas between TLDs are written as commas, so the address reads as the selection. */
export function comparisonHref(view: ComparisonView): string {
  const parts: string[] = [];
  if (view.tlds.length > 0) parts.push(`tlds=${view.tlds.map(encodeURIComponent).join(',')}`);
  if (view.month) parts.push(`month=${encodeURIComponent(view.month)}`);
  if (view.from) parts.push(`from=${encodeURIComponent(view.from)}`);
  return parts.length > 0 ? `${EXPLORE_COMPARE}?${parts.join('&')}` : EXPLORE_COMPARE;
}
