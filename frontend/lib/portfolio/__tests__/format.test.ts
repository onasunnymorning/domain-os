import { describe, expect, it } from 'vitest';
import { dotted, formatCount, formatSigned, formatSignedPercent, relativeChange } from '../format';

describe('portfolio number formatting', () => {
  it('groups thousands', () => {
    expect(formatCount(1284650)).toBe('1,284,650');
  });

  it('signs a change, with a real minus', () => {
    expect(formatSigned(120)).toBe('+120');
    expect(formatSigned(-35)).toBe('−35');
    expect(formatSigned(0)).toBe('0');
    expect(formatSigned(-12480)).toBe('−12,480');
  });

  it('signs a percentage to one decimal', () => {
    expect(formatSignedPercent(0.021)).toBe('+2.1%');
    expect(formatSignedPercent(-0.013)).toBe('−1.3%');
    expect(formatSignedPercent(0)).toBe('0.0%');
    expect(formatSignedPercent(-0.0001)).toBe('0.0%');
  });

  it('has no relative change without a baseline', () => {
    expect(relativeChange(10, 8)).toBeCloseTo(0.25);
    expect(relativeChange(10, 0)).toBeNull();
    expect(relativeChange(10, undefined)).toBeNull();
    expect(relativeChange(-4, -2)).toBeCloseTo(-1);
  });

  it('dots a TLD once', () => {
    expect(dotted('shop')).toBe('.shop');
    expect(dotted('.shop')).toBe('.shop');
  });
});
