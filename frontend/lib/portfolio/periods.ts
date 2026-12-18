/**
 * The reporting periods and comparison baselines the operator workspace
 * offers, and the windows they stand for.
 *
 * A window is [from, to): `from` is included and `to` is not, which is how the
 * analytics endpoint reads it. Everything is UTC, because the registry's dates
 * are.
 */

import type { AnalyticsBucket } from '@/lib/api/analytics';

export type PeriodId = 'mtd' | 'last-month' | '30d' | '90d' | '12m';
export type CompareId = 'previous' | 'last-year' | 'none';

export interface Window {
  from: Date;
  to: Date;
  bucket: AnalyticsBucket;
}

export const PERIODS: { id: PeriodId; label: string; phrase: string }[] = [
  { id: 'mtd', label: 'Month to date', phrase: 'this month' },
  { id: 'last-month', label: 'Last month', phrase: 'last month' },
  { id: '30d', label: 'Last 30 days', phrase: 'in the last 30 days' },
  { id: '90d', label: 'Last 90 days', phrase: 'in the last 90 days' },
  { id: '12m', label: 'Last 12 months', phrase: 'in the last 12 months' },
];

export const COMPARISONS: { id: CompareId; label: string; short: string }[] = [
  { id: 'previous', label: 'Compare with previous period', short: 'vs prev. period' },
  { id: 'last-year', label: 'Compare with same period last year', short: 'vs last year' },
  { id: 'none', label: 'No comparison', short: '' },
];

export const DEFAULT_PERIOD: PeriodId = 'mtd';
export const DEFAULT_COMPARE: CompareId = 'previous';

export function isPeriodId(value: string | null | undefined): value is PeriodId {
  return PERIODS.some((p) => p.id === value);
}

export function isCompareId(value: string | null | undefined): value is CompareId {
  return COMPARISONS.some((c) => c.id === value);
}

export function periodLabel(id: PeriodId): string {
  return PERIODS.find((p) => p.id === id)!.label;
}

export function periodPhrase(id: PeriodId): string {
  return PERIODS.find((p) => p.id === id)!.phrase;
}

export function compareShortLabel(id: CompareId): string {
  return COMPARISONS.find((c) => c.id === id)!.short;
}

const DAY = 24 * 60 * 60 * 1000;

function startOfUTCDay(d: Date): Date {
  return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()));
}

function startOfUTCMonth(d: Date, monthOffset = 0): Date {
  return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + monthOffset, 1));
}

/**
 * The window a period stands for, as of `now`.
 *
 * Periods that reach "to date" end at the start of tomorrow (UTC), not at the
 * current instant: the window is then the same for every request made today,
 * so the answer can be cached and today's registrations are still counted.
 */
export function windowFor(period: PeriodId, now: Date = new Date()): Window {
  const tomorrow = new Date(startOfUTCDay(now).getTime() + DAY);
  switch (period) {
    case 'mtd':
      return { from: startOfUTCMonth(now), to: tomorrow, bucket: 'day' };
    case 'last-month':
      return { from: startOfUTCMonth(now, -1), to: startOfUTCMonth(now), bucket: 'day' };
    case '30d':
      return { from: new Date(tomorrow.getTime() - 30 * DAY), to: tomorrow, bucket: 'day' };
    case '90d':
      return { from: new Date(tomorrow.getTime() - 90 * DAY), to: tomorrow, bucket: 'day' };
    case '12m':
      // Whole months, the current one included: twelve points.
      return { from: startOfUTCMonth(now, -11), to: tomorrow, bucket: 'month' };
  }
}

/**
 * The window to compare against, or null for no comparison.
 *
 * "Previous" is the stretch of the same length that ends where the window
 * starts. "Last year" is the same dates one year earlier.
 */
export function comparisonWindow(window: Window, compare: CompareId): Window | null {
  switch (compare) {
    case 'none':
      return null;
    case 'previous': {
      const length = window.to.getTime() - window.from.getTime();
      return { from: new Date(window.from.getTime() - length), to: window.from, bucket: window.bucket };
    }
    case 'last-year': {
      const back = (d: Date) =>
        new Date(Date.UTC(d.getUTCFullYear() - 1, d.getUTCMonth(), d.getUTCDate()));
      return { from: back(window.from), to: back(window.to), bucket: window.bucket };
    }
  }
}
