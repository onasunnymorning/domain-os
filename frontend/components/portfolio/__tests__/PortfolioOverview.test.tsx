import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import type { PortfolioAnalytics, PortfolioAnalyticsParams } from '@/lib/api/analytics';
import { PortfolioOverview } from '../PortfolioOverview';

const getPortfolioAnalytics = vi.fn();
vi.mock('@/lib/api/analytics', () => ({
  getPortfolioAnalytics: (params: PortfolioAnalyticsParams) => getPortfolioAnalytics(params),
}));
vi.mock('@/lib/hooks/useTLDs', () => ({
  useAllTLDNames: () => ({ data: ['club', 'shop'] }),
  useTLD: (name: string) => ({
    isLoading: false,
    data: { Name: name, Type: 'generic', EnableDNS: true, RegistrarCount: 4 },
  }),
}));
vi.mock('@/lib/hooks/usePhases', () => ({
  useActivePhases: () => ({
    isLoading: false,
    data: [
      {
        name: 'ga',
        type: 'GA',
        premiumListName: 'club-premium',
        prices: [{ currency: 'USD', registrationAmount: 1200, renewalAmount: 1450 }],
      },
    ],
  }),
}));
vi.mock('@/lib/hooks/useRegistrars', () => ({
  useRegistrars: () => ({ data: { Data: [{ ClID: 'lakeshore', Name: 'Lakeshore Domains Inc' }] } }),
}));
// The chart measures its container, which jsdom cannot do.
vi.mock('../HorizonChart', () => ({ HorizonChart: () => <div data-testid="chart" /> }));

const m = (registrations: number, deletions: number, dum: number) => ({
  registrations,
  deletions,
  net_adds: registrations - deletions,
  domains_under_management: dum,
});

const portfolio: PortfolioAnalytics = {
  from: '',
  to: '',
  bucket: 'day',
  totals: m(98, 78, 1395),
  active_registrars: 2,
  tlds: [
    { tld: 'club', active_registrars: 2, ...m(9, 71, 635) },
    { tld: 'shop', active_registrars: 2, ...m(89, 7, 760) },
  ],
  registrars: [
    { tld: 'club', registrar_clid: 'lakeshore', ...m(0, 53, 150) },
    { tld: 'shop', registrar_clid: 'northwind', ...m(45, 0, 280) },
  ],
  series: [],
};

const club: PortfolioAnalytics = {
  ...portfolio,
  tld: 'club',
  totals: m(9, 71, 635),
  tlds: [portfolio.tlds[0]],
  registrars: [portfolio.registrars[0]],
};

const replace = vi.fn();

function renderAt(query: string) {
  vi.mocked(useSearchParams).mockReturnValue(
    new URLSearchParams(query) as unknown as ReturnType<typeof useSearchParams>
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <PortfolioOverview />
    </QueryClientProvider>
  );
}

describe('PortfolioOverview', () => {
  beforeEach(() => {
    replace.mockClear();
    getPortfolioAnalytics.mockReset();
    getPortfolioAnalytics.mockImplementation((params: PortfolioAnalyticsParams) =>
      Promise.resolve(params.tld === 'club' ? club : portfolio)
    );
    vi.mocked(useRouter).mockReturnValue({ replace } as unknown as ReturnType<typeof useRouter>);
    vi.mocked(usePathname).mockReturnValue('/portfolio');
  });

  it('shows the portfolio, with the declining TLD visible inside the growth', async () => {
    renderAt('period=90d');

    expect(await screen.findByText('1,395')).toBeInTheDocument();
    expect(screen.getByText('Your portfolio added 20 domains in the last 90 days.')).toBeInTheDocument();

    const tlds = within(screen.getByRole('heading', { name: 'TLD Top Movers' }).closest('div')!.parentElement!.parentElement!);
    const clubRow = tlds.getByRole('link', { name: /\.club/ });
    expect(clubRow).toHaveTextContent('−62');
    // Opening the TLD keeps the period.
    expect(clubRow).toHaveAttribute('href', '/portfolio?tld=club&period=90d');

    expect(screen.queryByRole('region', { name: '.club configuration' })).not.toBeInTheDocument();
  });

  it('narrowed to a TLD: its figures, its registrars and how it is set up', async () => {
    renderAt('tld=club&period=90d');

    expect(await screen.findByText('.club lost 62 domains in the last 90 days.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Registrars in .club' })).toBeInTheDocument();
    expect(await screen.findByText('Lakeshore Domains Inc')).toBeInTheDocument();

    const config = screen.getByRole('region', { name: '.club configuration' });
    expect(config).toHaveTextContent('gTLD');
    expect(config).toHaveTextContent('$12 / $14.50');
    expect(config).toHaveTextContent('club-premium');
    expect(config).toHaveTextContent('Enabled');
    expect(within(config).getByRole('link', { name: /Manage in Admin/ })).toHaveAttribute('href', '/tlds/club');
  });

  it('keeps both TLDs listed when one is chosen, and the way back keeps the period', async () => {
    renderAt('tld=club&period=90d');

    const shopRow = await screen.findByRole('link', { name: /\.shop/ });
    expect(shopRow).toHaveAttribute('href', '/portfolio?tld=shop&period=90d');
    // The chosen TLD's own row leads back to the whole portfolio.
    const clubRow = screen.getByRole('link', { name: /\.club/ });
    expect(clubRow).toHaveAttribute('aria-current', 'true');
    expect(clubRow).toHaveAttribute('href', '/portfolio?period=90d');

    await userEvent.click(screen.getByRole('button', { name: 'All TLDs' }));
    expect(replace).toHaveBeenCalledWith('/portfolio?period=90d', { scroll: false });
  });

  it('asks for the period and for the one it is compared with', async () => {
    renderAt('period=last-month');
    await screen.findByText('1,395');

    const windows = getPortfolioAnalytics.mock.calls.map(([p]) => p as PortfolioAnalyticsParams);
    const current = windows.find((w) => w.to === windows.map((x) => x.to).sort().at(-1))!;
    expect(windows.some((w) => w.to === current.from), 'the window just before').toBe(true);
    expect(windows.every((w) => w.bucket === 'day')).toBe(true);
  });

  it('marks what the backend cannot supply yet', async () => {
    renderAt('');
    await screen.findByText('1,395');
    for (const name of ['Net transaction revenue', 'Renewal rate', 'Premium revenue']) {
      expect(screen.getByRole('button', { name: `${name}: not built yet` })).toBeInTheDocument();
    }
  });

  it('explains a figure when its label is pressed, and puts it away again', async () => {
    renderAt('');
    await screen.findByText('1,395');
    const label = screen.getByRole('button', { name: 'Domains deleted: what this counts' });
    await userEvent.click(label);
    expect(screen.getByRole('note')).toHaveTextContent('Domains purged in the period.');
    await userEvent.click(label);
    expect(screen.queryByRole('note')).not.toBeInTheDocument();
  });

  it('says why when the figures are refused', async () => {
    getPortfolioAnalytics.mockRejectedValue({
      isAxiosError: true,
      response: { status: 400, data: { error: 'use a token with the registry:platform:admin permission' } },
    });
    renderAt('');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('The portfolio figures could not be shown.');
    expect(alert).toHaveTextContent('registry:platform:admin');
    expect(screen.queryByText('TLD Top Movers')).not.toBeInTheDocument();
  });
});
