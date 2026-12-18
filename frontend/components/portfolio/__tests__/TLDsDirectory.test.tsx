import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import type { TLDRow } from '@/lib/portfolio/tldDirectory';
import { TLDsDirectory } from '../TLDsDirectory';

const row = (name: string, over: Partial<TLDRow> = {}): TLDRow => ({
  name,
  type: 'generic',
  typeLabel: 'gTLD',
  status: 'GA',
  phaseName: 'ga',
  domains: 100,
  registrars: 2,
  net30: 5,
  dns: 'enabled',
  createRenew: '$12 / $14.50',
  premiumList: '',
  ...over,
});

const directory = {
  rows: [row('club', { net30: -62, domains: 635 }), row('shop'), row('co', { type: 'country-code', typeLabel: 'ccTLD', dns: 'disabled' })],
  isLoading: false,
  isError: false,
  error: null,
  refetch: vi.fn(),
  phasesPending: false,
  analyticsError: null as string | null,
  truncated: false,
};
vi.mock('@/lib/hooks/useTLDDirectory', () => ({
  TLD_DIRECTORY_LIMIT: 1000,
  useTLDDirectory: () => directory,
}));

const replace = vi.fn();
const push = vi.fn();

function renderAt(query: string) {
  vi.mocked(useSearchParams).mockReturnValue(
    new URLSearchParams(query) as unknown as ReturnType<typeof useSearchParams>
  );
  return render(<TLDsDirectory />);
}

describe('TLDsDirectory', () => {
  beforeEach(() => {
    replace.mockClear();
    push.mockClear();
    directory.isError = false;
    directory.analyticsError = null;
    vi.mocked(useRouter).mockReturnValue({ replace, push } as unknown as ReturnType<typeof useRouter>);
    vi.mocked(usePathname).mockReturnValue('/portfolio/tlds');
  });

  it('lists every TLD with its figures, the declining one included', () => {
    renderAt('');
    const table = screen.getByRole('table', { name: 'Configured TLDs' });
    const club = within(table).getByRole('link', { name: '.club' }).closest('tr')!;
    expect(club).toHaveTextContent('635');
    expect(club).toHaveTextContent('−62');
    expect(club).toHaveTextContent('$12 / $14.50');
    expect(screen.getByText('3 of 3')).toBeInTheDocument();
  });

  it('opens the overview narrowed to the TLD, by its link or anywhere on its row', async () => {
    renderAt('');
    const table = screen.getByRole('table', { name: 'Configured TLDs' });
    const link = within(table).getByRole('link', { name: '.club' });
    expect(link).toHaveAttribute('href', '/portfolio?tld=club');
    await userEvent.click(within(link.closest('tr')!).getByText('635'));
    expect(push).toHaveBeenCalledWith('/portfolio?tld=club');
  });

  it('narrows by the filter in the address and counts what is left', () => {
    renderAt('type=country-code');
    const table = screen.getByRole('table', { name: 'Configured TLDs' });
    expect(within(table).getAllByRole('row')).toHaveLength(2);
    expect(within(table).getByRole('link', { name: '.co' })).toBeInTheDocument();
    expect(screen.getByText('1 of 3')).toBeInTheDocument();
  });

  it('writes a facet choice to the address, keeping the others', async () => {
    renderAt('q=c');
    await userEvent.click(screen.getByRole('button', { name: 'DNS: All' }));
    await userEvent.click(screen.getByRole('option', { name: /Disabled/ }));
    expect(replace).toHaveBeenCalledWith('/portfolio/tlds?q=c&dns=disabled', { scroll: false });
  });

  it('says so when nothing matches, and Reset clears every filter', async () => {
    renderAt('q=zzz&type=generic');
    expect(screen.getAllByText('No TLDs match these filters').length).toBeGreaterThan(0);
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(replace).toHaveBeenCalledWith('/portfolio/tlds', { scroll: false });
  });

  it('keeps every letter typed, though the address lags behind', async () => {
    // The address never changes in this test: the worst case of a slow one.
    renderAt('');
    const input = screen.getByRole('searchbox', { name: 'Search TLDs' });
    await userEvent.type(input, 'club');
    expect(input).toHaveValue('club');
    expect(replace).toHaveBeenLastCalledWith('/portfolio/tlds?q=club', { scroll: false });
    const table = screen.getByRole('table', { name: 'Configured TLDs' });
    expect(within(table).getAllByRole('row')).toHaveLength(2);
  });

  it('offers no Reset when nothing is filtered', () => {
    renderAt('');
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
  });

  it('marks the columns the backend cannot fill yet', () => {
    renderAt('');
    expect(screen.getAllByRole('button', { name: 'Renewal rate: not built yet' })).toHaveLength(3);
    expect(screen.getAllByRole('button', { name: 'Last escrow: not built yet' })).toHaveLength(3);
  });

  it('keeps the list when the 30-day figures are refused, and says why they are missing', () => {
    directory.analyticsError = 'use a token with the registry:platform:admin permission';
    renderAt('');
    expect(screen.getByRole('note')).toHaveTextContent('registry:platform:admin');
    expect(screen.getByRole('table', { name: 'Configured TLDs' })).toBeInTheDocument();
  });

  it('says the list could not be read when it could not', () => {
    directory.isError = true;
    renderAt('');
    expect(screen.getByRole('alert')).toHaveTextContent('The TLD list could not be shown.');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});
