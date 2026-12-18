/** Number formatting for the operator workspace. One place, so every figure agrees. */

const integer = new Intl.NumberFormat('en-US');
const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 });
const percent = new Intl.NumberFormat('en-US', { maximumFractionDigits: 1, minimumFractionDigits: 1 });

/** 1,284,650 */
export function formatCount(n: number): string {
  return integer.format(n);
}

/** 1.3M, for tight columns. */
export function formatCompact(n: number): string {
  return compact.format(n);
}

/** +120, −35 and 0. The minus is a real minus sign, which lines up in tabular figures. */
export function formatSigned(n: number): string {
  if (n > 0) return `+${integer.format(n)}`;
  if (n < 0) return `−${integer.format(Math.abs(n))}`;
  return '0';
}

/** +2.1%, −1.3%. */
export function formatSignedPercent(fraction: number): string {
  const value = percent.format(Math.abs(fraction) * 100);
  if (Number(value) === 0) return '0.0%';
  return `${fraction > 0 ? '+' : '−'}${value}%`;
}

/**
 * The change from `before` to `now` as a fraction of `before`, or null when
 * there is nothing to compare against (no baseline, or a baseline of zero).
 */
export function relativeChange(now: number, before: number | null | undefined): number | null {
  if (before === null || before === undefined || before === 0) return null;
  return (now - before) / Math.abs(before);
}

/** A TLD with its dot: "shop" → ".shop". */
export function dotted(tld: string): string {
  return tld.startsWith('.') ? tld : `.${tld}`;
}
