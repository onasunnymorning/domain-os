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

/** A filter kept behind "Filter": shown as a chip once it is set. */
export interface FilterChip {
  id: string;
  /** The heading it sits under in the menu. */
  group: 'Name' | 'Dates' | 'Linked to' | 'State';
  /** Its name in the menu. */
  label: string;
  /** The filter values it owns; clearing the chip unsets them. */
  keys: (keyof DomainFilters)[];
  /** On or off, with nothing to type: picking it in the menu sets it. */
  toggle?: boolean;
}

/**
 * Every filter that is not at hand in the bar, in menu order. The search,
 * the registrar, the TLD and the status are in the bar and are not chips.
 */
export const FILTER_CHIPS: FilterChip[] = [
  { id: 'exact', group: 'Name', label: 'Exact match', keys: ['exact'], toggle: true },
  { id: 'idn', group: 'Name', label: 'IDN only', keys: ['idn'], toggle: true },
  { id: 'created', group: 'Dates', label: 'Created', keys: ['createdAfter', 'createdBefore'] },
  { id: 'expires', group: 'Dates', label: 'Expires', keys: ['expiresAfter', 'expiresBefore'] },
  { id: 'transferred', group: 'Dates', label: 'Transferred', keys: ['transferred'] },
  { id: 'contact', group: 'Linked to', label: 'Contact', keys: ['contact'] },
  { id: 'nameserver', group: 'Linked to', label: 'Nameserver', keys: ['nameserver'] },
  { id: 'family', group: 'Linked to', label: 'Registrar family', keys: ['family'] },
  { id: 'phase', group: 'Linked to', label: 'Registration phase', keys: ['phase'] },
  { id: 'lifecycle', group: 'State', label: 'Lifecycle', keys: ['lifecycle'] },
  { id: 'dnssec', group: 'State', label: 'DNSSEC', keys: ['dnssec'] },
  { id: 'noNameservers', group: 'State', label: 'No nameservers', keys: ['noNameservers'], toggle: true },
  { id: 'roid', group: 'State', label: 'RoID range', keys: ['roidMin', 'roidMax'] },
];

/** Whether a chip's filter narrows the list as the filters stand. */
export function chipIsSet(chip: FilterChip, f: DomainFilters): boolean {
  return chip.keys.some((key) => {
    const value = f[key];
    return typeof value === 'string' ? value.trim() !== EMPTY_FILTERS[key] : value !== EMPTY_FILTERS[key];
  });
}

/** The chips to show: the filters behind the menu that are set. */
export function activeChips(f: DomainFilters): FilterChip[] {
  return FILTER_CHIPS.filter((chip) => chipIsSet(chip, f));
}

/** The change that unsets a chip's filter. */
export function clearChip(chip: FilterChip): Partial<DomainFilters> {
  const patch: Record<string, string | boolean> = {};
  for (const key of chip.keys) patch[key] = EMPTY_FILTERS[key];
  return patch as Partial<DomainFilters>;
}

/** A range as words: "Created from … to …", "from …", "until …". */
function rangePhrase(label: string, from: string, to: string, words: [string, string]): string {
  if (from && to) return `${label} ${from} to ${to}`;
  return from ? `${label} ${words[0]} ${from}` : `${label} ${words[1]} ${to}`;
}

/**
 * A set chip as a phrase, so a row of chips reads as what the list is
 * narrowed to. `familyName` gives a family's display name where it is known.
 */
export function chipPhrase(chip: FilterChip, f: DomainFilters, familyName: (name: string) => string = (n) => n): string {
  switch (chip.id) {
    case 'created':
      return rangePhrase('Created', f.createdAfter, f.createdBefore, ['from', 'until']);
    case 'expires':
      return rangePhrase('Expires', f.expiresAfter, f.expiresBefore, ['from', 'until']);
    case 'roid':
      return rangePhrase('RoID', f.roidMin.trim(), f.roidMax.trim(), ['above', 'below']);
    case 'transferred':
      return `Transferred in the ${(TRANSFERRED_OPTIONS.find((o) => o.value === f.transferred)?.label ?? `last ${f.transferred} days`).toLowerCase()}`;
    case 'contact':
      return `Contact ${f.contact.trim()}`;
    case 'nameserver':
      return `Nameserver ${f.nameserver.trim()}`;
    case 'family':
      return `Family ${familyName(f.family)}`;
    case 'phase':
      return `Phase ${f.phase.trim()}`;
    case 'lifecycle':
      return LIFECYCLE_OPTIONS.find((o) => o.value === f.lifecycle)?.label ?? f.lifecycle;
    case 'dnssec':
      return f.dnssec === 'signed' ? 'DNSSEC signed' : 'DNSSEC unsigned';
    default:
      return chip.label;
  }
}

/**
 * The whole view in a line, for a pinned view's name: what is searched for,
 * the registrar, the TLD, the status, then each chip.
 */
export function filterSummary(f: DomainFilters, familyName?: (name: string) => string): string {
  const parts: string[] = [];
  if (f.name.trim()) parts.push(`“${f.name.trim()}”`);
  if (f.clid !== ALL) parts.push(f.clid);
  if (f.tld !== ALL) parts.push(`.${f.tld}`);
  if (f.status !== ALL) parts.push(STATUS_OPTIONS.find((o) => o.value === f.status)?.label ?? f.status);
  for (const chip of activeChips(f)) parts.push(chipPhrase(chip, f, familyName));
  const sort = SORT_OPTIONS.find((o) => o.value === f.sort);
  if (sort && f.sort !== EMPTY_FILTERS.sort) parts.push(sort.label);
  return parts.join(' · ');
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
