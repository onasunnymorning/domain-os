import { describe, expect, it } from 'vitest';
import { applicationHref, comparisonHref, comparisonViewFromParams, normaliseTLD } from '../address';
import { applicationStatus, dateLabel, formatCount, listLabel, monthLabel, sourceLink, tldLabel } from '../format';
import { maskRecordedRequest, withoutExploreQuery } from '../privacy';
import { isSearchable, searchText } from '../search';

describe('the address of a comparison', () => {
  it('holds the selection in order, the month and where it was opened from', () => {
    const view = { tlds: ['accountants', 'accountant'], month: '2026-08', from: 'GEL2647T-T42189' };
    const href = comparisonHref(view);
    expect(href).toBe('/explore/compare?tlds=accountants,accountant&month=2026-08&from=GEL2647T-T42189');
    expect(comparisonViewFromParams(new URLSearchParams(href.split('?')[1]))).toEqual(view);
  });

  it('round-trips an internationalised name', () => {
    const href = comparisonHref({ tlds: ['在线', 'shop'] });
    expect(comparisonViewFromParams(new URLSearchParams(href.split('?')[1]))).toEqual({ tlds: ['在线', 'shop'] });
  });

  it('reads names as typed by hand: dots, capitals, spaces, repeats', () => {
    expect(comparisonViewFromParams(new URLSearchParams('tlds=.Accountants, accountant,,accountants')).tlds).toEqual([
      'accountants',
      'accountant',
    ]);
  });

  it('drops a month that is not a month, so a bad link falls back to the latest month and can be left', () => {
    for (const month of ['August', '2026-13', '2026-8', '2026-08-01']) {
      expect(comparisonViewFromParams(new URLSearchParams({ tlds: 'accountants', month }))).toEqual({
        tlds: ['accountants'],
      });
    }
  });

  it('is the bare page with nothing selected', () => {
    expect(comparisonHref({ tlds: [] })).toBe('/explore/compare');
    expect(comparisonViewFromParams(new URLSearchParams(''))).toEqual({ tlds: [] });
  });

  it('drops a `from` that is not an application ID', () => {
    expect(comparisonViewFromParams(new URLSearchParams('tlds=shop&from=<script>')).from).toBeUndefined();
    expect(comparisonViewFromParams(new URLSearchParams('tlds=shop&from=some free text')).from).toBeUndefined();
  });

  it('has no place for a search', () => {
    const view = comparisonViewFromParams(new URLSearchParams('tlds=shop&q=zebra-secret-brand'));
    expect(comparisonHref(view)).toBe('/explore/compare?tlds=shop');
  });

  it('escapes an application ID in its path', () => {
    expect(applicationHref('GEL2647T-T42189')).toBe('/explore/applications/GEL2647T-T42189');
    expect(applicationHref('A/B')).toBe('/explore/applications/A%2FB');
  });

  it('normalises a typed TLD', () => {
    expect(normaliseTLD('  .Accountants ')).toBe('accountants');
  });
});

describe('what the search box sends', () => {
  it('asks for two characters or more, or one digit as an IANA ID', () => {
    expect(isSearchable('ac')).toBe(true);
    expect(isSearchable('.ac')).toBe(true);
    expect(isSearchable('7')).toBe(true);
    expect(isSearchable('a')).toBe(false);
    expect(isSearchable('.a')).toBe(false);
    expect(isSearchable('   ')).toBe(false);
    expect(isSearchable('x'.repeat(65))).toBe(false);
  });

  it('sends the text trimmed and otherwise as typed', () => {
    expect(searchText('  Glass Emotion, LLC ')).toBe('Glass Emotion, LLC');
  });
});

describe('how figures and dates are written', () => {
  it('groups a count and spells out a month and a date', () => {
    expect(formatCount(3428)).toBe('3,428');
    expect(formatCount(0)).toBe('0');
    expect(monthLabel('2026-08')).toBe('August 2026');
    expect(monthLabel('2026-13')).toBe('2026-13');
    expect(monthLabel('soon')).toBe('soon');
    expect(dateLabel('2026-12-21T12:00:00Z')).toBe('21 December 2026');
    expect(dateLabel('2015-03-25T00:00:00Z')).toBe('25 March 2015');
    expect(dateLabel(undefined)).toBe('');
    expect(dateLabel('not a time')).toBe('');
  });

  it('writes a TLD with its dot, in Unicode when it has a U-label', () => {
    expect(tldLabel('accounting')).toBe('.accounting');
    expect(tldLabel('xn--3ds443g', '在线')).toBe('.在线');
  });

  it('joins a list as a sentence does', () => {
    expect(listLabel(['.a'])).toBe('.a');
    expect(listLabel(['.a', '.b'])).toBe('.a and .b');
    expect(listLabel(['.a', '.b', '.c'])).toBe('.a, .b and .c');
  });

  it('gives the status with its processing stage', () => {
    expect(applicationStatus({ status: 'Active', processingStage: 'String Evaluation Processing' })).toBe(
      'Active, String Evaluation Processing'
    );
    expect(applicationStatus({ status: 'Withdrawn' })).toBe('Withdrawn');
  });
});

describe('withoutExploreQuery', () => {
  it('removes the query of a request to the Explore API', () => {
    expect(withoutExploreQuery('https://explore.example/public/v1/explore/search?q=zebra-secret-brand')).toBe(
      'https://explore.example/public/v1/explore/search'
    );
  });

  it('leaves every other address as it is', () => {
    expect(withoutExploreQuery('https://api.example/domains?search=x')).toBe('https://api.example/domains?search=x');
  });
});

describe('maskRecordedRequest', () => {
  it('keeps nothing of an Explore request but its address without the query', () => {
    const masked = maskRecordedRequest({
      name: 'https://explore.example/public/v1/explore/search?q=zebra-secret-brand',
      requestBody: 'anything',
      responseBody: '{"applications":[{"application":{"string":"zebra-secret-brand"}}]}',
    });
    expect(masked).toEqual({
      name: 'https://explore.example/public/v1/explore/search',
      requestBody: undefined,
      responseBody: undefined,
    });
    expect(JSON.stringify(masked)).not.toContain('zebra');
  });

  it('redacts a body of any other request that may hold a credential, as posthog-js does unasked', () => {
    const masked = maskRecordedRequest({
      name: 'https://api.example/registrars?search=x',
      requestBody: '{"password":"hunter2"}',
      responseBody: '{"access_token":"abc"}',
    });
    expect(masked.name).toBe('https://api.example/registrars?search=x');
    expect(masked.requestBody).toBe('[redacted]');
    expect(masked.responseBody).toBe('[redacted]');
  });

  it('leaves an ordinary body and a request without bodies alone', () => {
    expect(maskRecordedRequest({ name: 'https://api.example/tlds', responseBody: '{"tlds":[]}' })).toEqual({
      name: 'https://api.example/tlds',
      requestBody: undefined,
      responseBody: '{"tlds":[]}',
    });
  });
});

describe('sourceLink', () => {
  it('is a link for an https address, named by its own host', () => {
    expect(sourceLink('https://www.icann.org/sites/default/files/mir/accountant/accountant-transactions-202608.csv')).toEqual({
      href: 'https://www.icann.org/sites/default/files/mir/accountant/accountant-transactions-202608.csv',
      host: 'icann.org',
    });
    expect(sourceLink('https://mirror.example/a.csv')?.host).toBe('mirror.example');
  });

  it('is no link for anything else', () => {
    expect(sourceLink('javascript:alert(1)')).toBeUndefined();
    expect(sourceLink('http://icann.org/a.csv')).toBeUndefined();
    expect(sourceLink('not an address')).toBeUndefined();
    expect(sourceLink(undefined)).toBeUndefined();
  });
});
