import { describe, it, expect } from 'vitest';
import {
  ALL,
  EMPTY_FILTERS,
  FILTER_CHIPS,
  activeChips,
  chipPhrase,
  clearChip,
  filterSummary,
  countLabel,
  domainCountParams,
  domainListParams,
  filtersFromSearch,
  filtersToSearch,
  isFiltered,
  type DomainFilters,
} from '../listFilters';

const today = new Date('2026-12-26T15:30:00Z');
const withFilters = (patch: Partial<DomainFilters>): DomainFilters => ({ ...EMPTY_FILTERS, ...patch });

describe('domain list filters', () => {
  it('asks for nothing when nothing is set', () => {
    expect(domainListParams(EMPTY_FILTERS, today)).toEqual({});
    expect(isFiltered(EMPTY_FILTERS)).toBe(false);
    expect(activeChips(EMPTY_FILTERS)).toEqual([]);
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

  it('knows what narrows the list and which filters show as chips', () => {
    expect(isFiltered(withFilters({ sort: 'name_asc' }))).toBe(false);
    expect(isFiltered(withFilters({ status: 'ok' }))).toBe(true);
    // The status is at hand in the bar, so it is not a chip.
    expect(activeChips(withFilters({ status: 'ok' }))).toEqual([]);
    expect(activeChips(withFilters({ idn: true, contact: 'c-1' })).map((c) => c.id)).toEqual(['idn', 'contact']);
    // A field with only spaces in it asks for nothing, and shows nothing.
    expect(activeChips(withFilters({ contact: '  ' }))).toEqual([]);
  });

  it('gives every filter behind the menu to exactly one chip', () => {
    const owned = FILTER_CHIPS.flatMap((c) => c.keys).sort();
    const atHand = ['name', 'clid', 'tld', 'status', 'sort'];
    expect(owned).toEqual(Object.keys(EMPTY_FILTERS).filter((k) => !atHand.includes(k)).sort());
  });

  it('writes a chip as a phrase', () => {
    const phrase = (id: string, patch: Partial<DomainFilters>, family?: (n: string) => string) =>
      chipPhrase(FILTER_CHIPS.find((c) => c.id === id)!, withFilters(patch), family);
    expect(phrase('created', { createdAfter: '2026-01-01', createdBefore: '2026-02-01' })).toBe('Created 2026-01-01 to 2026-02-01');
    expect(phrase('expires', { expiresBefore: '2026-02-01' })).toBe('Expires until 2026-02-01');
    expect(phrase('roid', { roidMin: '100' })).toBe('RoID above 100');
    expect(phrase('transferred', { transferred: '30' })).toBe('Transferred in the last 30 days');
    expect(phrase('lifecycle', { lifecycle: 'expiring_30' })).toBe('Expiring within 30 days');
    expect(phrase('dnssec', { dnssec: 'unsigned' })).toBe('DNSSEC unsigned');
    expect(phrase('family', { family: 'acme' }, () => 'Acme Group')).toBe('Family Acme Group');
    expect(phrase('noNameservers', { noNameservers: true })).toBe('No nameservers');
  });

  it('clears a chip by unsetting everything it owns', () => {
    const created = FILTER_CHIPS.find((c) => c.id === 'created')!;
    expect(clearChip(created)).toEqual({ createdAfter: '', createdBefore: '' });
  });

  it('names a view by everything that is set', () => {
    expect(filterSummary(withFilters({ name: 'shop', tld: 'co', status: 'serverHold', lifecycle: 'expiring_30', sort: 'expiry_asc' }))).toBe(
      '“shop” · .co · Server hold · Expiring within 30 days · Expiring soonest'
    );
  });

  it('writes a count as exact, capped or estimated', () => {
    const format = (n: number) => n.toLocaleString('en-US');
    expect(countLabel({ Count: 1234 }, format)).toBe('1,234');
    expect(countLabel({ Count: 100000, Capped: true }, format)).toBe('100,000+');
    expect(countLabel({ Count: 2100000, Estimated: true }, format)).toBe('about 2,100,000');
  });
});
