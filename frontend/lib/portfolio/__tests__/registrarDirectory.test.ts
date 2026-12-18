import { describe, expect, it } from 'vitest';
import type { PortfolioAnalytics } from '@/lib/api/analytics';
import type { RegistrarListItem } from '@/lib/types/registrar';
import { buildRegistrarRows, filterRegistrarRows, registrarRowsToCSV } from '../registrarDirectory';

const registrar = (ClID: string, Name: string, over: Partial<RegistrarListItem> = {}) =>
  ({ ClID, Name, GurID: 0, Status: 'ok', ...over }) as RegistrarListItem;

const analytics = {
  registrars: [
    { tld: 'club', registrar_clid: 'lakeshore', net_adds: -53, domains_under_management: 150 },
    { tld: 'shop', registrar_clid: 'lakeshore', net_adds: 22, domains_under_management: 190 },
  ],
} as unknown as PortfolioAnalytics;

const list = [
  registrar('lakeshore', 'Lakeshore Domains Inc', { GurID: 9002, DomainCount: 342, TLDList: ['shop', 'club'] }),
  registrar('northwind', 'Northwind Registrar Ltd', { TLDList: ['shop'], Status: 'readonly' as RegistrarListItem['Status'] }),
];
const rows = buildRegistrarRows(list, analytics);

describe('buildRegistrarRows', () => {
  it('sums a registrar over its TLDs and sorts its accreditations', () => {
    expect(rows[0]).toEqual({
      clid: 'lakeshore',
      name: 'Lakeshore Domains Inc',
      gurid: 9002,
      status: 'ok',
      domains: 342,
      net30: -31,
      tlds: ['club', 'shop'],
    });
  });

  it('shows a registrar the figures do not mention as unmoved, and none until they are in', () => {
    expect(rows[1]).toMatchObject({ net30: 0, domains: 0 });
    expect(buildRegistrarRows(list, undefined)[0].net30).toBeNull();
  });
});

describe('buildRegistrarRows, narrowed to a TLD', () => {
  it('shows that TLD\'s domains and movement, not the registrar\'s totals', () => {
    const club = buildRegistrarRows(list, analytics, 'club');
    expect(club[0]).toMatchObject({ clid: 'lakeshore', domains: 150, net30: -53 });
    expect(club[1]).toMatchObject({ clid: 'northwind', domains: 0, net30: 0 });
  });

  it('has no domain count to show until the figures are in', () => {
    expect(buildRegistrarRows(list, undefined, 'club')[0]).toMatchObject({ domains: null, net30: null });
  });
});

describe('filterRegistrarRows', () => {
  const none = { q: '', tld: '', status: '' };
  it('searches by name, ID or IANA ID', () => {
    expect(filterRegistrarRows(rows, { ...none, q: 'north' }).map((r) => r.clid)).toEqual(['northwind']);
    expect(filterRegistrarRows(rows, { ...none, q: 'LAKESHORE' }).map((r) => r.clid)).toEqual(['lakeshore']);
    expect(filterRegistrarRows(rows, { ...none, q: '9002' }).map((r) => r.clid)).toEqual(['lakeshore']);
  });

  it('narrows to the registrars accredited in a TLD, and by status', () => {
    expect(filterRegistrarRows(rows, { ...none, tld: 'club' }).map((r) => r.clid)).toEqual(['lakeshore']);
    expect(filterRegistrarRows(rows, { ...none, tld: 'shop' })).toHaveLength(2);
    expect(filterRegistrarRows(rows, { ...none, tld: 'shop', status: 'readonly' }).map((r) => r.clid)).toEqual(['northwind']);
  });
});

describe('registrarRowsToCSV', () => {
  it('writes one line per registrar', () => {
    const lines = registrarRowsToCSV(rows).trimEnd().split('\r\n');
    expect(lines[0]).toBe('Registrar,ID,IANA ID,Status,Domains,30d net adds,Accredited TLDs');
    expect(lines[1]).toBe('Lakeshore Domains Inc,lakeshore,9002,Active,342,-31,.club .shop');
    expect(lines[2]).toBe('Northwind Registrar Ltd,northwind,,Read-only,0,0,.shop');
  });
});
