import type { ContactListParams } from '@/lib/types/contact';

/**
 * The filters of the contacts list as the page holds them, how they are kept
 * in the address, and the list parameters they ask the API for (ADR 0033).
 * The list and its count both read `contactListParams`, so they ask for the
 * same contacts.
 */

export const ALL = 'all';

/** The shortest text the API searches for; shorter is refused, so it is not sent. */
export const SEARCH_MIN = 3;

export interface ContactFilters {
  q: string;
  clid: string;
  /** used, unused or ALL. */
  usage: string;
  /** A status the contact carries, or ALL. */
  status: string;
  /** Days old the contact is at least, or ALL. */
  age: string;
  /** A country code, or empty. */
  country: string;
  sort: string;
}

export const EMPTY_FILTERS: ContactFilters = {
  q: '',
  clid: ALL,
  usage: ALL,
  status: ALL,
  age: ALL,
  country: '',
  sort: 'newest',
};

export const USAGE_OPTIONS: { value: string; label: string; hint?: string }[] = [
  { value: 'used', label: 'In use', hint: 'A domain or an open launch application names it' },
  { value: 'unused', label: 'Unused', hint: 'Nothing names it; created before today' },
];

/** The statuses the list can be narrowed to, as the API names them. Not linked: that is Usage. */
export const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: 'ok', label: 'OK' },
  { value: 'clientUpdateProhibited', label: 'Client update prohibited' },
  { value: 'serverUpdateProhibited', label: 'Server update prohibited' },
  { value: 'clientDeleteProhibited', label: 'Client delete prohibited' },
  { value: 'serverDeleteProhibited', label: 'Server delete prohibited' },
  { value: 'clientTransferProhibited', label: 'Client transfer prohibited' },
  { value: 'serverTransferProhibited', label: 'Server transfer prohibited' },
  { value: 'pendingCreate', label: 'Pending create' },
  { value: 'pendingUpdate', label: 'Pending update' },
  { value: 'pendingTransfer', label: 'Pending transfer' },
  { value: 'pendingDelete', label: 'Pending delete' },
];

export const AGE_OPTIONS: { value: string; label: string }[] = [
  { value: '30', label: 'Older than 30 days' },
  { value: '90', label: 'Older than 90 days' },
  { value: '365', label: 'Older than a year' },
];

/** The list is in ROID order, which is the order contacts were made in. */
export const SORT_OPTIONS: { value: string; label: string; order: 'asc' | 'desc' }[] = [
  { value: 'newest', label: 'Newest', order: 'desc' },
  { value: 'oldest', label: 'Oldest', order: 'asc' },
];

/** Each filter's key in the address. */
const URL_KEYS: Record<keyof ContactFilters, string> = {
  q: 'q',
  clid: 'clid',
  usage: 'usage',
  status: 'status',
  age: 'age',
  country: 'country',
  sort: 'sort',
};

const KEYS = Object.keys(URL_KEYS) as (keyof ContactFilters)[];

/** The filters an address asks for; what it does not name is unset. */
export function filtersFromSearch(search: URLSearchParams): ContactFilters {
  const f: ContactFilters = { ...EMPTY_FILTERS };
  for (const key of KEYS) {
    const raw = search.get(URL_KEYS[key]);
    if (raw !== null && raw !== '') f[key] = raw;
  }
  // A value the selectors do not offer would show as a blank choice.
  if (!USAGE_OPTIONS.some((o) => o.value === f.usage)) f.usage = ALL;
  if (!STATUS_OPTIONS.some((o) => o.value === f.status)) f.status = ALL;
  if (!AGE_OPTIONS.some((o) => o.value === f.age)) f.age = ALL;
  if (!SORT_OPTIONS.some((o) => o.value === f.sort)) f.sort = EMPTY_FILTERS.sort;
  f.country = /^[a-z]{2}$/i.test(f.country) ? f.country.toUpperCase() : '';
  return f;
}

/** The address query for a set of filters: only what differs from unset. */
export function filtersToSearch(f: ContactFilters): URLSearchParams {
  const sp = new URLSearchParams();
  for (const key of KEYS) {
    if (f[key] !== EMPTY_FILTERS[key]) sp.set(URL_KEYS[key], f[key]);
  }
  return sp;
}

/** Whether any filter narrows the list. The order does not. */
export function isFiltered(f: ContactFilters): boolean {
  return KEYS.some((key) => key !== 'sort' && f[key].trim() !== EMPTY_FILTERS[key]);
}

/** Whether the search is typed but still too short to be asked. */
export function searchTooShort(f: ContactFilters): boolean {
  const q = f.q.trim();
  return q.length > 0 && Array.from(q).length < SEARCH_MIN;
}

/** Midnight UTC of the day `days` from today, as the API takes a time. */
function dayFromToday(today: Date, days: number): string {
  const d = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() + days));
  return d.toISOString().replace('.000Z', 'Z');
}

/**
 * The list parameters a set of filters asks for. Ages are turned into times
 * at day precision, so the same filters ask the same question all day.
 *
 * Unused contacts leave out today's: a registrar makes a contact moments
 * before the domain that uses it, and until then it looks abandoned.
 */
export function contactListParams(f: ContactFilters, today: Date = new Date()): ContactListParams {
  const p: ContactListParams = {};
  const q = f.q.trim();
  if (q && !searchTooShort(f)) p.q = q;
  if (f.clid !== ALL) p.clid_equals = f.clid;
  if (f.usage === 'used' || f.usage === 'unused') p.usage = f.usage;
  if (f.status !== ALL) p.status = f.status;
  if (f.country) p.country_equals = f.country;
  if (f.age !== ALL) p.created_before = dayFromToday(today, -Number(f.age));
  else if (f.usage === 'unused') p.created_before = dayFromToday(today, 0);
  p.sort_order = SORT_OPTIONS.find((o) => o.value === f.sort)?.order ?? 'desc';
  return p;
}

/** The parameters without the order: what a count asks. */
export function contactCountParams(f: ContactFilters, today: Date = new Date()): ContactListParams {
  const p = contactListParams(f, today);
  delete p.sort_order;
  return p;
}

/** The whole view in a line, for a pinned view's name. */
export function filterSummary(f: ContactFilters): string {
  const parts: string[] = [];
  if (f.q.trim()) parts.push(`“${f.q.trim()}”`);
  if (f.clid !== ALL) parts.push(f.clid);
  if (f.usage !== ALL) parts.push(USAGE_OPTIONS.find((o) => o.value === f.usage)?.label ?? f.usage);
  if (f.status !== ALL) parts.push(STATUS_OPTIONS.find((o) => o.value === f.status)?.label ?? f.status);
  if (f.age !== ALL) parts.push(AGE_OPTIONS.find((o) => o.value === f.age)?.label ?? f.age);
  if (f.country) parts.push(f.country);
  if (f.sort !== EMPTY_FILTERS.sort) parts.push(SORT_OPTIONS.find((o) => o.value === f.sort)?.label ?? f.sort);
  return parts.join(' · ');
}

/**
 * How a count reads: exact, "about 2.4M" when it is the database's estimate,
 * "more than 100,000" when counting stopped and there is no estimate.
 */
export function countLabel(count: { Count: number; Capped?: boolean; Estimated?: boolean }, format: (n: number) => string): string {
  if (count.Estimated) return `about ${format(count.Count)}`;
  if (count.Capped) return `more than ${format(count.Count)}`;
  return format(count.Count);
}
