import { describe, expect, it } from 'vitest';
import { comparisonWindow, isCompareId, isPeriodId, windowFor } from '../periods';

const iso = (d: Date) => d.toISOString();
// A Wednesday afternoon, mid-month, in a 31-day month after a 30-day one.
const now = new Date('2026-12-16T15:42:00Z');

describe('windowFor', () => {
  it('month to date runs from the first to the start of tomorrow', () => {
    const w = windowFor('mtd', now);
    expect(iso(w.from)).toBe('2026-12-01T00:00:00.000Z');
    expect(iso(w.to)).toBe('2026-12-17T00:00:00.000Z');
    expect(w.bucket).toBe('day');
  });

  it('last month is the whole previous calendar month', () => {
    const w = windowFor('last-month', now);
    expect(iso(w.from)).toBe('2026-11-01T00:00:00.000Z');
    expect(iso(w.to)).toBe('2026-12-01T00:00:00.000Z');
  });

  it('last month in January reaches back into the previous year', () => {
    const w = windowFor('last-month', new Date('2027-01-03T08:00:00Z'));
    expect(iso(w.from)).toBe('2026-12-01T00:00:00.000Z');
    expect(iso(w.to)).toBe('2027-01-01T00:00:00.000Z');
  });

  it('the last 30 and 90 days include today', () => {
    expect(iso(windowFor('30d', now).from)).toBe('2026-11-17T00:00:00.000Z');
    expect(iso(windowFor('90d', now).from)).toBe('2026-09-18T00:00:00.000Z');
    expect(iso(windowFor('90d', now).to)).toBe('2026-12-17T00:00:00.000Z');
  });

  it('the last 12 months are twelve month buckets, this month included', () => {
    const w = windowFor('12m', now);
    expect(iso(w.from)).toBe('2026-01-01T00:00:00.000Z');
    expect(w.bucket).toBe('month');
  });

  it('is the same window all day, so the answer can be cached', () => {
    const morning = windowFor('30d', new Date('2026-12-16T00:00:01Z'));
    const night = windowFor('30d', new Date('2026-12-16T23:59:59Z'));
    expect(iso(morning.from)).toBe(iso(night.from));
    expect(iso(morning.to)).toBe(iso(night.to));
  });

  it('never asks for more than the API allows', () => {
    for (const id of ['mtd', 'last-month', '30d', '90d', '12m'] as const) {
      for (const day of ['2026-12-31T23:00:00Z', '2028-02-29T12:00:00Z', '2027-01-01T00:00:00Z']) {
        const w = windowFor(id, new Date(day));
        expect((w.to.getTime() - w.from.getTime()) / 86_400_000).toBeLessThanOrEqual(366);
      }
    }
  });
});

describe('comparisonWindow', () => {
  it('previous is the stretch of the same length just before', () => {
    const w = windowFor('30d', now);
    const c = comparisonWindow(w, 'previous')!;
    expect(iso(c.to)).toBe(iso(w.from));
    expect(iso(c.from)).toBe('2026-10-18T00:00:00.000Z');
    expect(c.bucket).toBe('day');
  });

  it('last year is the same dates a year earlier', () => {
    const c = comparisonWindow(windowFor('mtd', now), 'last-year')!;
    expect(iso(c.from)).toBe('2025-12-01T00:00:00.000Z');
    expect(iso(c.to)).toBe('2025-12-17T00:00:00.000Z');
  });

  it('none is no window', () => {
    expect(comparisonWindow(windowFor('mtd', now), 'none')).toBeNull();
  });
});

describe('ids from the address', () => {
  it('accepts only known values', () => {
    expect(isPeriodId('90d')).toBe(true);
    expect(isPeriodId('forever')).toBe(false);
    expect(isPeriodId(null)).toBe(false);
    expect(isCompareId('last-year')).toBe(true);
    expect(isCompareId('')).toBe(false);
  });
});
