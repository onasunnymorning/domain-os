/**
 * How a TLD's configuration is put into words: its type, the phase that
 * governs it now, and its prices. Shared by the overview's TLD block and the
 * TLDs directory so the two never describe one TLD differently.
 */

import type { Phase } from '@/lib/types/phase';

export const TLD_TYPE_LABEL: Record<string, string> = {
  generic: 'gTLD',
  'country-code': 'ccTLD',
  'second-level': 'SLD',
};

export function tldTypeLabel(type: string): string {
  return TLD_TYPE_LABEL[type] ?? type;
}

/** The phase that governs registrations now: a running launch phase, else GA. */
export function currentPhase(phases: Phase[]): Phase | undefined {
  return phases.find((p) => p.type === 'Launch') ?? phases.find((p) => p.type === 'GA');
}

/** A price kept in minor units, shown in whole units when it has no cents. */
export function formatPrice(minor: number, currency: string): string {
  const amount = minor / 100;
  try {
    return new Intl.NumberFormat('en-US', {
      style: 'currency',
      currency,
      minimumFractionDigits: Number.isInteger(amount) ? 0 : 2,
    }).format(amount);
  } catch {
    return `${currency} ${amount.toFixed(2)}`;
  }
}
