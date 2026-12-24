import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { referenceApi, type GTLDContract, type ReferenceSetStatus, type RootTLD, type TLDReference } from '@/lib/api/reference';
import { ReferenceOperatorSuggestions } from '../ReferenceOperatorSuggestions';
import { RootContactSuggestions } from '../RootContactSuggestions';
import { RootDetailSuggestions } from '../RootDetailSuggestions';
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

const rootList: ReferenceSetStatus = {
  ...fetched,
  source: 'iana-tlds',
  url: 'https://data.iana.org/TLD/tlds-alpha-by-domain.txt',
  entries: 1435,
};

const be: RootTLD = {
  name: 'be',
  rdapBaseUrl: 'https://rdap.nic.be/',
  record: {
    name: 'be',
    manager: 'DNS Belgium vzw/asbl',
    administrative: { name: 'CEO', organisation: 'DNS Belgium vzw/asbl', email: 'admin@dnsbelgium.example' },
    technical: { name: 'Technical Manager', organisation: 'DNS Belgium vzw/asbl', email: 'tech@dnsbelgium.example' },
    nameservers: ['a.nsset.be', 'b.nsset.be'],
    dsRecords: [{ keyTag: 52756, algorithm: 8, digestType: 2, digest: 'AB' }],
    registeredOn: '1988-08-05T00:00:00Z',
    registryUrl: 'https://www.dnsbelgium.be',
    fetchedAt: new Date(Date.now() - 2 * 86400_000).toISOString(),
  },
};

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

  it('does not look up a name that is not a domain name', () => {
    const { container } = show(<TLDReferenceHint name="co..uk" />);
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

  it('says ICANN and IANA cover top-level domains only for a zone below one, and asks them nothing more', async () => {
    lookupTLD.mockResolvedValue({ name: 'co.uk', gtldContract: null, icannGtlds: fetched });
    show(<TLDEcosystemCard tld="co.uk" />);
    expect(screen.getByText(/zone below a top-level domain/)).toBeInTheDocument();
    await waitFor(() => expect(lookupTLD).toHaveBeenCalledWith('co.uk'));
    expect(screen.queryByText(/Not in ICANN/)).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Root zone record at IANA/ })).not.toBeInTheDocument();
  });

  it('shows IANA\'s record of a TLD ICANN does not list, with each source and its age', async () => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: be, ianaTlds: rootList }));
    show(<TLDEcosystemCard tld="be" />);

    expect(await screen.findByText('At IANA')).toBeInTheDocument();
    // The manager and both contacts, each shown by its organisation.
    expect(screen.getAllByText('DNS Belgium vzw/asbl')).toHaveLength(3);
    expect(screen.getByText('a.nsset.be, b.nsset.be')).toBeInTheDocument();
    expect(screen.getByText('Signed: 1 DS record (key 52756)')).toBeInTheDocument();
    expect(screen.getByText('1988-08-05')).toBeInTheDocument();
    expect(screen.getByText('https://rdap.nic.be/')).toBeInTheDocument();
    expect(screen.getByText(/Source: IANA tlds-alpha-by-domain\.txt, published .* ago, checked .* ago/)).toBeInTheDocument();
    expect(screen.getByText(/Source: IANA RDAP record of \.be, read 2 days ago/)).toBeInTheDocument();
    // A contact is shown by its organisation; its email is offered only where an email is asked for.
    expect(screen.queryByText(/admin@dnsbelgium\.example/)).not.toBeInTheDocument();
  });

  it('says so when IANA\'s record of a root TLD has not been read yet', async () => {
    lookupTLD.mockResolvedValue(reference({ rootTld: { name: 'amsterdam', record: null }, ianaTlds: rootList }));
    show(<TLDEcosystemCard tld="amsterdam" />);
    expect(await screen.findByText(/has not been read yet/)).toBeInTheDocument();
    expect(screen.getByText('In IANA\'s root zone')).toBeInTheDocument();
    expect(screen.queryByText('DNSSEC')).not.toBeInTheDocument();
  });

  it('tells a TLD that is not in the root from a root list that was never fetched', async () => {
    lookupTLD.mockResolvedValue(reference({ rootTld: null, ianaTlds: rootList }));
    const first = show(<TLDEcosystemCard tld="amsterdam" />);
    expect(await screen.findByText(/Not in IANA's root zone/)).toBeInTheDocument();
    first.unmount();

    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: null, ianaTlds: null }));
    show(<TLDEcosystemCard tld="be" />);
    expect(await screen.findByText(/IANA's root zone list has not been fetched yet/)).toBeInTheDocument();
  });

  it('has no IANA part when the API answers without one', async () => {
    lookupTLD.mockResolvedValue(reference({}));
    show(<TLDEcosystemCard tld="amsterdam" />);
    expect(await screen.findByText('Gemeente Amsterdam')).toBeInTheDocument();
    expect(screen.queryByText('At IANA')).not.toBeInTheDocument();
  });
});

describe('RootContactSuggestions', () => {
  it('offers each contact as a labelled suggestion with its organisation, and fills in nothing unasked', async () => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: be, ianaTlds: rootList }));
    const onPickEmail = vi.fn();
    show(<RootContactSuggestions tld="be" onPickEmail={onPickEmail} />);

    expect(await screen.findByText(/Suggestions from IANA's record of/)).toBeInTheDocument();
    expect(screen.getByText('Administrative contact: DNS Belgium vzw/asbl')).toBeInTheDocument();
    expect(screen.getByText('Technical contact: DNS Belgium vzw/asbl')).toBeInTheDocument();
    expect(screen.getByText(/Source: IANA RDAP record, read 2 days ago/)).toBeInTheDocument();
    expect(onPickEmail).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole('button', { name: /tech@dnsbelgium\.example/ }));
    expect(onPickEmail).toHaveBeenCalledWith('tech@dnsbelgium.example');
  });

  it('offers one email once, and says when a contact names no organisation', async () => {
    const record = { ...be.record!, administrative: { email: 'Hostmaster@dnsbelgium.example' }, technical: { organisation: 'DNS Belgium', email: 'hostmaster@dnsbelgium.example' } };
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: { ...be, record }, ianaTlds: rootList }));
    show(<RootContactSuggestions tld="be" onPickEmail={vi.fn()} />);
    expect(await screen.findByText('Administrative contact: no organisation given')).toBeInTheDocument();
    expect(screen.getAllByRole('button')).toHaveLength(1);
  });

  it.each([
    ['the record was never read', { ...be, record: null }],
    ['the record names no email', { ...be, record: { ...be.record!, administrative: { organisation: 'DNS Belgium' }, technical: undefined } }],
    ['the TLD is not in the root', null],
  ])('renders nothing when %s', async (_, rootTld) => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld, ianaTlds: rootList }));
    const { container } = show(<RootContactSuggestions tld="be" onPickEmail={vi.fn()} />);
    await waitFor(() => expect(lookupTLD).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});

describe('RootDetailSuggestions', () => {
  const withPhones = {
    ...be,
    record: {
      ...be.record!,
      administrative: { organisation: 'DNS Belgium vzw/asbl', phone: '+32 16 28 49 70' },
      technical: { organisation: 'Back-end BV', phone: '+31 26 3525500' },
    },
  };

  it("offers the TLD's registration site for the website, and fills in nothing unasked", async () => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: be, ianaTlds: rootList }));
    const onPick = vi.fn();
    show(<RootDetailSuggestions tld="be" field="url" onPick={onPick} />);

    expect(await screen.findByText(/Suggestion from IANA's record of/)).toBeInTheDocument();
    expect(screen.getByText(/Source: IANA RDAP record, read 2 days ago/)).toBeInTheDocument();
    expect(onPick).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole('button', { name: /Registration site/ }));
    expect(onPick).toHaveBeenCalledWith('https://www.dnsbelgium.be');
  });

  it("offers each contact's phone in the registry's form, with its organisation", async () => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: withPhones, ianaTlds: rootList }));
    const onPick = vi.fn();
    show(<RootDetailSuggestions tld="be" field="phone" onPick={onPick} />);

    expect(await screen.findByText('Administrative contact: DNS Belgium vzw/asbl')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /Technical contact: Back-end BV/ }));
    expect(onPick).toHaveBeenCalledWith('+31.263525500');
  });

  it('offers one number once, and leaves out a number with no country code group', async () => {
    const record = { ...be.record!, administrative: { phone: '+32 16 28 49 70' }, technical: { phone: '+32.16284970' } };
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld: { ...be, record }, ianaTlds: rootList }));
    show(<RootDetailSuggestions tld="be" field="phone" onPick={vi.fn()} />);
    expect(await screen.findByText('Administrative contact: no organisation given')).toBeInTheDocument();
    expect(screen.getAllByRole('button')).toHaveLength(1);
  });

  it.each([
    ['the record was never read', 'url', { ...be, record: null }],
    ['the record has no registration site', 'url', { ...be, record: { ...be.record!, registryUrl: undefined } }],
    ['the site is not a web address', 'url', { ...be, record: { ...be.record!, registryUrl: 'javascript:alert(1)' } }],
    ['no contact has a phone', 'phone', be],
    ['the phone cannot be put in the registry form', 'phone', { ...be, record: { ...be.record!, administrative: { phone: '016284970' } } }],
  ] as const)('renders nothing when %s', async (_, field, rootTld) => {
    lookupTLD.mockResolvedValue(reference({ name: 'be', gtldContract: null, rootTld, ianaTlds: rootList }));
    const { container } = show(<RootDetailSuggestions tld="be" field={field} onPick={vi.fn()} />);
    await waitFor(() => expect(lookupTLD).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});
