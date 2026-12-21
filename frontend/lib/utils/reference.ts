import type { GTLDApplication, GTLDContract, ReferenceOperator, ReferenceTLDType } from '@/lib/api/reference';

/** Where a contracted gTLD stands, from the dates and flags ICANN publishes. */
export type GTLDContractState = 'terminated' | 'removed' | 'delegated' | 'contracted';

export function gtldContractState(c: GTLDContract): GTLDContractState {
  if (c.contractTerminated) return 'terminated';
  if (c.removedOn) return 'removed';
  if (c.delegatedOn) return 'delegated';
  return 'contracted';
}

/**
 * The calendar date of a reference timestamp. ICANN publishes dates without a
 * time; the API sends them as midnight UTC, so formatting them in the
 * browser's zone would show the day before west of Greenwich.
 */
export function referenceDate(value?: string | null): string {
  return value ? value.slice(0, 10) : '';
}

/**
 * Whether a name can be looked up in the reference data: one DNS label. A
 * second-level zone such as co.uk is not a TLD and has no entry.
 */
export function isReferenceLookupName(name: string): boolean {
  const n = name.trim().toLowerCase();
  return n.length >= 2 && n.length <= 63 && /^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(n);
}

function foldOperatorName(name: string): string {
  return name
    .normalize('NFKD')
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, '');
}

/**
 * Whether two operator names are the same company written differently:
 * "VeriSign, Inc." and "Verisign Inc". Only case, accents, spacing and
 * punctuation are ignored, so a mismatch is worth showing and a match is not
 * a guess.
 */
export function sameOperatorName(a?: string | null, b?: string | null): boolean {
  if (!a || !b) return false;
  const fa = foldOperatorName(a);
  return fa !== '' && fa === foldOperatorName(b);
}

/** How each source is named and credited on screen, by its key. */
export const REFERENCE_SOURCES: Record<string, { label: string; publisher: string; file: string; about: string }> = {
  'icann-gtlds': {
    label: 'Contracted gTLDs',
    publisher: 'ICANN',
    file: 'gtlds.json',
    about: 'Every gTLD with a Registry Agreement, past or present, and the operator that signed it.',
  },
  'iana-tlds': {
    label: 'Root zone TLDs',
    publisher: 'IANA',
    file: 'tlds-alpha-by-domain.txt',
    about: 'Every top-level domain in the root zone, country-code TLDs included.',
  },
  'iana-rdap-bootstrap': {
    label: 'RDAP services',
    publisher: 'IANA',
    file: 'dns.json',
    about: "Where each TLD's own RDAP service answers.",
  },
  'iana-rdap': {
    label: 'Root zone records',
    publisher: 'IANA',
    file: 'RDAP records',
    about:
      "IANA's record of each TLD: manager, contacts, name servers and DS records. Read one TLD a second on the schedule only, so Fetch now leaves it as it is.",
  },
  'icann-gtld-applications': {
    label: '2026 round applications',
    publisher: 'ICANN',
    file: 'applications CSV',
    about:
      'The strings applied for in the 2026 round of new gTLDs and who applied for them. Uploaded by an administrator: Fetch now leaves it as it is.',
  },
};

/** The key of the one source that is uploaded instead of fetched. */
export const GTLD_APPLICATIONS_SOURCE = 'icann-gtld-applications';

/** Where ICANN shows the 2026 round applications and offers the CSV. */
export const GTLD_APPLICATIONS_PAGE = 'https://newgtldprogram-aps.icann.org/applications';

/** The largest export the API takes, in bytes. */
export const GTLD_APPLICATIONS_MAX_BYTES = 8 * 1024 * 1024;

/** ICANN's status for an application that is still in the round. */
export const GTLD_APPLICATION_ACTIVE = 'Active';

/**
 * The applications still in the round. Only these feed a suggestion: a
 * withdrawn or deactivated application is history.
 */
export function activeGTLDApplications(applications?: GTLDApplication[] | null): GTLDApplication[] {
  return (applications ?? []).filter((a) => a.status === GTLD_APPLICATION_ACTIVE);
}

/**
 * Whether the reference data knows an organisation only as an applicant of
 * the 2026 round: it holds no Registry Agreement, so it is not an operator
 * yet. An API that does not say is taken to list contracted operators only.
 */
export function isApplicantOnly(operator: ReferenceOperator): boolean {
  return operator.contracted === false;
}

/** The file name an upload was stored under, from its status URL. */
export function uploadedFileName(url?: string | null): string {
  return url?.startsWith('upload:') ? url.slice('upload:'.length) : '';
}

/** A TLD type as it is written on a badge. */
export function tldTypeLabel(type?: string | null): string {
  switch (type) {
    case 'generic':
      return 'gTLD';
    case 'country-code':
      return 'ccTLD';
    case 'second-level':
      return 'SLD';
    default:
      return '';
  }
}

/**
 * The type a new TLD gets when nobody says: what the API itself guesses from
 * the name. Two letters are a country code, a dot makes a second-level zone.
 */
export function guessTLDType(name: string): ReferenceTLDType | null {
  if (!name) return null;
  if (name.length === 2) return 'country-code';
  if (name.includes('.')) return 'second-level';
  return 'generic';
}

export function referenceSourceLabel(source: string): string {
  const s = REFERENCE_SOURCES[source];
  return s ? `${s.publisher} ${s.file}` : source;
}

/** ICANN's public page for a gTLD's Registry Agreement. */
export function icannAgreementUrl(tld: string): string {
  return `https://www.icann.org/en/registry-agreements/details/${encodeURIComponent(tld)}`;
}

/** IANA's root zone database entry for a TLD. */
export function ianaRootUrl(tld: string): string {
  return `https://www.iana.org/domains/root/db/${encodeURIComponent(tld)}.html`;
}

/**
 * Legal forms that say nothing about which company a name means, folded the
 * way operatorNameTokens folds them: "B.V." is "bv", "S.à r.l." is "sarl".
 */
const LEGAL_SUFFIXES = new Set([
  'inc', 'incorporated', 'ltd', 'limited', 'llc', 'llp', 'lp', 'plc', 'corp', 'corporation', 'co', 'company',
  'gmbh', 'ag', 'kg', 'bv', 'nv', 'sa', 'sas', 'sarl', 'srl', 'spa', 'se', 'ab', 'as', 'oy', 'aps',
  'pty', 'pte', 'pvt', 'kk', 'sl',
]);

/**
 * The words of an operator name that identify the company: lower-case,
 * without accents or punctuation, and without its legal form. Dotted
 * abbreviations are read as one word, so "B.V." and "BV" are the same. A name
 * made only of legal forms keeps them, so it still has something to compare.
 */
export function operatorNameTokens(name: string): string[] {
  const words = name
    .normalize('NFKD')
    .replace(/\p{M}+/gu, '')
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);

  // "s", "a", "r", "l" → "sarl"
  const merged: string[] = [];
  let letters = '';
  for (const w of words) {
    if (w.length === 1) {
      letters += w;
      continue;
    }
    if (letters) merged.push(letters);
    letters = '';
    merged.push(w);
  }
  if (letters) merged.push(letters);

  const unique = [...new Set(merged)];
  const telling = unique.filter((w) => !LEGAL_SUFFIXES.has(w));
  return telling.length > 0 ? telling : unique;
}

/**
 * How close two operator names are, from 0 (no word in common) to 1 (the same
 * words once legal forms are dropped): the share of their distinct words that
 * both have.
 */
export function operatorNameCloseness(a: string, b: string): number {
  const ta = operatorNameTokens(a);
  const tb = new Set(operatorNameTokens(b));
  if (ta.length === 0 || tb.size === 0) return 0;
  const shared = ta.filter((w) => tb.has(w)).length;
  return shared / (ta.length + tb.size - shared);
}

/** Below this, two names share too little to be offered as the same company. */
export const CLOSE_OPERATOR_NAME = 0.5;

/**
 * The candidates whose name is closest to `target`, best first, for offering
 * as "close match". Only those at or above `min` are returned, at most
 * `limit`; equally close candidates keep the order they came in. This ranks
 * guesses: sameOperatorName is what decides that two names are one company.
 */
export function rankByOperatorName<T>(
  target: string,
  candidates: readonly T[],
  nameOf: (candidate: T) => string,
  { limit = 2, min = CLOSE_OPERATOR_NAME }: { limit?: number; min?: number } = {},
): T[] {
  return candidates
    .map((candidate, index) => ({ candidate, index, score: operatorNameCloseness(target, nameOf(candidate)) }))
    .filter((r) => r.score >= min)
    .sort((x, y) => y.score - x.score || x.index - y.index)
    .slice(0, limit)
    .map((r) => r.candidate);
}
