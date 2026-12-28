import type { HostListParams, HostNameListParams } from '@/lib/types/host';

/**
 * The filters of the hosts list and of the host names list as the pages hold
 * them, how they are kept in the address, and the list parameters they ask
 * the API for (ADR 0034). The list and its count both read `hostListParams`,
 * so they ask for the same hosts.
 */

export const ALL = 'all';

/** The shortest text the API searches for; shorter is refused, so it is not sent. */
export const SEARCH_MIN = 3;

export interface HostFilters {
  /** Part of a name, or a whole IP address. */
  q: string;
  /** Exactly this host name, or empty: one host for each registrar that made it. */
  name: string;
  clid: string;
  /** used, unused or ALL. */
  usage: string;
  /** A status the host carries, or ALL. */
  status: string;
  /** Days old the host is at least, or ALL. */
  age: string;
  sort: string;
}

export const EMPTY_FILTERS: HostFilters = {
  q: '',
  name: '',
  clid: ALL,
  usage: ALL,
  status: ALL,
  age: ALL,
  sort: 'newest',
};

export const USAGE_OPTIONS: { value: string; label: string; hint?: string }[] = [
  { value: 'used', label: 'In use', hint: 'A domain or an open launch application uses it' },
  { value: 'unused', label: 'Unused', hint: 'Nothing uses it; created before today' },
];

/** The statuses the list can be narrowed to, as the API names them. Not linked: that is Usage. */
export const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: 'ok', label: 'OK' },
  { value: 'clientUpdateProhibited', label: 'Client update prohibited' },
  { value: 'serverUpdateProhibited', label: 'Server update prohibited' },
  { value: 'clientDeleteProhibited', label: 'Client delete prohibited' },
  { value: 'serverDeleteProhibited', label: 'Server delete prohibited' },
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

/** The list is in ROID order, which is the order hosts were made in. */
export const SORT_OPTIONS: { value: string; label: string; order: 'asc' | 'desc' }[] = [
  { value: 'newest', label: 'Newest', order: 'desc' },
  { value: 'oldest', label: 'Oldest', order: 'asc' },
];

/** Each filter's key in the address. */
const URL_KEYS: Record<keyof HostFilters, string> = {
  q: 'q',
  name: 'name',
  clid: 'clid',
  usage: 'usage',
  status: 'status',
  age: 'age',
  sort: 'sort',
};

const KEYS = Object.keys(URL_KEYS) as (keyof HostFilters)[];

/** Whether text reads as an IPv4 or IPv6 address. The API decides; this only keeps nonsense out of a request. */
export function looksLikeAddress(text: string): boolean {
  return /^(\d{1,3}\.){3}\d{1,3}$/.test(text) || (/^[0-9a-f:.]+$/i.test(text) && text.includes(':'));
}

/** The filters an address asks for; what it does not name is unset. */
export function filtersFromSearch(search: URLSearchParams): HostFilters {
  const f: HostFilters = { ...EMPTY_FILTERS };
  for (const key of KEYS) {
    const raw = search.get(URL_KEYS[key]);
    if (raw !== null && raw !== '') f[key] = raw;
  }
  // A value the selectors do not offer would show as a blank choice.
  if (!USAGE_OPTIONS.some((o) => o.value === f.usage)) f.usage = ALL;
  if (!STATUS_OPTIONS.some((o) => o.value === f.status)) f.status = ALL;
  if (!AGE_OPTIONS.some((o) => o.value === f.age)) f.age = ALL;
  if (!SORT_OPTIONS.some((o) => o.value === f.sort)) f.sort = EMPTY_FILTERS.sort;
  f.name = f.name.trim().toLowerCase().replace(/\.$/, '');
  return f;
}

/** The address query for a set of filters: only what differs from unset. */
export function filtersToSearch(f: HostFilters): URLSearchParams {
  const sp = new URLSearchParams();
  for (const key of KEYS) {
    if (f[key] !== EMPTY_FILTERS[key]) sp.set(URL_KEYS[key], f[key]);
  }
  return sp;
}

/** Whether any filter narrows the list. The order does not. */
export function isFiltered(f: HostFilters): boolean {
  return KEYS.some((key) => key !== 'sort' && f[key].trim() !== EMPTY_FILTERS[key]);
}

/** Whether the search is typed but still too short to be asked. */
export function searchTooShort(f: { q: string }): boolean {
  const q = f.q.trim();
  return q.length > 0 && Array.from(q).length < SEARCH_MIN && !looksLikeAddress(q);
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
 * Unused hosts leave out today's: a registrar makes a host moments before
 * the domain that uses it, and until then it looks abandoned.
 */
export function hostListParams(f: HostFilters, today: Date = new Date()): HostListParams {
  const p: HostListParams = {};
  const q = f.q.trim();
  // The one search field takes a name or an address: an address is matched
  // whole, by the hosts that have it.
  if (looksLikeAddress(q)) p.address = q;
  else if (q && !searchTooShort(f)) p.q = q;
  if (f.name) p.name_equals = f.name;
  if (f.clid !== ALL) p.clid_equals = f.clid;
  if (f.usage === 'used' || f.usage === 'unused') p.usage = f.usage;
  if (f.status !== ALL) p.status = f.status;
  if (f.age !== ALL) p.created_before = dayFromToday(today, -Number(f.age));
  else if (f.usage === 'unused') p.created_before = dayFromToday(today, 0);
  p.sort_order = SORT_OPTIONS.find((o) => o.value === f.sort)?.order ?? 'desc';
  return p;
}

/** The parameters without the order: what a count asks. */
export function hostCountParams(f: HostFilters, today: Date = new Date()): HostListParams {
  const p = hostListParams(f, today);
  delete p.sort_order;
  return p;
}

/** The whole view in a line, for a pinned view's name. */
export function filterSummary(f: HostFilters): string {
  const parts: string[] = [];
  if (f.q.trim()) parts.push(`“${f.q.trim()}”`);
  if (f.name) parts.push(f.name);
  if (f.clid !== ALL) parts.push(f.clid);
  if (f.usage !== ALL) parts.push(USAGE_OPTIONS.find((o) => o.value === f.usage)?.label ?? f.usage);
  if (f.status !== ALL) parts.push(STATUS_OPTIONS.find((o) => o.value === f.status)?.label ?? f.status);
  if (f.age !== ALL) parts.push(AGE_OPTIONS.find((o) => o.value === f.age)?.label ?? f.age);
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

/** How a row's count of domains reads: exact, or "1,000+" where counting stopped. */
export function domainsLabel(host: { Domains: number; DomainsCapped?: boolean }, format: (n: number) => string): string {
  return `${format(host.Domains)}${host.DomainsCapped ? '+' : ''}`;
}

/** The hosts list narrowed to one name: every registrar's host of it. */
export function hostsOfNameHref(name: string): string {
  return `/hosts?${filtersToSearch({ ...EMPTY_FILTERS, name, sort: 'oldest' }).toString()}`;
}

/** The domain list narrowed to the domains that use a host name, whichever registrar's host. */
export function domainsOfNameHref(name: string): string {
  return `/domains?ns=${encodeURIComponent(name)}`;
}

/** The domain list narrowed to the domains that use one host object, whoever sponsors them. */
export function domainsOfHostHref(roid: string): string {
  return `/domains?ns=${encodeURIComponent(roid)}`;
}

// ---- The host names list ----

export interface HostNameFilters {
  q: string;
  /** shared (more than one registrar) or ALL. */
  held: string;
  /** used, unused or ALL. */
  usage: string;
  sort: string;
}

export const EMPTY_NAME_FILTERS: HostNameFilters = { q: '', held: ALL, usage: ALL, sort: 'domains' };

export const HELD_OPTIONS: { value: string; label: string; hint?: string }[] = [
  { value: 'shared', label: 'Several registrars', hint: 'More than one registrar holds a host of this name' },
];

export const NAME_USAGE_OPTIONS: { value: string; label: string; hint?: string }[] = [
  { value: 'used', label: 'In use', hint: 'At least one domain uses the name' },
  { value: 'unused', label: 'Unused', hint: 'No domain uses the name' },
];

export const NAME_SORT_OPTIONS: { value: string; label: string; by: 'domains' | 'hosts' }[] = [
  { value: 'domains', label: 'Most domains', by: 'domains' },
  { value: 'registrars', label: 'Most registrars', by: 'hosts' },
];

const NAME_KEYS = ['q', 'held', 'usage', 'sort'] as const;

export function nameFiltersFromSearch(search: URLSearchParams): HostNameFilters {
  const f: HostNameFilters = { ...EMPTY_NAME_FILTERS };
  for (const key of NAME_KEYS) {
    const raw = search.get(key);
    if (raw !== null && raw !== '') f[key] = raw;
  }
  if (!HELD_OPTIONS.some((o) => o.value === f.held)) f.held = ALL;
  if (!NAME_USAGE_OPTIONS.some((o) => o.value === f.usage)) f.usage = ALL;
  if (!NAME_SORT_OPTIONS.some((o) => o.value === f.sort)) f.sort = EMPTY_NAME_FILTERS.sort;
  return f;
}

export function nameFiltersToSearch(f: HostNameFilters): URLSearchParams {
  const sp = new URLSearchParams();
  for (const key of NAME_KEYS) {
    if (f[key] !== EMPTY_NAME_FILTERS[key]) sp.set(key, f[key]);
  }
  return sp;
}

export function isNameFiltered(f: HostNameFilters): boolean {
  return f.q.trim() !== '' || f.held !== ALL || f.usage !== ALL;
}

export function hostNameListParams(f: HostNameFilters): HostNameListParams {
  const p: HostNameListParams = {};
  const q = f.q.trim();
  if (q && !searchTooShort(f)) p.q = q;
  if (f.held === 'shared') p.shared = true;
  if (f.usage === 'used' || f.usage === 'unused') p.usage = f.usage;
  p.sort_by = NAME_SORT_OPTIONS.find((o) => o.value === f.sort)?.by ?? 'domains';
  return p;
}

export function nameFilterSummary(f: HostNameFilters): string {
  const parts: string[] = [];
  if (f.q.trim()) parts.push(`“${f.q.trim()}”`);
  if (f.held !== ALL) parts.push(HELD_OPTIONS.find((o) => o.value === f.held)?.label ?? f.held);
  if (f.usage !== ALL) parts.push(NAME_USAGE_OPTIONS.find((o) => o.value === f.usage)?.label ?? f.usage);
  if (f.sort !== EMPTY_NAME_FILTERS.sort) parts.push(NAME_SORT_OPTIONS.find((o) => o.value === f.sort)?.label ?? f.sort);
  return parts.join(' · ');
}
