/**
 * How Explore writes what the API returns. Nothing here calculates: a count
 * is grouped into thousands, a month and a date are spelled out, and a TLD
 * gets its dot. A share is never formatted here; the API sends it as text.
 */

const integer = new Intl.NumberFormat('en-US');
const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });

const MONTHS = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
];

/** 3,428 */
export function formatCount(n: number): string {
  return integer.format(n);
}

/** "2026-08" → "August 2026". Anything else is returned as it came. */
export function monthLabel(month: string): string {
  const match = /^(\d{4})-(\d{2})$/.exec(month);
  const name = match ? MONTHS[Number(match[2]) - 1] : undefined;
  return match && name ? `${name} ${match[1]}` : month;
}

/** An RFC 3339 time as its UTC date: "21 December 2026". '' when it is not a time. */
export function dateLabel(time?: string): string {
  if (!time) return '';
  const d = new Date(time);
  return Number.isNaN(d.getTime()) ? '' : day.format(d);
}

/** A TLD with its dot, in its Unicode form when it has one. */
export function tldLabel(name: string, uLabel?: string): string {
  return `.${uLabel || name}`;
}

/** "a", "a and b", "a, b and c". */
export function listLabel(items: string[]): string {
  if (items.length <= 1) return items.join('');
  return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

/** An application's status as ICANN publishes it, with the processing stage when it has one. */
export function applicationStatus(application: { status: string; processingStage?: string }): string {
  return application.processingStage ? `${application.status}, ${application.processingStage}` : application.status;
}

/**
 * A source file's address as a link: only an https address is one, and the
 * host is the address's own, so a link never says it opens a site it does not.
 */
export function sourceLink(url?: string): { href: string; host: string } | undefined {
  if (!url) return undefined;
  try {
    const parsed = new URL(url);
    return parsed.protocol === 'https:' ? { href: parsed.href, host: parsed.hostname.replace(/^www\./, '') } : undefined;
  } catch {
    return undefined;
  }
}
