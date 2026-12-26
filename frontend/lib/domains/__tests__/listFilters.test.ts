import { describe, it, expect } from 'vitest';
import {
  ALL,
  EMPTY_FILTERS,
  countLabel,
  domainCountParams,
  domainListParams,
  filtersFromSearch,
  filtersToSearch,
  hasMoreFilters,
  isFiltered,
  type DomainFilters,
} from '../listFilters';

const today = new Date('2026-12-26T15:30:00Z');
const withFilters = (patch: Partial<DomainFilters>): DomainFilters => ({ ...EMPTY_FILTERS, ...patch });

describe('domain list filters', () => {
  it('asks for nothing when nothing is set', () => {
    expect(domainListParams(EMPTY_FILTERS, today)).toEqual({});
    expect(isFiltered(EMPTY_FILTERS)).toBe(false);
    expect(hasMoreFilters(EMPTY_FILTERS)).toBe(false);
    expect(filtersToSearch(EMPTY_FILTERS).toString()).toBe('');
  });

  it('turns every filter into the parameter the API takes', () => {
    expect(
      domainListParams(
        withFilters({
          name: ' shop ',
          clid: 'reg-a',
          tld: 'example',
          status: 'clientHold',
          lifecycle: 'redemption',
          sort: 'expiry_desc',
          roidMin: '42',
          createdAfter: '2026-01-02',
          expiresBefore: '2027-01-02',
          contact: 'c-1',
          nameserver: 'ns1.example.net',
          dnssec: 'unsigned',
          family: 'fam',
          phase: 'GA1',
          transferred: '30',
          idn: true,
        }),
        today,
      ),
    ).toEqual({
      name_like: 'shop',
      clid_equals: 'reg-a',
      tld_equals: 'example',
      status: 'clientHold',
      lifecycle: 'redemption',
      sort_by: 'expiry',
      sort_order: 'desc',
      roid_greater_than: '42',
      created_after: '2026-01-02T00:00:00Z',
      expires_before: '2027-01-02T23:59:59Z',
      contact_id: 'c-1',
      nameserver: 'ns1.example.net',
      dnssec: 'unsigned',
      family_equals: 'fam',
      registration_phase: 'GA1',
      transferred_after: '2026-11-26T00:00:00Z',
      idn: 'true',
    });
  });

  it('asks for an exact name when asked to', () => {
    expect(domainListParams(withFilters({ name: 'a.example', exact: true }), today)).toEqual({ name_equals: 'a.example' });
  });

  it('turns "expiring within" into an expiry range from today, at day precision', () => {
    expect(domainListParams(withFilters({ lifecycle: 'expiring_30' }), today)).toEqual({
      expires_after: '2026-12-26T00:00:00Z',
      expires_before: '2027-01-25T00:00:00Z',
    });
    // A range typed by hand wins where it is set.
    expect(domainListParams(withFilters({ lifecycle: 'expiring_90', expiresBefore: '2027-01-01' }), today)).toEqual({
      expires_after: '2026-12-26T00:00:00Z',
      expires_before: '2027-01-01T23:59:59Z',
    });
  });

  it('does not ask for a nameserver and for none at once', () => {
    expect(domainListParams(withFilters({ nameserver: 'ns1.example.net', noNameservers: true }), today)).toEqual({ no_nameservers: 'true' });
  });

  it('counts without the order', () => {
    expect(domainCountParams(withFilters({ tld: 'example', sort: 'name_desc' }), today)).toEqual({ tld_equals: 'example' });
  });

  it('keeps the filters in the address and reads them back', () => {
    const f = withFilters({ name: 'shop', exact: true, tld: 'example', status: 'serverHold', sort: 'created_desc', contact: 'c-1', noNameservers: true, transferred: '7' });
    const search = filtersToSearch(f);
    expect(search.toString()).toBe('q=shop&exact=1&tld=example&status=serverHold&sort=created_desc&contact=c-1&transferred=7&noNs=1');
    expect(filtersFromSearch(search)).toEqual(f);
  });

  it('ignores a choice in the address that no selector offers', () => {
    const f = filtersFromSearch(new URLSearchParams('status=held&lifecycle=retired&sort=price&dnssec=yes&transferred=12&tld=example'));
    expect(f).toEqual(withFilters({ tld: 'example' }));
    expect(f.status).toBe(ALL);
  });

  it('knows what narrows the list and what opens the second row', () => {
    expect(isFiltered(withFilters({ sort: 'name_asc' }))).toBe(false);
    expect(isFiltered(withFilters({ status: 'ok' }))).toBe(true);
    expect(hasMoreFilters(withFilters({ status: 'ok' }))).toBe(false);
    expect(hasMoreFilters(withFilters({ idn: true }))).toBe(true);
    expect(hasMoreFilters(withFilters({ contact: 'c-1' }))).toBe(true);
  });

  it('writes a count as exact, capped or estimated', () => {
    const format = (n: number) => n.toLocaleString('en-US');
    expect(countLabel({ Count: 1234 }, format)).toBe('1,234');
    expect(countLabel({ Count: 100000, Capped: true }, format)).toBe('100,000+');
    expect(countLabel({ Count: 2100000, Estimated: true }, format)).toBe('about 2,100,000');
  });
});
