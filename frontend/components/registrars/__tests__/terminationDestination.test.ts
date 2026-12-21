import { describe, it, expect } from 'vitest';
import {
  buildDestinationRequest,
  destinationFormFor,
  notOnPlatformIANAID,
  parseIANAID,
  totalDomains,
} from '../terminationDestination';
import type { RegistrarTerminationCase } from '@/lib/types/registrar';

const base: RegistrarTerminationCase = {
  ID: 4,
  ClID: '381-gone',
  GurID: 381,
  RegistrarName: 'Gone Registrar Inc.',
  OpenedAt: '2026-12-20T02:00:00Z',
  Domains: [
    { TLD: 'example', Domains: 120 },
    { TLD: 'shop', Domains: 3 },
    { TLD: 'blog', Domains: 1 },
  ],
  Destinations: [],
};

describe('termination destination form', () => {
  it('reads an IANA ID as a whole number above zero', () => {
    expect(parseIANAID(' 146 ')).toBe(146);
    for (const bad of ['', '0', '-1', '1.5', '1e3', 'abc', '12 3']) {
      expect(parseIANAID(bad)).toBeNull();
    }
  });

  it('opens empty for a case with no destination, with a field per TLD', () => {
    expect(destinationFormFor(base)).toEqual({ split: false, all: '', byTLD: { example: '', shop: '', blog: '' } });
    expect(totalDomains(base)).toBe(124);
  });

  it('opens on what is recorded', () => {
    const one = { ...base, Destinations: [{ GurID: 146, ClID: '146-gain', RegistrarName: 'Gain', TLDs: ['blog', 'example', 'shop'] }] };
    expect(destinationFormFor(one)).toMatchObject({ split: false, all: '146', byTLD: { example: '146', shop: '146', blog: '146' } });
    const two = {
      ...base,
      Destinations: [
        { GurID: 146, ClID: '146-gain', RegistrarName: 'Gain', TLDs: ['blog', 'example'] },
        { GurID: 200, ClID: '200-second', RegistrarName: 'Second', TLDs: ['shop'] },
      ],
    };
    expect(destinationFormFor(two)).toEqual({ split: true, all: '', byTLD: { example: '146', shop: '200', blog: '146' } });
  });

  it('sends one registrar with no TLDs when it gains everything', () => {
    expect(buildDestinationRequest(base, { split: false, all: '146', byTLD: {} })).toEqual({
      request: { Destinations: [{ GurID: 146 }] },
    });
  });

  it('groups the TLDs of a split by registrar, each registrar once', () => {
    const { request } = buildDestinationRequest(base, { split: true, all: '', byTLD: { example: '146', shop: '200', blog: '146' } });
    expect(request).toEqual({
      Destinations: [
        { GurID: 146, TLDs: ['example', 'blog'] },
        { GurID: 200, TLDs: ['shop'] },
      ],
    });
  });

  it('says what is missing or wrong instead of sending', () => {
    expect(buildDestinationRequest(base, { split: false, all: '', byTLD: {} }).error).toMatch(/IANA ID/);
    expect(buildDestinationRequest(base, { split: false, all: '381', byTLD: {} }).error).toMatch(/terminated registrar/);
    const missing = buildDestinationRequest(base, { split: true, all: '', byTLD: { example: '146', shop: '', blog: '146' } });
    expect(missing.request).toBeUndefined();
    expect(missing.error).toMatch(/\.shop/);
    expect(buildDestinationRequest(base, { split: true, all: '', byTLD: { example: '381', shop: '1', blog: '1' } }).error).toMatch(/\.example/);
  });

  it('finds the IANA ID to onboard in the refusal of a registrar that is not here', () => {
    const err = (status: number, error: string) => ({ response: { status, data: { error } } });
    expect(notOnPlatformIANAID(err(409, 'gaining registrar is not on the platform: IANA ID 999; onboard it from the directory first'))).toBe(999);
    expect(notOnPlatformIANAID(err(409, 'registrar termination case is closed'))).toBeNull();
    expect(notOnPlatformIANAID(err(400, 'not on the platform: IANA ID 999'))).toBeNull();
    expect(notOnPlatformIANAID(new Error('network'))).toBeNull();
  });
});
