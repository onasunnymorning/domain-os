import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  referenceApi,
  type GTLDApplication,
  type ReferenceOperator,
  type ReferenceSetStatus,
  type TLDReference,
} from '@/lib/api/reference';
import { ReferenceOperatorSuggestions } from '../ReferenceOperatorSuggestions';
import { TLDEcosystemCard } from '../TLDEcosystemCard';
import { TLDReferenceHint } from '../TLDReferenceHint';

vi.mock('@/lib/api/reference', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  referenceApi: {
    status: vi.fn(),
    lookupTLD: vi.fn(),
    searchOperators: vi.fn(),
    refresh: vi.fn(),
    uploadGTLDApplications: vi.fn(),
  },
}));

const lookupTLD = vi.mocked(referenceApi.lookupTLD);
const searchOperators = vi.mocked(referenceApi.searchOperators);

const gtlds: ReferenceSetStatus = {
  source: 'icann-gtlds',
  generatedAt: new Date(Date.now() - 5 * 3600_000).toISOString(),
  fetchedAt: new Date(Date.now() - 3600_000).toISOString(),
  url: 'https://www.icann.org/resources/registries/gtlds/v2/gtlds.json',
  entries: 1276,
};

const uploadedAt = new Date(Date.now() - 2 * 86400_000).toISOString();
const uploaded: ReferenceSetStatus = {
  source: 'icann-gtld-applications',
  generatedAt: uploadedAt,
  fetchedAt: uploadedAt,
  url: 'upload:gtld-applications-2026-12-20T22-30-36-991Z.csv',
  entries: 2783,
};

const application = (over: Partial<GTLDApplication>): GTLDApplication => ({
  applicationId: 'CRRI2564-T28613',
  name: 'mcp',
  variants: [],
  brand: false,
  community: false,
  geoSelfDesignated: false,
  geoConfirmed: false,
  idn: false,
  applicant: 'Charleston Road Registry Inc.',
  type: 'New gTLD',
  status: 'Active',
  processingStage: 'String Evaluation Processing',
  location: 'US',
  region: 'NA',
  labels: ['Open Comment Period'],
  ...over,
});

const google = application({ community: true });
const openai = application({ applicationId: 'OOL2640T-T11111', applicant: 'OPENAI OPCO, LLC' });
const radix = application({ applicationId: 'RTIS2650T-T22222', applicant: 'Radix Technologies Inc SEZC' });
const tidal = application({ applicationId: 'TCL2660T-T33333', applicant: 'Tidal Case, LLC' });
const shortdot = application({ applicationId: 'NA2626T-T80159', applicant: 'ShortDot (Ireland) Limited', status: 'Withdrawn' });
const replaced = application({
  applicationId: 'CS2678T-T83663-R',
  applicant: 'Cardano Stiftung',
  type: 'Replacement String',
  status: 'Deactivated',
  processingStage: 'Pre-Evaluation Processing',
  labels: [],
});

/** A name ICANN has no agreement for, with the applications given. */
const applied = (name: string, applications: GTLDApplication[] | null, over: Partial<TLDReference> = {}): TLDReference => ({
  name,
  gtldContract: null,
  icannGtlds: gtlds,
  gtldApplications: applications,
  icannGtldApplications: applications === null ? null : uploaded,
  ...over,
});

const show = (ui: React.ReactElement) =>
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);

beforeEach(() => {
  vi.clearAllMocks();
});

describe('TLDReferenceHint, for a name applied for in the 2026 round', () => {
  it('says who applied and with what status, with the upload it came from', async () => {
    lookupTLD.mockResolvedValue(applied('abion', [application({ applicationId: 'AA2634T-T39423', name: 'abion', applicant: 'Abion AB', brand: true })]));
    show(<TLDReferenceHint name="abion" />);

    expect(await screen.findByText(/Applied for in the 2026 round by/)).toHaveTextContent(
      'Applied for in the 2026 round by Abion AB, status Active.'
    );
    expect(screen.getByText(/Not in ICANN's list of contracted gTLDs/)).toBeInTheDocument();
    expect(screen.getByText(/Source: ICANN applications CSV, uploaded 2 days ago/)).toBeInTheDocument();
  });

  it('names several active applicants and proposes none of them', async () => {
    lookupTLD.mockResolvedValue(applied('mcp', [google, openai, radix, tidal, shortdot]));
    show(<TLDReferenceHint name="mcp" />);

    const line = await screen.findByText(/Applied for in the 2026 round by/);
    expect(line).toHaveTextContent('by 4 applicants, all with status Active');
    expect(line).toHaveTextContent('Charleston Road Registry Inc.; OPENAI OPCO, LLC; Radix Technologies Inc SEZC and 1 more');
    expect(line).toHaveTextContent('none is proposed as the operator');
    expect(line).not.toHaveTextContent('ShortDot', { normalizeWhitespace: true });
  });

  it('makes the sentence from active applications only', async () => {
    lookupTLD.mockResolvedValue(applied('mcp', [google, shortdot, replaced]));
    show(<TLDReferenceHint name="mcp" />);

    const line = await screen.findByText(/Applied for in the 2026 round by/);
    expect(line).toHaveTextContent('by Charleston Road Registry Inc., status Active.');
    expect(line).not.toHaveTextContent('Withdrawn');
    expect(line).not.toHaveTextContent('Cardano');
  });

  it('names nobody when no application is still active', async () => {
    lookupTLD.mockResolvedValue(applied('cardano', [replaced, shortdot]));
    show(<TLDReferenceHint name="cardano" />);

    const line = await screen.findByText(/Applied for in the 2026 round/);
    expect(line).toHaveTextContent('no application is still active: Deactivated, Withdrawn.');
    expect(line).not.toHaveTextContent('Cardano Stiftung');
    expect(line).not.toHaveTextContent('ShortDot');
  });

  it('says nothing about the round when nobody applied for the name', async () => {
    lookupTLD.mockResolvedValue(applied('example', []));
    show(<TLDReferenceHint name="example" />);

    expect(await screen.findByText(/Not in ICANN's list of contracted gTLDs/)).toBeInTheDocument();
    expect(screen.queryByText(/2026 round/)).not.toBeInTheDocument();
    expect(screen.queryByText(/applications CSV/)).not.toBeInTheDocument();
  });

  it('says nothing about the round before the applications were ever uploaded', async () => {
    lookupTLD.mockResolvedValue(applied('mcp', null));
    show(<TLDReferenceHint name="mcp" />);

    expect(await screen.findByText(/Not in ICANN's list of contracted gTLDs/)).toBeInTheDocument();
    expect(screen.queryByText(/2026 round/)).not.toBeInTheDocument();
  });

  it('speaks from the applications alone when gtlds.json was never fetched', async () => {
    lookupTLD.mockResolvedValue(applied('mcp', [google], { icannGtlds: null }));
    show(<TLDReferenceHint name="mcp" />);

    expect(await screen.findByText(/Applied for in the 2026 round by/)).toBeInTheDocument();
    expect(screen.queryByText(/Not in ICANN's list/)).not.toBeInTheDocument();
  });

  it('leaves a contracted gTLD to its agreement, whoever applied for a variant of it', async () => {
    lookupTLD.mockResolvedValue(
      applied('amsterdam', [application({ name: 'amsterdam', applicant: 'Someone Else B.V.' })], {
        gtldContract: { name: 'amsterdam', registryOperator: 'Gemeente Amsterdam', contractTerminated: false, delegatedOn: '2014-12-25T00:00:00Z' },
      })
    );
    show(<TLDReferenceHint name="amsterdam" />);

    expect(await screen.findByText('Known to ICANN')).toBeInTheDocument();
    expect(screen.queryByText(/Applied for in the 2026 round/)).not.toBeInTheDocument();
  });
});

describe('TLDEcosystemCard, 2026 round applications', () => {
  it('lists every application as history, each with its status', async () => {
    lookupTLD.mockResolvedValue(
      applied('mcp', [
        google,
        openai,
        shortdot,
        application({
          applicationId: 'IDOL2621T-T27980',
          applicant: 'Internet DotTrademark Organisation Limited',
          type: 'New gTLD with Variants',
          idn: true,
          variants: [{ name: 'xn--kbto70f', uLabel: '官網' }],
          labels: ['Open Comment Period', 'Variant Included'],
          status: 'Deactivated',
        }),
      ])
    );
    show(<TLDEcosystemCard tld="mcp" />);

    expect(await screen.findByRole('heading', { name: '2026 round applications' })).toBeInTheDocument();
    expect(screen.getByText(/4 applications, 2 still active\./)).toHaveTextContent('Several applicants are active for this string');

    const rows = screen.getAllByRole('listitem');
    expect(rows).toHaveLength(4);
    expect(within(rows[0]).getByText('Charleston Road Registry Inc.')).toBeInTheDocument();
    expect(within(rows[0]).getByText('Active')).toBeInTheDocument();
    expect(rows[0]).toHaveTextContent('New gTLD · Community · String Evaluation Processing · US');
    expect(rows[0]).toHaveTextContent('CRRI2564-T28613');
    expect(within(rows[2]).getByText('ShortDot (Ireland) Limited')).toBeInTheDocument();
    expect(within(rows[2]).getByText('Withdrawn')).toBeInTheDocument();
    expect(within(rows[3]).getByText('Deactivated')).toBeInTheDocument();
    expect(rows[3]).toHaveTextContent('With variant .官網 (xn--kbto70f)');
    expect(rows[3]).toHaveTextContent('Flagged: Open Comment Period, Variant Included');

    expect(screen.getByText(/Source: ICANN applications CSV, uploaded 2 days ago/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /2026 round applications at ICANN/ })).toHaveAttribute(
      'href',
      'https://newgtldprogram-aps.icann.org/applications'
    );
  });

  it('does not call one applicant with two applications several applicants', async () => {
    lookupTLD.mockResolvedValue(applied('mcp', [google, application({ applicationId: 'CRRI2564-T99999' })]));
    show(<TLDEcosystemCard tld="mcp" />);

    expect(await screen.findByText(/2 applications, 2 still active\./)).not.toHaveTextContent('Several applicants');
  });

  it('says so when nobody applied, with the source', async () => {
    lookupTLD.mockResolvedValue(applied('amsterdam', []));
    show(<TLDEcosystemCard tld="amsterdam" />);

    expect(await screen.findByText('Nobody applied for .amsterdam in the 2026 round.')).toBeInTheDocument();
    expect(screen.getByText(/Source: ICANN applications CSV/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /2026 round applications at ICANN/ })).not.toBeInTheDocument();
  });

  it('points to the Reference Data page when the applications were never uploaded', async () => {
    lookupTLD.mockResolvedValue(applied('amsterdam', null));
    show(<TLDEcosystemCard tld="amsterdam" />);

    expect(await screen.findByText(/The 2026 round applications have not been uploaded yet/)).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Reference Data' })[0]).toHaveAttribute('href', '/reference');
  });

  it('has no applications part when the API answers without one', async () => {
    lookupTLD.mockResolvedValue({ name: 'amsterdam', gtldContract: null, icannGtlds: gtlds });
    show(<TLDEcosystemCard tld="amsterdam" />);

    expect(await screen.findByText(/Not in ICANN's list of contracted gTLDs/)).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: '2026 round applications' })).not.toBeInTheDocument();
  });
});

describe('ReferenceOperatorSuggestions, applicants', () => {
  const abion: ReferenceOperator = {
    name: 'Abion AB',
    contracted: false,
    tlds: [],
    applications: [{ applicationId: 'AA2634T-T39423', name: 'abion' }],
  };
  const charleston: ReferenceOperator = {
    name: 'Charleston Road Registry Inc.',
    contracted: true,
    tlds: [{ name: 'google', contractTerminated: false }],
    applications: [
      { applicationId: 'CRRI2564-T28613', name: 'mcp' },
      { applicationId: 'CRRI2564-T28614', name: 'gemini' },
    ],
  };

  it('offers an applicant labelled as an applicant, not as an operator of gTLDs', async () => {
    searchOperators.mockResolvedValue({ Data: [abion, charleston], Meta: {} });
    const onPick = vi.fn();
    show(<ReferenceOperatorSuggestions search="ab" onPick={onPick} />);

    const applicant = await screen.findByRole('button', { name: /Abion AB/ });
    expect(applicant).toHaveTextContent('Applicant, 2026 round · 1 application');
    expect(applicant).not.toHaveTextContent('gTLD');
    expect(screen.getByText(/not in ICANN's list of contracted operators under this name/)).toBeInTheDocument();

    const operator = screen.getByRole('button', { name: /Charleston Road Registry Inc\./ });
    expect(operator).toHaveTextContent('1 gTLD · 2 applied for');
    expect(operator).not.toHaveTextContent('Applicant');

    await userEvent.click(applicant);
    expect(onPick).toHaveBeenCalledWith(abion);
  });

  it('explains nothing about applicants when none is offered', async () => {
    searchOperators.mockResolvedValue({ Data: [{ name: 'VeriSign, Inc.', tlds: [{ name: 'com', contractTerminated: false }] }], Meta: {} });
    show(<ReferenceOperatorSuggestions search="veri" onPick={vi.fn()} />);

    expect(await screen.findByRole('button', { name: /VeriSign, Inc\./ })).toHaveTextContent('1 gTLD');
    expect(screen.queryByText(/contracted operators under this name/)).not.toBeInTheDocument();
  });
});
