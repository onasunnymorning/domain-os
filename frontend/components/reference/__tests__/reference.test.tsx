import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { referenceApi, type GTLDContract, type ReferenceSetStatus, type TLDReference } from '@/lib/api/reference';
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
  },
}));

const lookupTLD = vi.mocked(referenceApi.lookupTLD);
const searchOperators = vi.mocked(referenceApi.searchOperators);

const fetched: ReferenceSetStatus = {
  source: 'icann-gtlds',
  generatedAt: new Date(Date.now() - 5 * 3600_000).toISOString(),
  fetchedAt: new Date(Date.now() - 3600_000).toISOString(),
  url: 'https://www.icann.org/resources/registries/gtlds/v2/gtlds.json',
  entries: 1276,
};

const amsterdam: GTLDContract = {
  name: 'amsterdam',
  registryOperator: 'Gemeente Amsterdam',
  contractSignedOn: '2014-07-24T00:00:00Z',
  delegatedOn: '2014-12-25T00:00:00Z',
  contractTerminated: false,
  specification13: false,
};

const reference = (over: Partial<TLDReference>): TLDReference => ({ name: 'amsterdam', gtldContract: amsterdam, icannGtlds: fetched, ...over });

const show = (ui: React.ReactElement) =>
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);

beforeEach(() => {
  vi.clearAllMocks();
});

describe('TLDReferenceHint', () => {
  it('shows what ICANN knows, with its source and age', async () => {
    lookupTLD.mockResolvedValue(reference({}));
    show(<TLDReferenceHint name="amsterdam" operatorName="Gemeente Amsterdam" />);

    expect(await screen.findByText('Known to ICANN')).toBeInTheDocument();
    expect(screen.getByText('Gemeente Amsterdam')).toBeInTheDocument();
    expect(screen.getByText('Delegated')).toBeInTheDocument();
    expect(screen.getByText('2014-12-25')).toBeInTheDocument();
    expect(screen.getByText(/Source: ICANN gtlds\.json, published .* ago, checked .* ago/)).toBeInTheDocument();
    expect(screen.queryByText(/Check the operator/)).not.toBeInTheDocument();
  });

  it('warns, without blocking, when ICANN names another operator', async () => {
    lookupTLD.mockResolvedValue(reference({}));
    show(<TLDReferenceHint name="amsterdam" operatorName="Acme Registry Inc." />);
    expect(await screen.findByText(/Check the operator before you continue/)).toBeInTheDocument();
  });

  it('brings itself into view when it has a warning, and only then', async () => {
    const scrollIntoView = vi.fn();
    const original = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = scrollIntoView;
    try {
      lookupTLD.mockResolvedValue(reference({}));
      const first = show(<TLDReferenceHint name="amsterdam" operatorName="Gemeente Amsterdam" />);
      await screen.findByText('Known to ICANN');
      expect(scrollIntoView).not.toHaveBeenCalled();
      first.unmount();

      show(<TLDReferenceHint name="amsterdam" operatorName="Acme Registry Inc." />);
      await screen.findByText(/Check the operator before you continue/);
      await waitFor(() => expect(scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' }));
    } finally {
      Element.prototype.scrollIntoView = original;
    }
  });


  it('leaves the scrolling to a caller that asks for it', async () => {
    const scrollIntoView = vi.fn();
    const original = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = scrollIntoView;
    try {
      const onWarning = vi.fn();
      lookupTLD.mockResolvedValue(reference({}));
      show(<TLDReferenceHint name="amsterdam" operatorName="Acme Registry Inc." onWarning={onWarning} />);
      await screen.findByText(/Check the operator before you continue/);
      await waitFor(() => expect(onWarning).toHaveBeenCalledTimes(1));
      expect(scrollIntoView).not.toHaveBeenCalled();
    } finally {
      Element.prototype.scrollIntoView = original;
    }
  });

  it('does not warn for the same operator written differently', async () => {
    lookupTLD.mockResolvedValue(reference({}));
    show(<TLDReferenceHint name="amsterdam" operatorName="GEMEENTE AMSTERDAM." />);
    await screen.findByText('Known to ICANN');
    expect(screen.queryByText(/Check the operator/)).not.toBeInTheDocument();
  });

  it('says so when the agreement was terminated, and that the TLD can still be created', async () => {
    lookupTLD.mockResolvedValue(
      reference({ name: 'abarth', gtldContract: { name: 'abarth', contractTerminated: true, removedOn: '2023-06-05T00:00:00Z' } })
    );
    show(<TLDReferenceHint name="abarth" operatorName="Acme" />);
    expect(await screen.findByText('Agreement terminated')).toBeInTheDocument();
    expect(screen.getByText(/You can still create it here/)).toBeInTheDocument();
    // No operator at ICANN, so nothing to compare the chosen one with.
    expect(screen.queryByText(/Check the operator/)).not.toBeInTheDocument();
  });

  it('says a name is not listed only once the list has been fetched', async () => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null }));
    show(<TLDReferenceHint name="be" />);
    expect(await screen.findByText(/Not in ICANN's list of contracted gTLDs/)).toBeInTheDocument();
  });

  it('stays silent when the list was never fetched', async () => {
    lookupTLD.mockResolvedValue(reference({ gtldContract: null, icannGtlds: null }));
    const { container } = show(<TLDReferenceHint name="amsterdam" />);
    await waitFor(() => expect(lookupTLD).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });

  it('stays silent when the lookup fails', async () => {
    lookupTLD.mockRejectedValue(new Error('boom'));
    const { container } = show(<TLDReferenceHint name="amsterdam" />);
    await waitFor(() => expect(lookupTLD).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });

  it('does not look up a second-level zone', () => {
    const { container } = show(<TLDReferenceHint name="co.uk" />);
    expect(lookupTLD).not.toHaveBeenCalled();
    expect(container).toBeEmptyDOMElement();
  });
});

describe('ReferenceOperatorSuggestions', () => {
  const verisign = {
    name: 'VeriSign, Inc.',
    tlds: [
      { name: 'com', contractTerminated: false },
      { name: 'net', contractTerminated: false },
    ],
  };

  it('offers matching operators and hands the picked one back', async () => {
    searchOperators.mockResolvedValue({ Data: [verisign], Meta: {} });
    const onPick = vi.fn();
    show(<ReferenceOperatorSuggestions search="veri" onPick={onPick} />);

    const option = await screen.findByRole('button', { name: /VeriSign, Inc\./ });
    expect(option).toHaveTextContent('2 gTLDs');
    expect(searchOperators).toHaveBeenCalledWith({ search: 'veri', pagesize: 5 });

    await userEvent.click(option);
    expect(onPick).toHaveBeenCalledWith(verisign);
  });

  it('says when more operators match than are shown', async () => {
    searchOperators.mockResolvedValue({ Data: [verisign], Meta: { PageCursor: 'abc' } });
    show(<ReferenceOperatorSuggestions search="inc" onPick={vi.fn()} />);
    expect(await screen.findByText(/Keep typing to narrow the list/)).toBeInTheDocument();
  });

  it('does not search on a single letter', async () => {
    const { container } = show(<ReferenceOperatorSuggestions search="v" onPick={vi.fn()} />);
    await new Promise((r) => setTimeout(r, 400));
    expect(searchOperators).not.toHaveBeenCalled();
    expect(container).toBeEmptyDOMElement();
  });

  it('shows nothing when no operator matches', async () => {
    searchOperators.mockResolvedValue({ Data: [], Meta: {} });
    const { container } = show(<ReferenceOperatorSuggestions search="zzzz" onPick={vi.fn()} />);
    await waitFor(() => expect(searchOperators).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});

describe('TLDEcosystemCard', () => {
  it('shows the facts, the source and the links out', async () => {
    lookupTLD.mockResolvedValue(reference({}));
    show(<TLDEcosystemCard tld="amsterdam" operatorName="Gemeente Amsterdam" />);

    expect(await screen.findByText('Gemeente Amsterdam')).toBeInTheDocument();
    expect(screen.getByText(/Source: ICANN gtlds\.json/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Registry Agreement at ICANN/ })).toHaveAttribute(
      'href',
      'https://www.icann.org/en/registry-agreements/details/amsterdam'
    );
    expect(screen.getByRole('link', { name: /Root zone record at IANA/ })).toHaveAttribute(
      'href',
      'https://www.iana.org/domains/root/db/amsterdam.html'
    );
  });

  it('points out an operator that differs from the registry\'s own', async () => {
    lookupTLD.mockResolvedValue(reference({}));
    show(<TLDEcosystemCard tld="amsterdam" operatorName="Acme Registry Inc." />);
    expect(await screen.findByText(/ICANN names Gemeente Amsterdam as the operator; this registry has Acme Registry Inc\./)).toBeInTheDocument();
  });

  it('explains a TLD ICANN does not list, and links to IANA only', async () => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null }));
    show(<TLDEcosystemCard tld="be" />);
    expect(await screen.findByText(/Country-code TLDs have no agreement with ICANN/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Registry Agreement at ICANN/ })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Root zone record at IANA/ })).toBeInTheDocument();
  });

  it('points to the Reference Data page when nothing was fetched yet', async () => {
    lookupTLD.mockResolvedValue(reference({ gtldContract: null, icannGtlds: null }));
    show(<TLDEcosystemCard tld="amsterdam" />);
    expect(await screen.findByRole('link', { name: 'Reference Data' })).toHaveAttribute('href', '/reference');
  });

  it('does not look up a zone below a TLD', () => {
    show(<TLDEcosystemCard tld="co.uk" />);
    expect(lookupTLD).not.toHaveBeenCalled();
    expect(screen.getByText(/zone below a top-level domain/)).toBeInTheDocument();
  });
});
