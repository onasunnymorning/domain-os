import { describe, expect, it } from 'vitest';
import type { PortfolioAnalytics } from '@/lib/api/analytics';
import { headline, netFraction, registrarMovers, tldMovers } from '../movers';

const m = (registrations: number, deletions: number, dum: number) => ({
  registrations,
  deletions,
  net_adds: registrations - deletions,
  domains_under_management: dum,
});

// A portfolio that grew by 29 while one of its TLDs lost 62.
const data: PortfolioAnalytics = {
  from: '2026-11-18T00:00:00Z',
  to: '2026-12-18T00:00:00Z',
  bucket: 'day',
  totals: m(107, 78, 1404),
  active_registrars: 4,
  tlds: [
    { tld: 'club', active_registrars: 4, ...m(9, 71, 635) },
    { tld: 'shop', active_registrars: 4, ...m(89, 7, 760) },
    { tld: 'test', active_registrars: 4, ...m(9, 0, 9) },
  ],
  registrars: [
    { tld: 'club', registrar_clid: 'lakeshore', ...m(0, 53, 150) },
    { tld: 'club', registrar_clid: 'northwind', ...m(4, 0, 167) },
    { tld: 'shop', registrar_clid: 'lakeshore', ...m(22, 0, 190) },
    { tld: 'shop', registrar_clid: 'northwind', ...m(45, 0, 280) },
  ],
  series: [],
};

describe('tldMovers', () => {
  it('puts the largest movement first, whichever way it went', () => {
    const movers = tldMovers(data);
    expect(movers.map((t) => t.name)).toEqual(['.shop', '.club', '.test']);
    expect(movers[1]).toMatchObject({ id: 'club', net: -62, count: 635 });
  });

  it('gives each TLD its share of the portfolio', () => {
    const [shop] = tldMovers(data);
    expect(shop.share).toBeCloseTo(760 / 1404);
  });

  it('measures movement against where the period started', () => {
    const club = tldMovers(data).find((t) => t.id === 'club')!;
    expect(club.netFraction).toBeCloseTo(-62 / 697);
  });

  it('has no shares in an empty portfolio', () => {
    const empty = { ...data, totals: m(0, 0, 0), tlds: [{ tld: 'new', active_registrars: 0, ...m(0, 0, 0) }] };
    expect(tldMovers(empty)[0]).toMatchObject({ share: 0, netFraction: null });
  });
});

describe('registrarMovers', () => {
  it('sums a registrar over the TLDs and names it', () => {
    const movers = registrarMovers(data, { northwind: 'Northwind Registrar Ltd' });
    expect(movers[0]).toMatchObject({ id: 'northwind', name: 'Northwind Registrar Ltd', net: 49, count: 447 });
    expect(movers[1]).toMatchObject({ id: 'lakeshore', name: 'lakeshore', net: -31, count: 340 });
  });

  it('names the registrar behind a decline when narrowed to one TLD', () => {
    const club = { ...data, totals: m(9, 71, 635), registrars: data.registrars.filter((r) => r.tld === 'club') };
    expect(registrarMovers(club)[0]).toMatchObject({ id: 'lakeshore', net: -53 });
  });
});

describe('netFraction', () => {
  it('is null for something that started from nothing', () => {
    expect(netFraction({ net_adds: 9, domains_under_management: 9 })).toBeNull();
  });
});

describe('headline', () => {
  it('says which way and by how much', () => {
    expect(headline(29, 'Your portfolio', 'in the last 30 days')).toBe(
      'Your portfolio added 29 domains in the last 30 days.'
    );
    expect(headline(-1862, '.club', 'this month')).toBe('.club lost 1,862 domains this month.');
    expect(headline(1, '.shop', 'last month')).toBe('.shop added 1 domain last month.');
    expect(headline(0, '.test', 'this month')).toBe('.test held steady this month.');
  });
});
