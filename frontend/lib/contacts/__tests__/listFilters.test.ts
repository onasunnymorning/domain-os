import { describe, expect, it } from 'vitest';
import {
  ALL,
  EMPTY_FILTERS,
  contactCountParams,
  contactListParams,
  countLabel,
  filterSummary,
  filtersFromSearch,
  filtersToSearch,
  isFiltered,
  searchTooShort,
  type ContactFilters,
} from '../listFilters';

const today = new Date('2026-12-28T15:30:00Z');
const with_ = (patch: Partial<ContactFilters>): ContactFilters => ({ ...EMPTY_FILTERS, ...patch });

describe('contact list filters', () => {
  it('asks for the newest contacts when nothing is set', () => {
    expect(contactListParams(EMPTY_FILTERS, today)).toEqual({ sort_order: 'desc' });
    expect(contactCountParams(EMPTY_FILTERS, today)).toEqual({});
    expect(isFiltered(EMPTY_FILTERS)).toBe(false);
  });

  it('turns every filter into its API parameter', () => {
    const f = with_({ q: ' müller ', clid: 'rar-1', usage: 'used', status: 'serverDeleteProhibited', age: '30', country: 'DE', sort: 'oldest' });
    expect(contactListParams(f, today)).toEqual({
      q: 'müller',
      clid_equals: 'rar-1',
      usage: 'used',
      status: 'serverDeleteProhibited',
      country_equals: 'DE',
      created_before: '2026-11-28T00:00:00Z',
      sort_order: 'asc',
    });
    expect(isFiltered(f)).toBe(true);
  });

  it('does not send a search the API would refuse', () => {
    expect(searchTooShort(with_({ q: 'ab' }))).toBe(true);
    expect(contactListParams(with_({ q: 'ab' }), today).q).toBeUndefined();
    expect(searchTooShort(with_({ q: 'abc' }))).toBe(false);
    expect(searchTooShort(EMPTY_FILTERS)).toBe(false);
    // Characters are counted, not UTF-16 units.
    expect(searchTooShort(with_({ q: '😀😀' }))).toBe(true);
  });

  it('leaves today’s contacts out of the unused ones, unless an age says more', () => {
    expect(contactListParams(with_({ usage: 'unused' }), today).created_before).toBe('2026-12-28T00:00:00Z');
    expect(contactListParams(with_({ usage: 'unused', age: '90' }), today).created_before).toBe('2026-09-29T00:00:00Z');
    expect(contactListParams(with_({ usage: 'used' }), today).created_before).toBeUndefined();
  });

  it('keeps the filters in the address and reads them back', () => {
    const f = with_({ q: 'jane', clid: 'rar-1', usage: 'unused', age: '365', country: 'MX', sort: 'oldest' });
    const search = filtersToSearch(f);
    expect(search.toString()).toBe('q=jane&clid=rar-1&usage=unused&age=365&country=MX&sort=oldest');
    expect(filtersFromSearch(search)).toEqual(f);
    expect(filtersToSearch(EMPTY_FILTERS).toString()).toBe('');
  });

  it('ignores address values the selectors do not offer', () => {
    const f = filtersFromSearch(new URLSearchParams('usage=orphaned&status=linked&age=7&sort=name&country=mexico'));
    expect(f).toEqual(EMPTY_FILTERS);
    expect(filtersFromSearch(new URLSearchParams('country=mx')).country).toBe('MX');
    expect(f.usage).toBe(ALL);
  });

  it('names a view by what it is narrowed to', () => {
    expect(filterSummary(with_({ q: 'jane', clid: 'rar-1', usage: 'unused', age: '30', sort: 'oldest' }))).toBe(
      '“jane” · rar-1 · Unused · Older than 30 days · Oldest',
    );
  });

  it('says whether a count is exact, estimated or cut off', () => {
    const format = (n: number) => n.toLocaleString('en-US');
    expect(countLabel({ Count: 1234 }, format)).toBe('1,234');
    expect(countLabel({ Count: 2400000, Estimated: true }, format)).toBe('about 2,400,000');
    expect(countLabel({ Count: 100000, Capped: true }, format)).toBe('more than 100,000');
  });
});
