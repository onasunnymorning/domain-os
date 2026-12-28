import { describe, it, expect } from 'vitest';
import { COUNTRY_CODES, countryName, countryOptions } from '../countries';

describe('countries', () => {
  it('lists each code once, two capital letters each', () => {
    expect(new Set(COUNTRY_CODES).size).toBe(COUNTRY_CODES.length);
    expect(COUNTRY_CODES.every((c) => /^[A-Z]{2}$/.test(c))).toBe(true);
    expect(COUNTRY_CODES).toContain('DE');
  });

  it('names a country, and gives the code back when it has no name', () => {
    expect(countryName('DE')).toBe('Germany');
    expect(countryName('not a code')).toBe('not a code');
  });

  it('offers the countries by name with the code beside each', () => {
    const options = countryOptions();
    expect(options).toHaveLength(COUNTRY_CODES.length);
    expect(options.find((o) => o.value === 'MX')).toEqual({ value: 'MX', label: 'Mexico', hint: 'MX' });
    const labels = options.map((o) => o.label);
    expect(labels).toEqual([...labels].sort((a, b) => a.localeCompare(b, 'en')));
  });

  it('keeps a code that is not on the list as a choice', () => {
    expect(countryOptions('XK')[0]).toEqual({ value: 'XK', label: 'XK', hint: 'XK' });
    expect(countryOptions('DE')).toHaveLength(COUNTRY_CODES.length);
  });
});
