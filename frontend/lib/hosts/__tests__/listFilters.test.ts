import { describe, it, expect } from 'vitest';
import {
  ALL,
  EMPTY_FILTERS,
  EMPTY_NAME_FILTERS,
  countLabel,
  domainsLabel,
  domainsOfNameHref,
  filterSummary,
  filtersFromSearch,
  filtersToSearch,
  hostCountParams,
  hostListParams,
  hostNameListParams,
  hostsOfNameHref,
  isFiltered,
  looksLikeAddress,
  nameFiltersFromSearch,
  nameFiltersToSearch,
  searchTooShort,
} from '../listFilters';

const today = new Date('2026-06-15T13:45:00Z');

describe('host list filters', () => {
  it('reads the address and drops what the selectors do not offer', () => {
    const f = filtersFromSearch(new URLSearchParams('q=cloud&clid=REG1&usage=nonsense&status=ok&age=7&sort=sideways&name=NS1.Example.COM.'));
    expect(f).toEqual({ ...EMPTY_FILTERS, q: 'cloud', clid: 'REG1', status: 'ok', name: 'ns1.example.com' });
  });

  it('writes only what differs from unset, and reads it back', () => {
    const f = { ...EMPTY_FILTERS, q: 'cloud', usage: 'unused', sort: 'oldest' };
    const sp = filtersToSearch(f);
    expect(sp.toString()).toBe('q=cloud&usage=unused&sort=oldest');
    expect(filtersFromSearch(sp)).toEqual(f);
    expect(filtersToSearch(EMPTY_FILTERS).toString()).toBe('');
  });

  it('does not count the order as a filter', () => {
    expect(isFiltered({ ...EMPTY_FILTERS, sort: 'oldest' })).toBe(false);
    expect(isFiltered({ ...EMPTY_FILTERS, name: 'ns1.example.com' })).toBe(true);
  });

  it('asks for a search only once it is long enough', () => {
    expect(hostListParams({ ...EMPTY_FILTERS, q: 'ns' }, today)).toEqual({ sort_order: 'desc' });
    expect(searchTooShort({ q: 'ns' })).toBe(true);
    expect(hostListParams({ ...EMPTY_FILTERS, q: ' ns1 ' }, today)).toEqual({ q: 'ns1', sort_order: 'desc' });
  });

  it('sends an address typed in the search as an address', () => {
    expect(looksLikeAddress('192.0.2.1')).toBe(true);
    expect(looksLikeAddress('2001:db8::1')).toBe(true);
    expect(looksLikeAddress('ns1.example.com')).toBe(false);
    expect(looksLikeAddress('cafe')).toBe(false);
    expect(hostListParams({ ...EMPTY_FILTERS, q: '192.0.2.1' }, today)).toEqual({ address: '192.0.2.1', sort_order: 'desc' });
    expect(hostListParams({ ...EMPTY_FILTERS, q: '::1' }, today)).toEqual({ address: '::1', sort_order: 'desc' });
    expect(searchTooShort({ q: '::1' })).toBe(false);
  });

  it('turns every filter into the API parameter', () => {
    const p = hostListParams({ q: '', name: 'ns1.example.com', clid: 'REG1', usage: 'used', status: 'serverDeleteProhibited', age: '30', sort: 'oldest' }, today);
    expect(p).toEqual({
      name_equals: 'ns1.example.com',
      clid_equals: 'REG1',
      usage: 'used',
      status: 'serverDeleteProhibited',
      created_before: '2026-05-16T00:00:00Z',
      sort_order: 'asc',
    });
  });

  it("leaves today's hosts out of the unused ones, unless an age says more", () => {
    expect(hostListParams({ ...EMPTY_FILTERS, usage: 'unused' }, today).created_before).toBe('2026-06-15T00:00:00Z');
    expect(hostListParams({ ...EMPTY_FILTERS, usage: 'unused', age: '90' }, today).created_before).toBe('2026-03-17T00:00:00Z');
    expect(hostListParams({ ...EMPTY_FILTERS, usage: 'used' }, today).created_before).toBeUndefined();
  });

  it('asks the count the same without the order', () => {
    expect(hostCountParams({ ...EMPTY_FILTERS, clid: 'REG1' }, today)).toEqual({ clid_equals: 'REG1' });
    expect(hostCountParams(EMPTY_FILTERS, today)).toEqual({});
  });

  it('says a view in a line', () => {
    expect(filterSummary({ ...EMPTY_FILTERS, q: 'cloud', clid: 'REG1', usage: 'unused', sort: 'oldest' })).toBe('“cloud” · REG1 · Unused · Oldest');
  });

  it('labels a count by how it was reached', () => {
    const fmt = (n: number) => n.toLocaleString('en-US');
    expect(countLabel({ Count: 1234 }, fmt)).toBe('1,234');
    expect(countLabel({ Count: 2400000, Estimated: true, Capped: true }, fmt)).toBe('about 2,400,000');
    expect(countLabel({ Count: 100000, Capped: true }, fmt)).toBe('more than 100,000');
    expect(domainsLabel({ Domains: 1000, DomainsCapped: true }, fmt)).toBe('1,000+');
    expect(domainsLabel({ Domains: 12 }, fmt)).toBe('12');
  });

  it('links a name to its hosts and to its domains', () => {
    expect(hostsOfNameHref('ns1.example.com')).toBe('/hosts?name=ns1.example.com&sort=oldest');
    expect(domainsOfNameHref('ns1.example.com')).toBe('/domains?ns=ns1.example.com');
  });
});

describe('host name filters', () => {
  it('reads and writes the address', () => {
    const f = nameFiltersFromSearch(new URLSearchParams('q=cloud&held=shared&usage=odd&sort=registrars'));
    expect(f).toEqual({ q: 'cloud', held: 'shared', usage: ALL, sort: 'registrars' });
    expect(nameFiltersToSearch(f).toString()).toBe('q=cloud&held=shared&sort=registrars');
    expect(nameFiltersToSearch(EMPTY_NAME_FILTERS).toString()).toBe('');
  });

  it('turns them into the API parameters', () => {
    expect(hostNameListParams(EMPTY_NAME_FILTERS)).toEqual({ sort_by: 'domains' });
    expect(hostNameListParams({ q: 'cloud', held: 'shared', usage: 'unused', sort: 'registrars' })).toEqual({
      q: 'cloud',
      shared: true,
      usage: 'unused',
      sort_by: 'hosts',
    });
    expect(hostNameListParams({ ...EMPTY_NAME_FILTERS, q: 'ns' })).toEqual({ sort_by: 'domains' });
  });
});
