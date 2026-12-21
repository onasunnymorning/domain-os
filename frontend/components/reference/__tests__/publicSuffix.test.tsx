import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { referenceApi, type PublicSuffixRule, type ReferenceSetStatus, type TLDReference } from '@/lib/api/reference';
import { tldsApi } from '@/lib/api/tlds';
import { PublicSuffixFacts, PublicSuffixHint, PublicSuffixZoneOffers } from '../PublicSuffixFacts';
import { TLDEcosystemCard } from '../TLDEcosystemCard';
import { TLDReferenceHint } from '../TLDReferenceHint';

vi.mock('@/lib/api/reference', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  referenceApi: { status: vi.fn(), lookupTLD: vi.fn(), searchOperators: vi.fn(), refresh: vi.fn() },
}));
vi.mock('@/lib/api/tlds', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  tldsApi: { list: vi.fn() },
}));

const lookupTLD = vi.mocked(referenceApi.lookupTLD);
const listTLDs = vi.mocked(tldsApi.list);

const hoursAgo = (h: number) => new Date(Date.now() - h * 3600_000).toISOString();

const gtlds: ReferenceSetStatus = {
  source: 'icann-gtlds',
  generatedAt: hoursAgo(5),
  fetchedAt: hoursAgo(1),
  url: 'https://www.icann.org/resources/registries/gtlds/v2/gtlds.json',
  entries: 1276,
};
const list: ReferenceSetStatus = {
  source: 'public-suffix-list',
  generatedAt: hoursAgo(60),
  fetchedAt: hoursAgo(2),
  url: 'https://publicsuffix.org/list/public_suffix_list.dat',
  entries: 6953,
};

const rule = (r: string, kind: PublicSuffixRule['kind'] = 'normal', comment?: string): PublicSuffixRule => {
  const suffix = r.replace(/^(\*\.|!)/, '');
  return { rule: r, suffix, tld: suffix.split('.').pop() as string, kind, comment };
};

const about = (name: string, over: Partial<TLDReference> = {}): TLDReference => ({
  name,
  gtldContract: null,
  icannGtlds: gtlds,
  publicSuffixList: list,
  publicSuffix: { listed: false, rules: [], zones: [] },
  ...over,
});

const uk = about('uk', {
  publicSuffix: {
    listed: true,
    rules: [rule('uk', 'normal', 'uk : https://www.iana.org/domains/root/db/uk.html\nhttps://www.nominet.uk/')],
    zones: [rule('ac.uk'), rule('co.uk'), rule('gov.uk')],
  },
});
const coUk = about('co.uk', { publicSuffix: { listed: true, rules: [rule('co.uk')], zones: [] } });
const shopUk = about('shop.uk');

const registryRuns = (...names: string[]) =>
  listTLDs.mockResolvedValue({ Data: names.map((Name) => ({ Name })), Meta: {} } as Awaited<ReturnType<typeof tldsApi.list>>);

const show = (ui: React.ReactElement) =>
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);

beforeEach(() => {
  vi.clearAllMocks();
  registryRuns();
});

describe('TLDEcosystemCard, Public Suffix List', () => {
  it('says "listed" for a TLD the list has, under a heading that calls it a community list', async () => {
    lookupTLD.mockResolvedValue(uk);
    registryRuns('uk', 'co.uk');
    show(<TLDEcosystemCard tld="uk" />);

    expect(await screen.findByRole('heading', { name: 'Public Suffix List (community list)' })).toBeInTheDocument();
    expect(screen.getByText('Listed')).toBeInTheDocument();
    expect(screen.getByText('uk: listed by name')).toBeInTheDocument();
    expect(screen.getByText(/Source: Public Suffix List \(community list\), published/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'https://www.nominet.uk/' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /^Public Suffix List$/ })).toHaveAttribute('href', 'https://publicsuffix.org/');
    expect(document.body.textContent).not.toMatch(/authoritative/i);

    const zones = screen.getByRole('list', { name: 'Second-level zones under .uk' });
    expect(within(zones).getAllByRole('listitem')).toHaveLength(3);
    await waitFor(() => expect(zones).toHaveTextContent('.co.ukalready here'));
    expect(screen.getByText(/3 second-level zones listed under \.uk, 1 of them in this registry/)).toBeInTheDocument();
  });

  it('says "listed" for a second-level zone, with no warning', async () => {
    lookupTLD.mockResolvedValue(coUk);
    show(<TLDEcosystemCard tld="co.uk" />);

    expect(await screen.findByText('Listed')).toBeInTheDocument();
    expect(lookupTLD).toHaveBeenCalledWith('co.uk');
    expect(screen.getByText(/zone below a top-level domain/)).toBeInTheDocument();
    expect(screen.queryByText(/isolate cookies/)).not.toBeInTheDocument();
    expect(screen.queryByText(/Not in ICANN/)).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: /^Public Suffix List$/ })).toBeInTheDocument();
  });

  it('warns about cookies for a second-level zone the registry runs that the list does not have, and links to the guidelines', async () => {
    lookupTLD.mockResolvedValue(shopUk);
    show(<TLDEcosystemCard tld="shop.uk" />);

    expect(await screen.findByText('Not listed')).toBeInTheDocument();
    expect(screen.getByText(/will not isolate cookies between its registrants/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /submission guidelines/ })).toHaveAttribute(
      'href',
      'https://github.com/publicsuffix/list/wiki/Guidelines'
    );
    expect(screen.getByText(/This registry does not do that for you/)).toBeInTheDocument();
  });

  it('says "not listed" for a top-level domain without the warning: browsers isolate an unknown TLD anyway', async () => {
    lookupTLD.mockResolvedValue(about('newtld'));
    show(<TLDEcosystemCard tld="newtld" />);

    expect(await screen.findByText('Not listed')).toBeInTheDocument();
    expect(screen.queryByText(/isolate cookies/)).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /submission guidelines/ })).not.toBeInTheDocument();
  });

  it('says the list was never fetched instead of "not listed"', async () => {
    lookupTLD.mockResolvedValue(about('shop.uk', { publicSuffixList: null, publicSuffix: null }));
    show(<TLDEcosystemCard tld="shop.uk" />);

    expect(await screen.findByText('The Public Suffix List has not been fetched yet.')).toBeInTheDocument();
    expect(screen.queryByText('Not listed')).not.toBeInTheDocument();
    expect(screen.queryByText(/isolate cookies/)).not.toBeInTheDocument();
  });

  it('has no such part when the API answers without one', async () => {
    lookupTLD.mockResolvedValue({ name: 'be', gtldContract: null, icannGtlds: gtlds });
    show(<TLDEcosystemCard tld="be" />);

    expect(await screen.findByText(/Country-code TLDs have no agreement with ICANN/)).toBeInTheDocument();
    expect(screen.queryByText(/Public Suffix List \(community list\)/)).not.toBeInTheDocument();
    expect(listTLDs).not.toHaveBeenCalled();
  });
});

describe('PublicSuffixFacts', () => {
  it('explains a wildcard and the exception to it', () => {
    const ck = rule('*.ck', 'wildcard');
    const { unmount } = render(<PublicSuffixFacts reference={about('ck', { publicSuffix: { listed: false, rules: [ck], zones: [] } })} />);
    expect(screen.getByText('*.ck: every name directly under .ck is a suffix')).toBeInTheDocument();
    unmount();

    render(
      <PublicSuffixFacts
        reference={about('www.ck', { publicSuffix: { listed: false, rules: [ck, rule('!www.ck', 'exception')], zones: [] } })}
      />
    );
    expect(screen.getByText('Not listed')).toBeInTheDocument();
    expect(screen.getByText(/!www\.ck: taken out of the wildcard/)).toBeInTheDocument();
  });

  it('does not warn about a zone the registry does not run', () => {
    render(<PublicSuffixFacts reference={shopUk} />);
    expect(screen.getByText('Not listed')).toBeInTheDocument();
    expect(screen.queryByText(/isolate cookies/)).not.toBeInTheDocument();
  });

  it('shows an IDN zone in Unicode', () => {
    const cn = about('cn', {
      publicSuffix: { listed: true, rules: [rule('cn')], zones: [{ ...rule('xn--55qx5d.cn'), uLabel: '公司.cn' }] },
    });
    render(<PublicSuffixFacts reference={cn} />);
    expect(screen.getByText('.公司.cn')).toHaveAttribute('title', '.xn--55qx5d.cn');
  });
});

describe('TLDReferenceHint, Public Suffix List', () => {
  it('lists a ccTLD\'s zones as information and marks the ones the registry has', async () => {
    lookupTLD.mockResolvedValue(uk);
    registryRuns('gov.uk');
    show(<TLDReferenceHint name="uk" />);

    const zones = await screen.findByRole('list', { name: 'Second-level zones under .uk' });
    expect(within(zones).getAllByRole('listitem')).toHaveLength(3);
    await waitFor(() => expect(zones).toHaveTextContent('.gov.ukalready here'));
    expect(screen.getByText(/The Public Suffix List \(community list\) knows 3 second-level zones/)).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('says whether the list has a second-level zone, and nothing about ICANN', async () => {
    lookupTLD.mockResolvedValue(coUk);
    const first = show(<TLDReferenceHint name="co.uk" />);
    expect(await screen.findByText(/is on the Public Suffix List \(community list\)\./)).toBeInTheDocument();
    expect(screen.queryByText(/Not in ICANN/)).not.toBeInTheDocument();
    first.unmount();

    lookupTLD.mockResolvedValue(shopUk);
    show(<TLDReferenceHint name="shop.uk" />);
    expect(await screen.findByText(/is not on the Public Suffix List \(community list\)/)).toBeInTheDocument();
  });

  it('stays silent about the list for a TLD with no zones on it', async () => {
    lookupTLD.mockResolvedValue(about('be', { publicSuffix: { listed: true, rules: [rule('be')], zones: [] } }));
    show(<TLDReferenceHint name="be" />);
    expect(await screen.findByText(/Not in ICANN's list of contracted gTLDs/)).toBeInTheDocument();
    expect(screen.queryByText(/Public Suffix List/)).not.toBeInTheDocument();
    expect(listTLDs).not.toHaveBeenCalled();
  });

  it('stays silent for a second-level zone when the list was never fetched', async () => {
    lookupTLD.mockResolvedValue(about('co.uk', { publicSuffixList: null, publicSuffix: null }));
    const { container } = show(<TLDReferenceHint name="co.uk" />);
    await waitFor(() => expect(lookupTLD).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });

  it('names only the first zones of a long list', () => {
    const many = Array.from({ length: 40 }, (_, i) => rule(`z${String(i).padStart(2, '0')}.no`));
    render(<PublicSuffixHint reference={about('no', { publicSuffix: { listed: true, rules: [rule('no')], zones: many } })} />);
    expect(screen.getAllByRole('listitem')).toHaveLength(12);
    expect(screen.getByText('and 28 more.')).toBeInTheDocument();
  });
});

describe('PublicSuffixZoneOffers', () => {
  it('offers each zone the registry lacks and hands back the one picked', async () => {
    const onCreate = vi.fn();
    render(<PublicSuffixZoneOffers reference={uk} registryTlds={['uk', 'co.uk']} onCreate={onCreate} />);

    expect(screen.queryByRole('button', { name: 'Create .co.uk' })).not.toBeInTheDocument();
    expect(screen.getByRole('list', { name: 'Zones already in this registry' })).toHaveTextContent('.co.uk');
    await userEvent.click(screen.getByRole('button', { name: 'Create .gov.uk' }));
    expect(onCreate).toHaveBeenCalledTimes(1);
    expect(onCreate).toHaveBeenCalledWith('gov.uk');
  });

  it('offers nothing when the registry has every zone', () => {
    render(<PublicSuffixZoneOffers reference={uk} registryTlds={['ac.uk', 'co.uk', 'gov.uk']} onCreate={vi.fn()} />);
    expect(screen.getByText(/This registry already has all of them/)).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('offers nothing while the registry\'s own TLDs are not known, since any zone might be one it has', () => {
    const { rerender } = render(<PublicSuffixZoneOffers reference={uk} onCreate={vi.fn()} />);
    expect(screen.getByText(/Checking which of them this registry already has/)).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();

    rerender(<PublicSuffixZoneOffers reference={uk} registryTldsFailed onCreate={vi.fn()} />);
    expect(screen.getByText(/could not be read, so none is offered here/)).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('renders nothing for a zone below a TLD, a TLD with no zones, and a list never fetched', () => {
    const none = [coUk, about('be'), about('uk', { publicSuffixList: null, publicSuffix: null })];
    for (const reference of none) {
      const { container, unmount } = render(<PublicSuffixZoneOffers reference={reference} onCreate={vi.fn()} />);
      expect(container).toBeEmptyDOMElement();
      unmount();
    }
  });
});
