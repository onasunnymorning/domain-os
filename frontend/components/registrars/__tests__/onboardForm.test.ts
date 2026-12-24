import { describe, it, expect } from 'vitest';
import {
  EMPTY_ONBOARD_FORM, lookupRunNote, onboardFormErrors, onboardFormWith, onboardRequest, postalInfoType, suggestedAlternatives, suggestedField,
  suggestedValueNotes, suggestedValueShown, type OnboardForm,
} from '../onboardForm';
import type { RegistrarSuggestion } from '@/lib/api/reference';
import { CONNECTION_MOVES } from '../epp/EPPConnectionSection';

const filled: OnboardForm = { ...EMPTY_ONBOARD_FORM, email: ' abuse@registrar.example ', city: ' Amsterdam ', countryCode: 'nl' };

const at = '2026-12-24T09:00:00Z';
const gandi: RegistrarSuggestion = {
  known: true,
  lookupAllowedAt: null,
  reference: { gurId: 81, accreditedRegistrar: { gurId: 81, name: 'Gandi SAS' }, icannRegistrars: null, lookup: null },
  suggestion: {
    gurId: 81,
    postalInfoType: 'int',
    fields: [
      {
        field: 'email',
        proposed: { value: 'abuse@gandi.net', source: 'registrar-rdap', verified: true, asOf: at },
        others: [
          { value: 'abuse@support.gandi.net', source: 'registry-rdap', verified: true, asOf: at },
          { value: 'icann@gandi.net', source: 'icann-registrars', verified: true, asOf: at, caveat: 'not-abuse-contact' },
        ],
      },
      { field: 'voice', proposed: null, others: [{ value: '+33.170377880', source: 'registry-whois', verified: false, caveat: 'not-abuse-contact' }] },
      { field: 'street1', proposed: { value: '63-65 boulevard Massena', source: 'registry-whois', verified: false }, others: [] },
      { field: 'city', proposed: { value: 'Paris', source: 'registry-whois', verified: false }, others: null },
      { field: 'countryCode', proposed: { value: 'FR', source: 'registry-whois', verified: false }, others: [] },
    ],
  },
};

describe('onboardFormErrors', () => {
  it('accepts the required fields alone', () => {
    expect(onboardFormErrors(filled)).toEqual({});
  });

  it('names each required field that is missing or malformed', () => {
    const errors = onboardFormErrors({ ...filled, email: 'abuse', city: ' ', countryCode: 'NLD' });
    expect(Object.keys(errors).sort()).toEqual(['city', 'countryCode', 'email']);
  });

  it('wants a phone or fax in the form the registry stores, and only when one is given', () => {
    expect(onboardFormErrors({ ...filled, voice: '+31.201234567', fax: ' +31.201234568 ' })).toEqual({});
    expect(Object.keys(onboardFormErrors({ ...filled, voice: '+31 20 123 4567', fax: '020 1234568' })).sort()).toEqual(['fax', 'voice']);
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
      stateProvince: 'Noord-Holland', fax: '+31.201234568', whoisServer: ' WHOIS.registrar.example ',
    });
    expect(req.PostalInfo[0].Address).toEqual({ City: 'Amsterdam', CC: 'NL', Street1: 'Damrak 1', SP: 'Noord-Holland', PC: '1012 LG' });
    expect(req.Voice).toBe('+31.201234567');
    expect(req.Fax).toBe('+31.201234568');
    expect(req.URL).toBe('https://registrar.example');
    expect(req.WhoisInfo).toEqual({ Name: 'whois.registrar.example' });
  });

  it('sends street lines without gaps', () => {
    const req = onboardRequest(292, { ...filled, street: '', street2: 'Unit 4', street3: 'Damrak 1' });
    expect(req.PostalInfo[0].Address).toEqual({ City: 'Amsterdam', CC: 'NL', Street1: 'Unit 4', Street2: 'Damrak 1' });
  });

  it('stores an address that is not ASCII as a localized one', () => {
    expect(postalInfoType(filled)).toBe('int');
    const german = { ...filled, street: 'Hauptstraße 1', city: 'München', countryCode: 'DE' };
    expect(postalInfoType(german)).toBe('loc');
    expect(onboardRequest(292, german).PostalInfo[0].Type).toBe('loc');
    // The email and website are not part of the address.
    expect(postalInfoType({ ...filled, url: 'https://münchen.example' })).toBe('int');
  });
});

describe('onboardFormWith', () => {
  it('shows what the suggestion proposes in fields nobody touched', () => {
    const form = onboardFormWith({}, gandi);
    expect(form.email).toBe('abuse@gandi.net');
    expect(form.street).toBe('63-65 boulevard Massena');
    expect(form.city).toBe('Paris');
    expect(form.countryCode).toBe('FR');
    // A phone that is not an abuse contact is offered, not filled in.
    expect(form.voice).toBe('');
    expect(form.url).toBe('');
  });

  it('keeps what was typed, and a field that was emptied stays empty', () => {
    const form = onboardFormWith({ email: 'abuse@example.net', city: '' }, gandi);
    expect(form.email).toBe('abuse@example.net');
    expect(form.city).toBe('');
    expect(form.countryCode).toBe('FR');
  });

  it('is the empty form without a suggestion', () => {
    expect(onboardFormWith({}, undefined)).toEqual(EMPTY_ONBOARD_FORM);
  });

  it('makes a request the form can send as it stands', () => {
    const form = onboardFormWith({}, gandi);
    expect(onboardFormErrors(form)).toEqual({});
    expect(onboardRequest(81, form).PostalInfo[0].Address).toEqual({ City: 'Paris', CC: 'FR', Street1: '63-65 boulevard Massena' });
  });
});

describe('what is shown under a field', () => {
  const email = suggestedField(gandi, 'email');

  it('finds the suggestion by the field of the form', () => {
    expect(suggestedField(gandi, 'street')?.field).toBe('street1');
    expect(suggestedField(gandi, 'fax')).toBeUndefined();
    expect(suggestedField(undefined, 'email')).toBeUndefined();
  });

  it('names the source of the value a field holds, whichever suggested value that is', () => {
    expect(suggestedValueShown(email, ' ABUSE@gandi.net ')?.source).toBe('registrar-rdap');
    expect(suggestedValueShown(email, 'icann@gandi.net')?.source).toBe('icann-registrars');
    expect(suggestedValueShown(email, 'abuse@example.net')).toBeUndefined();
    expect(suggestedValueShown(email, '')).toBeUndefined();
  });

  it('offers every suggested value but the one the field holds', () => {
    expect(suggestedAlternatives(email, 'abuse@gandi.net').map((v) => v.value)).toEqual(['abuse@support.gandi.net', 'icann@gandi.net']);
    expect(suggestedAlternatives(email, 'icann@gandi.net').map((v) => v.value)).toEqual(['abuse@gandi.net', 'abuse@support.gandi.net']);
    expect(suggestedAlternatives(email, '')).toHaveLength(3);
    expect(suggestedAlternatives(suggestedField(gandi, 'city'), 'Paris')).toEqual([]);
    expect(suggestedAlternatives(undefined, 'x')).toEqual([]);
  });

  it('says what a value is worth', () => {
    expect(suggestedValueNotes({ value: 'a', source: 'registrar-rdap', verified: true })).toEqual(['names this IANA ID']);
    expect(suggestedValueNotes({ value: 'a', source: 'registry-whois', verified: false, caveat: 'not-abuse-contact' })).toEqual(['not listed as an abuse contact', 'not verified']);
    expect(suggestedValueNotes({ value: 'a', source: 'registry-rdap', verified: true, kept: true })).toEqual(['names this IANA ID', 'kept from an earlier lookup']);
    // ICANN's list is keyed by IANA ID: saying "verified" of it would add nothing.
    expect(suggestedValueNotes({ value: 'a', source: 'icann-registrars', verified: true, caveat: 'not-abuse-contact' })).toEqual(['not listed as an abuse contact']);
  });
});

describe('CONNECTION_MOVES', () => {
  it('reaches connected only from onboarding, and offers a way back from every state but provisioned', () => {
    expect(CONNECTION_MOVES.provisioned.map((m) => m.to)).toEqual(['onboarding']);
    expect(CONNECTION_MOVES.onboarding.map((m) => m.to)).toEqual(['connected', 'provisioned']);
    expect(CONNECTION_MOVES.connected.map((m) => m.to)).toEqual(['onboarding']);
  });
});

describe('lookupRunNote', () => {
  it('says nothing while the run is under way or when it stored a lookup', () => {
    expect(lookupRunNote(undefined, undefined)).toBeUndefined();
    expect(lookupRunNote('RUNNING', undefined)).toBeUndefined();
    expect(lookupRunNote('COMPLETED', 'refreshed')).toBeUndefined();
  });

  it('says why a run that ended stored nothing', () => {
    expect(lookupRunNote('COMPLETED', 'disabled')).toMatch(/asks no public service/);
    expect(lookupRunNote('COMPLETED', 'skipped')).toMatch(/recent enough/);
    expect(lookupRunNote('COMPLETED', undefined)).toMatch(/without storing anything/);
    for (const status of ['FAILED', 'TIMED_OUT', 'TERMINATED', 'CANCELED']) {
      expect(lookupRunNote(status, undefined)).toMatch(/The lookup failed/);
    }
  });
});
