import { describe, it, expect } from 'vitest';
import { onboardFormErrors, onboardRequest, type OnboardForm } from '../onboardForm';
import { CONNECTION_MOVES } from '../epp/EPPConnectionSection';

const filled: OnboardForm = {
  email: ' abuse@registrar.example ', street: '', city: ' Amsterdam ', postalCode: '', countryCode: 'nl', voice: '', url: '',
};

describe('onboardFormErrors', () => {
  it('accepts the required fields alone', () => {
    expect(onboardFormErrors(filled)).toEqual({});
  });

  it('names each required field that is missing or malformed', () => {
    const errors = onboardFormErrors({ ...filled, email: 'abuse', city: ' ', countryCode: 'NLD' });
    expect(Object.keys(errors).sort()).toEqual(['city', 'countryCode', 'email']);
  });
});

describe('onboardRequest', () => {
  it('provisions straight into onboarding, with only the fields that were filled', () => {
    expect(onboardRequest(292, filled)).toEqual({
      GurID: 292,
      Email: 'abuse@registrar.example',
      PostalInfo: [{ Type: 'int', Address: { City: 'Amsterdam', CC: 'NL' } }, null],
      Connection: 'onboarding',
    });
  });

  it('carries the optional fields when given', () => {
    const req = onboardRequest(292, {
      ...filled, street: 'Damrak 1', postalCode: '1012 LG', voice: '+31.201234567', url: 'https://registrar.example',
    });
    expect(req.PostalInfo[0].Address).toEqual({ City: 'Amsterdam', CC: 'NL', Street1: 'Damrak 1', PC: '1012 LG' });
    expect(req.Voice).toBe('+31.201234567');
    expect(req.URL).toBe('https://registrar.example');
  });
});

describe('CONNECTION_MOVES', () => {
  it('reaches connected only from onboarding, and offers a way back from every state but provisioned', () => {
    expect(CONNECTION_MOVES.provisioned.map((m) => m.to)).toEqual(['onboarding']);
    expect(CONNECTION_MOVES.onboarding.map((m) => m.to)).toEqual(['connected', 'provisioned']);
    expect(CONNECTION_MOVES.connected.map((m) => m.to)).toEqual(['onboarding']);
  });
});
