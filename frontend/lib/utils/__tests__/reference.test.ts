import { describe, expect, it } from 'vitest';
import {
  activeGTLDApplications,
  isApplicantOnly,
  uploadedFileName,
  gtldContractState,
  guessTLDType,
  REFERENCE_SOURCES,
  tldTypeLabel,
  ianaRootUrl,
  icannAgreementUrl,
  PUBLIC_SUFFIX_LIST_LABEL,
  canLookUpReference,
  isReferenceLookupName,
  isReferenceZoneName,
  publicSuffixRuleMeaning,
  splitZonesByRegistry,
  operatorNameCloseness,
  operatorNameTokens,
  rankByOperatorName,
  referenceDate,
  referencePhoneToE164,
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

describe('isReferenceZoneName', () => {
  it.each(['co.uk', ' COM.AU ', 'act.edu.au', 'xn--55qx5d.cn'])('takes %s for a zone below a TLD', (name) => {
    expect(isReferenceZoneName(name)).toBe(true);
    expect(canLookUpReference(name)).toBe(true);
  });

  it.each(['', 'uk', 'co..uk', '.uk', 'co.uk.', '-co.uk', 'co-.uk', 'two words.uk', `${'a'.repeat(64)}.uk`])(
    'does not take %s for one',
    (name) => {
      expect(isReferenceZoneName(name)).toBe(false);
    }
  );

  it('leaves a top-level name to isReferenceLookupName', () => {
    expect(canLookUpReference('amsterdam')).toBe(true);
    expect(canLookUpReference('a')).toBe(false);
  });
});

describe('the Public Suffix List', () => {
  const rule = (r: string, kind: 'normal' | 'wildcard' | 'exception' = 'normal') => {
    const suffix = r.replace(/^(\*\.|!)/, '');
    return { rule: r, suffix, tld: suffix.split('.').pop() as string, kind };
  };

  it('is named a community list wherever its source is shown, never by a publisher', () => {
    expect(referenceSourceLabel('public-suffix-list')).toBe('Public Suffix List (community list)');
    expect(PUBLIC_SUFFIX_LIST_LABEL).toBe('Public Suffix List (community list)');
    expect(JSON.stringify(REFERENCE_SOURCES['public-suffix-list'])).not.toMatch(/authorit/i);
  });

  it('says what each kind of rule means for the name asked about', () => {
    expect(publicSuffixRuleMeaning(rule('co.uk'), 'co.uk')).toBe('co.uk: listed by name');
    expect(publicSuffixRuleMeaning(rule('*.ck', 'wildcard'), 'ck')).toBe('*.ck: every name directly under .ck is a suffix');
    expect(publicSuffixRuleMeaning(rule('*.ck', 'wildcard'), 'co.ck')).toBe('*.ck: listed with every name directly under .ck');
    expect(publicSuffixRuleMeaning(rule('!www.ck', 'exception'), 'www.ck')).toMatch(/not a suffix/);
  });

  it('splits zones into those the registry runs and those it does not', () => {
    const zones = [rule('ac.uk'), rule('co.uk'), rule('org.uk')];
    const { here, missing } = splitZonesByRegistry(zones, ['uk', ' CO.UK ', 'be']);
    expect(here.map((z) => z.suffix)).toEqual(['co.uk']);
    expect(missing.map((z) => z.suffix)).toEqual(['ac.uk', 'org.uk']);
    expect(splitZonesByRegistry(null, undefined)).toEqual({ here: [], missing: [] });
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

describe('operatorNameTokens', () => {
  it('keeps the words that identify the company and drops its legal form', () => {
    expect(operatorNameTokens('Acme Registry, Inc.')).toEqual(['acme', 'registry']);
    expect(operatorNameTokens('Acme Registry B.V.')).toEqual(['acme', 'registry']);
    expect(operatorNameTokens('Acme Registry GmbH')).toEqual(['acme', 'registry']);
    expect(operatorNameTokens('Acme Registry S.a.r.l')).toEqual(['acme', 'registry']);
    expect(operatorNameTokens('Acme Registry S.à r.l.')).toEqual(['acme', 'registry']);
    expect(operatorNameTokens('ACME REGISTRY LLC')).toEqual(['acme', 'registry']);
  });

  it('folds accents without splitting the word', () => {
    expect(operatorNameTokens('Société Française du Nom Ltd')).toEqual(['societe', 'francaise', 'du', 'nom']);
  });

  it('keeps a name that is nothing but legal forms', () => {
    expect(operatorNameTokens('Co. Ltd')).toEqual(['co', 'ltd']);
  });
});

describe('operatorNameCloseness', () => {
  it('is 1 for the same company under another legal form, and 0 with no word in common', () => {
    expect(operatorNameCloseness('Acme Registry Inc.', 'Acme Registry B.V.')).toBe(1);
    expect(operatorNameCloseness('Acme Registry Inc.', 'Globex GmbH')).toBe(0);
    expect(operatorNameCloseness('', 'Acme')).toBe(0);
  });

  it('does not count a shared legal form as closeness', () => {
    expect(operatorNameCloseness('Acme Inc.', 'Globex Inc.')).toBe(0);
  });

  it('is the share of distinct words both names have', () => {
    expect(operatorNameCloseness('Acme Registry', 'Acme Registry Services')).toBeCloseTo(2 / 3);
    expect(operatorNameCloseness('Acme Registry', 'Globex Registry')).toBeCloseTo(1 / 3);
  });
});

describe('rankByOperatorName', () => {
  const ops = [
    { RyID: 'GLOBEX', Name: 'Globex Registry Ltd' },
    { RyID: 'ACME-SVC', Name: 'Acme Registry Services LLC' },
    { RyID: 'ACME-BV', Name: 'Acme Registry B.V.' },
    { RyID: 'ACME-HOLD', Name: 'Acme Registry Holdings Europe' },
    { RyID: 'OTHER', Name: 'Other Names Inc' },
  ];
  const rank = (target: string, opts?: { limit?: number; min?: number }) =>
    rankByOperatorName(target, ops, (o) => o.Name, opts).map((o) => o.RyID);

  it('offers the closest operators, best first, and no more than two', () => {
    expect(rank('Acme Registry Inc.')).toEqual(['ACME-BV', 'ACME-SVC']);
  });

  it('leaves out an operator that only shares a common word', () => {
    expect(rank('Acme Registry Inc.', { limit: 10 })).not.toContain('GLOBEX');
    expect(rank('Initech Registry')).toEqual([]);
  });

  it('keeps the given order between equally close operators', () => {
    expect(rank('Registry', { limit: 10 })).toEqual(['GLOBEX', 'ACME-BV']);
    const twins = [{ Name: 'Acme Ltd' }, { Name: 'Acme Inc' }];
    expect(rankByOperatorName('Acme GmbH', twins, (o) => o.Name)).toEqual(twins);
  });

  it('takes a limit and a threshold', () => {
    expect(rank('Acme Registry Inc.', { limit: 1 })).toEqual(['ACME-BV']);
    expect(rank('Acme Registry Inc.', { limit: 10, min: 0.3 })).toEqual(['ACME-BV', 'ACME-SVC', 'ACME-HOLD', 'GLOBEX']);
  });

  it('returns nothing when there is nothing to rank', () => {
    expect(rankByOperatorName('Acme', [], (o: { Name: string }) => o.Name)).toEqual([]);
  });
});

describe('IANA sources and TLD types', () => {
  it('names every source the API reports', () => {
    for (const source of ['icann-gtlds', 'iana-tlds', 'iana-rdap-bootstrap', 'iana-rdap']) {
      expect(REFERENCE_SOURCES[source]?.label, source).toBeTruthy();
    }
    expect(referenceSourceLabel('iana-tlds')).toBe('IANA tlds-alpha-by-domain.txt');
    expect(referenceSourceLabel('iana-rdap')).toBe('IANA RDAP records');
  });

  it('guesses a type from the name as the API does', () => {
    expect(guessTLDType('be')).toBe('country-code');
    expect(guessTLDType('co.uk')).toBe('second-level');
    expect(guessTLDType('amsterdam')).toBe('generic');
    expect(guessTLDType('xn--p1ai')).toBe('generic');
    expect(guessTLDType('')).toBeNull();
  });

  it('labels a type for a badge', () => {
    expect(tldTypeLabel('generic')).toBe('gTLD');
    expect(tldTypeLabel('country-code')).toBe('ccTLD');
    expect(tldTypeLabel('second-level')).toBe('SLD');
    expect(tldTypeLabel(null)).toBe('');
  });
});

describe('2026 round applications', () => {
  const application = (applicant: string, status: string) => ({
    applicationId: `${applicant}-${status}`,
    name: 'mcp',
    variants: [],
    brand: false,
    community: false,
    geoSelfDesignated: false,
    geoConfirmed: false,
    idn: false,
    applicant,
    status,
    labels: [],
  });

  it('keeps only the applications still in the round', () => {
    const apps = [application('A', 'Active'), application('B', 'Withdrawn'), application('C', 'Deactivated'), application('D', 'active')];
    expect(activeGTLDApplications(apps).map((a) => a.applicant)).toEqual(['A']);
    expect(activeGTLDApplications(null)).toEqual([]);
    expect(activeGTLDApplications(undefined)).toEqual([]);
  });

  it('takes an organisation for an applicant only when the API says it holds no agreement', () => {
    expect(isApplicantOnly({ name: 'Abion AB', contracted: false, tlds: [], applications: [] })).toBe(true);
    expect(isApplicantOnly({ name: 'VeriSign, Inc.', contracted: true, tlds: [] })).toBe(false);
    expect(isApplicantOnly({ name: 'VeriSign, Inc.', tlds: [] })).toBe(false);
  });

  it('reads the uploaded file name out of the status URL', () => {
    expect(uploadedFileName('upload:gtld-applications-2026-12-20.csv')).toBe('gtld-applications-2026-12-20.csv');
    expect(uploadedFileName('https://www.icann.org/gtlds.json')).toBe('');
    expect(uploadedFileName(undefined)).toBe('');
  });

  it('names the source as ICANN\'s', () => {
    expect(referenceSourceLabel('icann-gtld-applications')).toBe('ICANN applications CSV');
    expect(REFERENCE_SOURCES['icann-gtld-applications'].about).toMatch(/Uploaded by an administrator/);
  });
});

describe('referencePhoneToE164', () => {
  it.each([
    ['+32 16 28 49 70', '+32.16284970'],
    ['+7 495 730 29 71', '+7.4957302971'],
    ['tel:+1-310-301-5800', '+1.3103015800'],
    ['+32.16284970', '+32.16284970'],
    ['+3216284970', ''],
    ['016 28 49 70', ''],
    ['+32 1234567890123456', ''],
    ['', ''],
    [undefined, ''],
  ])('%s becomes %s', (given, want) => {
    expect(referencePhoneToE164(given)).toBe(want);
  });
});
