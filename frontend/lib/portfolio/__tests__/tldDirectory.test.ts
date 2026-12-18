import { describe, expect, it } from 'vitest';
import type { PortfolioAnalytics } from '@/lib/api/analytics';
import type { TLD } from '@/lib/api/tlds';
import type { Phase } from '@/lib/types/phase';
import { facet } from '../table';
import { NO_FILTER, buildTLDRows, filterTLDRows, isFiltered, tldRowsToCSV } from '../tldDirectory';

const tld = (Name: string, over: Partial<TLD> = {}) =>
  ({ Name, Type: 'generic', EnableDNS: false, DomainCount: 0, RegistrarCount: 0, ...over }) as TLD;

const ga = {
  name: 'ga',
  type: 'GA',
  premiumListName: 'shorts',
  prices: [{ currency: 'USD', registrationAmount: 1200, renewalAmount: 1450 }],
} as unknown as Phase;

const analytics = {
  tlds: [{ tld: 'club', net_adds: -62 }],
} as unknown as PortfolioAnalytics;

const tlds = [
  tld('club', { DomainCount: 635, RegistrarCount: 4, EnableDNS: true }),
  tld('shop', { DomainCount: 760 }),
  tld('co', { Type: 'country-code' }),
];
const rows = buildTLDRows(tlds, { club: ga, shop: null, co: { name: 'sunrise', type: 'Launch' } as Phase }, analytics);

describe('buildTLDRows', () => {
  it('joins the list, the current phase and the movement', () => {
    expect(rows[0]).toEqual({
      name: 'club',
      type: 'generic',
      typeLabel: 'gTLD',
      status: 'GA',
      phaseName: 'ga',
      domains: 635,
      registrars: 4,
      net30: -62,
      dns: 'enabled',
      createRenew: '$12 / $14.50',
      premiumList: 'shorts',
    });
  });

  it('lists a TLD with no phase, and one the figures do not mention as unmoved', () => {
    expect(rows[1]).toMatchObject({ status: 'none', createRenew: '', premiumList: '', net30: 0 });
    expect(rows[2]).toMatchObject({ status: 'Launch', typeLabel: 'ccTLD' });
  });

  it('leaves the movement open until the figures are in', () => {
    expect(buildTLDRows(tlds, {}, undefined)[0].net30).toBeNull();
  });
});

describe('filterTLDRows', () => {
  it('searches by name, with or without the dot', () => {
    expect(filterTLDRows(rows, { ...NO_FILTER, q: '.CL' }).map((r) => r.name)).toEqual(['club']);
  });

  it('combines facets', () => {
    expect(filterTLDRows(rows, { ...NO_FILTER, type: 'generic', dns: 'disabled' }).map((r) => r.name)).toEqual(['shop']);
    expect(filterTLDRows(rows, { ...NO_FILTER, status: 'Launch' }).map((r) => r.name)).toEqual(['co']);
    expect(filterTLDRows(rows, { ...NO_FILTER, type: 'generic', status: 'Launch' })).toEqual([]);
  });

  it('knows when nothing is narrowed', () => {
    expect(isFiltered(NO_FILTER)).toBe(false);
    expect(isFiltered({ ...NO_FILTER, dns: 'enabled' })).toBe(true);
  });
});

describe('facet', () => {
  it('counts a row once under each of its values', () => {
    const accredited = [{ tlds: ['shop', 'club'] }, { tlds: ['shop', 'shop'] }, { tlds: [] }];
    expect(facet(accredited, (r) => r.tlds, (v) => `.${v}`)).toEqual([
      { value: 'shop', label: '.shop', count: 2 },
      { value: 'club', label: '.club', count: 1 },
    ]);
  });

  it('counts each value, most first', () => {
    expect(facet(rows, (r) => r.type, (v) => v)).toEqual([
      { value: 'generic', label: 'generic', count: 2 },
      { value: 'country-code', label: 'country-code', count: 1 },
    ]);
  });
});

describe('tldRowsToCSV', () => {
  it('writes a header and one line per TLD', () => {
    const lines = tldRowsToCSV(rows).trimEnd().split('\r\n');
    expect(lines).toHaveLength(4);
    expect(lines[0]).toBe('TLD,Type,Status,Phase,Domains,30d net adds,Registrars,DNS,Create / Renew,Premium list');
    expect(lines[1]).toBe('club,gTLD,GA,ga,635,-62,4,Enabled,$12 / $14.50,shorts');
  });

  it('quotes what would break a line and defuses what a spreadsheet would run', () => {
    const odd = [{ ...rows[0], premiumList: 'a, "b"', phaseName: '=1+1' }];
    const line = tldRowsToCSV(odd).trimEnd().split('\r\n')[1];
    expect(line).toContain(`"a, ""b"""`);
    expect(line).toContain(`,'=1+1,`);
  });
});
