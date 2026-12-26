import type { DomainListParams } from '@/lib/types/domain';

/**
 * The filters of the domains list as the page holds them, how they are kept
 * in the address, and the list parameters they ask the API for. The list, its
 * count and its export all read `domainListParams`, so they ask for the same
 * domains.
 */

export const ALL = 'all';

export interface DomainFilters {
  name: string;
  exact: boolean;
  clid: string;
  tld: string;
  /** An EPP status the domain carries, or ALL. */
  status: string;
  /** A lifecycle stage, an "expiring within" preset, or ALL. */
  lifecycle: string;
  sort: string;
  roidMin: string;
  roidMax: string;
  createdAfter: string;
  createdBefore: string;
  expiresAfter: string;
  expiresBefore: string;
  contact: string;
  nameserver: string;
  /** signed, unsigned or ALL. */
  dnssec: string;
  family: string;
  phase: string;
  /** Days back the domain last changed registrar within, or ALL. */
  transferred: string;
  noNameservers: boolean;
  idn: boolean;
}

export const EMPTY_FILTERS: DomainFilters = {
  name: '',
  exact: false,
  clid: ALL,
  tld: ALL,
  status: ALL,
  lifecycle: ALL,
  sort: 'roid',
  roidMin: '',
  roidMax: '',
  createdAfter: '',
  createdBefore: '',
  expiresAfter: '',
  expiresBefore: '',
  contact: '',
  nameserver: '',
  dnssec: ALL,
  family: ALL,
  phase: '',
  transferred: ALL,
  noNameservers: false,
  idn: false,
};

/** The EPP statuses the list can be narrowed to, as the API names them. */
export const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: 'ok', label: 'OK' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'clientHold', label: 'Client hold' },
  { value: 'serverHold', label: 'Server hold' },
  { value: 'clientTransferProhibited', label: 'Client transfer prohibited' },
  { value: 'serverTransferProhibited', label: 'Server transfer prohibited' },
  { value: 'clientUpdateProhibited', label: 'Client update prohibited' },
  { value: 'serverUpdateProhibited', label: 'Server update prohibited' },
  { value: 'clientDeleteProhibited', label: 'Client delete prohibited' },
  { value: 'serverDeleteProhibited', label: 'Server delete prohibited' },
  { value: 'clientRenewProhibited', label: 'Client renew prohibited' },
  { value: 'serverRenewProhibited', label: 'Server renew prohibited' },
  { value: 'pendingCreate', label: 'Pending create' },
  { value: 'pendingRenew', label: 'Pending renew' },
  { value: 'pendingTransfer', label: 'Pending transfer' },
  { value: 'pendingUpdate', label: 'Pending update' },
  { value: 'pendingRestore', label: 'Pending restore' },
  { value: 'pendingDelete', label: 'Pending delete' },
];

/** "Expiring within N days": presets the page turns into an expiry range. */
const EXPIRING: Record<string, number> = { expiring_30: 30, expiring_90: 90 };

/** Lifecycle stages the API knows, and the expiring presets beside them. */
export const LIFECYCLE_OPTIONS: { value: string; label: string; hint?: string }[] = [
  { value: 'expiring_30', label: 'Expiring within 30 days' },
  { value: 'expiring_90', label: 'Expiring within 90 days' },
  { value: 'expired', label: 'Expired', hint: 'Past expiry, not being deleted' },
  { value: 'add_grace', label: 'Add grace period' },
  { value: 'renew_grace', label: 'Renew grace period' },
  { value: 'auto_renew_grace', label: 'Auto-renew grace period' },
  { value: 'transfer_grace', label: 'Transfer grace period' },
  { value: 'redemption', label: 'Redemption', hint: 'Deleted, still restorable' },
  { value: 'pending_purge', label: 'Pending purge', hint: 'Deleted, no longer restorable' },
  { value: 'pending_restore', label: 'Pending restore' },
];

/** The orders the list offers: what the API sorts by, and which way. */
export const SORT_OPTIONS: { value: string; label: string; by?: string; order?: 'asc' | 'desc' }[] = [
  { value: 'roid', label: 'RoID' },
  { value: 'expiry_asc', label: 'Expiring soonest', by: 'expiry', order: 'asc' },
  { value: 'expiry_desc', label: 'Expiring latest', by: 'expiry', order: 'desc' },
  { value: 'created_desc', label: 'Newest', by: 'created', order: 'desc' },
  { value: 'created_asc', label: 'Oldest', by: 'created', order: 'asc' },
  { value: 'name_asc', label: 'Name A–Z', by: 'name', order: 'asc' },
  { value: 'name_desc', label: 'Name Z–A', by: 'name', order: 'desc' },
];

export const TRANSFERRED_OPTIONS: { value: string; label: string }[] = [
  { value: '7', label: 'Last 7 days' },
  { value: '30', label: 'Last 30 days' },
  { value: '90', label: 'Last 90 days' },
];

/** Each filter's key in the address. */
const URL_KEYS: Record<keyof DomainFilters, string> = {
  name: 'q',
  exact: 'exact',
  clid: 'clid',
  tld: 'tld',
  status: 'status',
  lifecycle: 'lifecycle',
  sort: 'sort',
  roidMin: 'roidMin',
  roidMax: 'roidMax',
  createdAfter: 'createdAfter',
  createdBefore: 'createdBefore',
  expiresAfter: 'expiresAfter',
  expiresBefore: 'expiresBefore',
  contact: 'contact',
  nameserver: 'ns',
  dnssec: 'dnssec',
  family: 'family',
  phase: 'phase',
  transferred: 'transferred',
  noNameservers: 'noNs',
  idn: 'idn',
};

const KEYS = Object.keys(URL_KEYS) as (keyof DomainFilters)[];

/** The filters an address asks for; what it does not name is unset. */
export function filtersFromSearch(search: URLSearchParams): DomainFilters {
  const f: Record<string, string | boolean> = { ...EMPTY_FILTERS };
  for (const key of KEYS) {
    const raw = search.get(URL_KEYS[key]);
    if (raw === null || raw === '') continue;
    f[key] = typeof EMPTY_FILTERS[key] === 'boolean' ? raw === '1' : raw;
  }
  const out = f as unknown as DomainFilters;
  // A value the selectors do not offer would show as a blank choice.
  if (!SORT_OPTIONS.some((o) => o.value === out.sort)) out.sort = EMPTY_FILTERS.sort;
  if (out.status !== ALL && !STATUS_OPTIONS.some((o) => o.value === out.status)) out.status = ALL;
  if (out.lifecycle !== ALL && !LIFECYCLE_OPTIONS.some((o) => o.value === out.lifecycle)) out.lifecycle = ALL;
  if (out.transferred !== ALL && !TRANSFERRED_OPTIONS.some((o) => o.value === out.transferred)) out.transferred = ALL;
  if (out.dnssec !== 'signed' && out.dnssec !== 'unsigned') out.dnssec = ALL;
  return out;
}

/** The address query for a set of filters: only what differs from unset. */
export function filtersToSearch(f: DomainFilters): URLSearchParams {
  const sp = new URLSearchParams();
  for (const key of KEYS) {
    const value = f[key];
    if (value === EMPTY_FILTERS[key]) continue;
    sp.set(URL_KEYS[key], typeof value === 'boolean' ? '1' : value);
  }
  return sp;
}

/** Whether any filter narrows the list. The order does not. */
export function isFiltered(f: DomainFilters): boolean {
  return KEYS.some((key) => key !== 'sort' && key !== 'exact' && f[key] !== EMPTY_FILTERS[key]);
}

/** The filters shown only in the second row. */
const MORE_KEYS: (keyof DomainFilters)[] = [
  'roidMin',
  'roidMax',
  'createdAfter',
  'createdBefore',
  'expiresAfter',
  'expiresBefore',
  'contact',
  'nameserver',
  'dnssec',
  'family',
  'phase',
  'transferred',
  'noNameservers',
  'idn',
];

/** Whether a filter of the second row is set, so the row opens with it. */
export function hasMoreFilters(f: DomainFilters): boolean {
  return MORE_KEYS.some((key) => f[key] !== EMPTY_FILTERS[key]);
}

/** Midnight UTC of the day `days` from today, as the API takes a time. */
function dayFromToday(today: Date, days: number): string {
  const d = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() + days));
  return d.toISOString().replace('.000Z', 'Z');
}

/**
 * The list parameters a set of filters asks for. Relative choices (expiring
 * within, transferred in the last) are turned into times at day precision, so
 * the same filters ask the same question all day.
 */
export function domainListParams(f: DomainFilters, today: Date = new Date()): DomainListParams {
  const p: DomainListParams = {};
  const q = f.name.trim();
  if (q) {
    if (f.exact) p.name_equals = q;
    else p.name_like = q;
  }
  if (f.clid !== ALL) p.clid_equals = f.clid;
  if (f.tld !== ALL) p.tld_equals = f.tld;
  if (f.roidMin.trim()) p.roid_greater_than = f.roidMin.trim();
  if (f.roidMax.trim()) p.roid_less_than = f.roidMax.trim();
  if (f.createdAfter) p.created_after = `${f.createdAfter}T00:00:00Z`;
  if (f.createdBefore) p.created_before = `${f.createdBefore}T23:59:59Z`;
  if (f.expiresAfter) p.expires_after = `${f.expiresAfter}T00:00:00Z`;
  if (f.expiresBefore) p.expires_before = `${f.expiresBefore}T23:59:59Z`;

  if (f.status !== ALL) p.status = f.status;
  if (f.lifecycle in EXPIRING) {
    // The preset is an expiry range; a range typed by hand is narrower or
    // different on purpose, and wins where it is set.
    if (!p.expires_after) p.expires_after = dayFromToday(today, 0);
    if (!p.expires_before) p.expires_before = dayFromToday(today, EXPIRING[f.lifecycle]);
  } else if (f.lifecycle !== ALL) {
    p.lifecycle = f.lifecycle;
  }
  if (f.contact.trim()) p.contact_id = f.contact.trim();
  // A domain cannot both have this nameserver and have none.
  if (f.noNameservers) p.no_nameservers = 'true';
  else if (f.nameserver.trim()) p.nameserver = f.nameserver.trim();
  if (f.dnssec !== ALL) p.dnssec = f.dnssec;
  if (f.family !== ALL) p.family_equals = f.family;
  if (f.phase.trim()) p.registration_phase = f.phase.trim();
  if (f.transferred !== ALL) p.transferred_after = dayFromToday(today, -Number(f.transferred));
  if (f.idn) p.idn = 'true';

  const sort = SORT_OPTIONS.find((o) => o.value === f.sort);
  if (sort?.by) {
    p.sort_by = sort.by;
    p.sort_order = sort.order;
  }
  return p;
}

/** The parameters without the order: what a count asks. */
export function domainCountParams(f: DomainFilters, today: Date = new Date()): DomainListParams {
  const p = domainListParams(f, today);
  delete p.sort_by;
  delete p.sort_order;
  return p;
}

/** How a count reads: exact, "100,000+" when capped, "about" when estimated. */
export function countLabel(count: { Count: number; Capped?: boolean; Estimated?: boolean }, format: (n: number) => string): string {
  if (count.Capped) return `${format(count.Count)}+`;
  if (count.Estimated) return `about ${format(count.Count)}`;
  return format(count.Count);
}
