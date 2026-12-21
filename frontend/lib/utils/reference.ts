import type { GTLDContract } from '@/lib/api/reference';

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
};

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
