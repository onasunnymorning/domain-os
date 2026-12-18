import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import type { RegistrarRow } from '@/lib/portfolio/registrarDirectory';
import { RegistrarsDirectory } from '../RegistrarsDirectory';

const row = (clid: string, name: string, over: Partial<RegistrarRow> = {}): RegistrarRow => ({
  clid,
  name,
  gurid: 0,
  status: 'ok',
  domains: 100,
  net30: 5,
  tlds: ['shop'],
  ...over,
});

const directory = {
  rows: [
    row('lakeshore', 'Lakeshore Domains Inc', { net30: -53, domains: 342, gurid: 9002, tlds: ['club', 'shop'] }),
    row('northwind', 'Northwind Registrar Ltd'),
    row('acme', 'Acme Names', { status: 'readonly', tlds: ['a', 'b', 'c', 'd', 'e', 'f'] }),
  ],
  isLoading: false,
  isError: false,
  refetch: vi.fn(),
  analyticsError: null as string | null,
  truncated: false,
};
vi.mock('@/lib/hooks/useRegistrarDirectory', () => ({
  REGISTRAR_DIRECTORY_LIMIT: 1000,
  useRegistrarDirectory: (tld?: string) => {
    askedFor.push(tld ?? '');
    return directory;
  },
}));

const askedFor: string[] = [];
const replace = vi.fn();

function renderAt(query: string) {
  vi.mocked(useSearchParams).mockReturnValue(
    new URLSearchParams(query) as unknown as ReturnType<typeof useSearchParams>
  );
  return render(<RegistrarsDirectory />);
}

const table = () => screen.getByRole('table', { name: 'Accredited registrars' });

describe('RegistrarsDirectory', () => {
  beforeEach(() => {
    replace.mockClear();
    directory.isError = false;
    directory.analyticsError = null;
    vi.mocked(useRouter).mockReturnValue({ replace } as unknown as ReturnType<typeof useRouter>);
    vi.mocked(usePathname).mockReturnValue('/portfolio/registrars');
  });

  it('lists each registrar with its domains, movement and accreditations', () => {
    renderAt('');
    const lakeshore = within(table()).getByText('Lakeshore Domains Inc').closest('tr')!;
    expect(lakeshore).toHaveTextContent('342');
    expect(lakeshore).toHaveTextContent('−53');
    expect(lakeshore).toHaveTextContent('lakeshore · IANA 9002');
    expect(within(lakeshore).getByRole('link', { name: '.club' })).toHaveAttribute('href', '/portfolio?tld=club');
    expect(screen.getByText('3 of 3')).toBeInTheDocument();
  });

  it('names a status only when it is not active, and counts accreditations past the first few', () => {
    renderAt('');
    const acme = within(table()).getByText('Acme Names').closest('tr')!;
    expect(acme).toHaveTextContent('Read-only');
    expect(acme).toHaveTextContent('+2 more');
    expect(within(table()).getByText('Northwind Registrar Ltd').closest('tr')).not.toHaveTextContent('Active');
  });

  it('narrows to the registrars accredited in the TLD named in the address', () => {
    renderAt('tld=club');
    expect(within(table()).getAllByRole('row')).toHaveLength(2);
    expect(screen.getByText('1 of 3')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'TLD: .club' })).toBeInTheDocument();
    // The figures are asked for that TLD, and the headers say whose they are.
    expect(askedFor.at(-1)).toBe('club');
    expect(within(table()).getByRole('columnheader', { name: 'Domains in .club' })).toBeInTheDocument();
    expect(within(table()).getByRole('columnheader', { name: '30d net adds in .club' })).toBeInTheDocument();
  });

  it('writes a facet choice to the address', async () => {
    renderAt('tld=shop');
    await userEvent.click(screen.getByRole('button', { name: 'Status: All' }));
    await userEvent.click(screen.getByRole('option', { name: /Read-only/ }));
    expect(replace).toHaveBeenCalledWith('/portfolio/registrars?tld=shop&status=readonly', { scroll: false });
  });

  it('keeps every letter typed in the search, and Reset clears the lot', async () => {
    renderAt('status=ok');
    const input = screen.getByRole('searchbox', { name: 'Search registrars' });
    await userEvent.type(input, 'lake');
    expect(input).toHaveValue('lake');
    expect(within(table()).getAllByRole('row')).toHaveLength(2);
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(replace).toHaveBeenLastCalledWith('/portfolio/registrars', { scroll: false });
    expect(input).toHaveValue('');
  });

  it('says so when nothing matches', () => {
    renderAt('q=zzz');
    expect(screen.getAllByText('No registrars match these filters').length).toBeGreaterThan(0);
  });

  it('marks the columns the backend cannot fill yet', () => {
    renderAt('');
    for (const name of ['Renewal rate', 'Standing', 'EPP credit', 'Last EPP']) {
      expect(screen.getAllByRole('button', { name: `${name}: not built yet` })).toHaveLength(3);
    }
  });

  it('keeps the list when the 30-day figures are refused, and says the list could not be read when it could not', () => {
    directory.analyticsError = 'use a token with the registry:platform:admin permission';
    const { unmount } = renderAt('');
    expect(screen.getByRole('note')).toHaveTextContent('registry:platform:admin');
    expect(table()).toBeInTheDocument();
    unmount();

    directory.isError = true;
    renderAt('');
    expect(screen.getByRole('alert')).toHaveTextContent('The registrar list could not be shown.');
  });
});
