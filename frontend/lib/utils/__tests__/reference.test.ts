import { describe, expect, it } from 'vitest';
import {
  gtldContractState,
  ianaRootUrl,
  icannAgreementUrl,
  isReferenceLookupName,
  referenceDate,
  referenceSourceLabel,
  sameOperatorName,
} from '../reference';

describe('gtldContractState', () => {
  it('reads the state from the flags and dates ICANN publishes', () => {
    expect(gtldContractState({ name: 'com', contractTerminated: false, delegatedOn: '1985-01-01T00:00:00Z' })).toBe('delegated');
    expect(gtldContractState({ name: 'hotel', contractTerminated: false })).toBe('contracted');
    expect(
      gtldContractState({ name: 'goo', contractTerminated: false, delegatedOn: '2014-01-01T00:00:00Z', removedOn: '2020-01-01T00:00:00Z' })
    ).toBe('removed');
  });

  it('puts termination first: a terminated agreement is over whatever the dates say', () => {
    expect(
      gtldContractState({ name: 'abarth', contractTerminated: true, delegatedOn: '2016-08-04T00:00:00Z', removedOn: '2023-06-05T00:00:00Z' })
    ).toBe('terminated');
  });
});

describe('referenceDate', () => {
  it('keeps the calendar date as published, whatever the browser zone', () => {
    expect(referenceDate('2014-12-25T00:00:00Z')).toBe('2014-12-25');
    expect(referenceDate(undefined)).toBe('');
    expect(referenceDate(null)).toBe('');
  });
});

describe('isReferenceLookupName', () => {
  it.each(['amsterdam', 'be', 'xn--3ds443g', ' COM '])('looks %s up', (name) => {
    expect(isReferenceLookupName(name)).toBe(true);
  });

  it.each(['', 'a', 'co.uk', '-bad', 'bad-', 'with space', 'a'.repeat(64)])('does not look %s up', (name) => {
    expect(isReferenceLookupName(name)).toBe(false);
  });
});

describe('sameOperatorName', () => {
  it('ignores case, punctuation, spacing and accents', () => {
    expect(sameOperatorName('VeriSign, Inc.', 'verisign inc')).toBe(true);
    expect(sameOperatorName('HOTEL Top-Level-Domain S.a.r.l', 'Hotel Top Level Domain SARL')).toBe(true);
    expect(sameOperatorName('Société Example', 'Societe Example')).toBe(true);
  });

  it('does not guess beyond that', () => {
    expect(sameOperatorName('Gemeente Amsterdam', 'City of Amsterdam')).toBe(false);
    expect(sameOperatorName('VeriSign, Inc.', 'VeriSign Sarl')).toBe(false);
  });

  it('never matches a missing name', () => {
    expect(sameOperatorName('', '')).toBe(false);
    expect(sameOperatorName(undefined, 'Acme')).toBe(false);
    expect(sameOperatorName('...', '---')).toBe(false);
  });
});

describe('links and labels', () => {
  it('names a known source by publisher and file, and an unknown one by its key', () => {
    expect(referenceSourceLabel('icann-gtlds')).toBe('ICANN gtlds.json');
    expect(referenceSourceLabel('something-new')).toBe('something-new');
  });

  it('builds the public pages for a TLD', () => {
    expect(icannAgreementUrl('amsterdam')).toBe('https://www.icann.org/en/registry-agreements/details/amsterdam');
    expect(ianaRootUrl('xn--3ds443g')).toBe('https://www.iana.org/domains/root/db/xn--3ds443g.html');
  });
});
