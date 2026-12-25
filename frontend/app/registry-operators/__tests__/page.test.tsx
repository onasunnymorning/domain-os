import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import RegistryOperatorsPage from '../page';
import * as tldHooks from '@/lib/hooks/useTLDs';
import * as operatorHooks from '@/lib/hooks/useRegistryOperators';

vi.mock('@/lib/hooks/useTLDs');
vi.mock('@/lib/hooks/useRegistryOperators');
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));
vi.mock('@/components/registry-operators/ROCreateDialog', () => ({
  ROCreateDialog: ({ open }: { open: boolean }) => (open ? <div role="dialog">create operator</div> : null),
}));

const mockPush = vi.fn();
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: mockPush }) }));

const OPERATORS = [
  { RyID: 'ry-a', Name: 'Alpha Registry', Email: 'a@alpha.test' },
  { RyID: 'ry-b', Name: 'Beta Registry', Email: 'b@beta.test' },
  { RyID: 'ry-c', Name: 'Empty Registry', Email: '' },
];
const TLDS = [
  { Name: 'one', RyID: 'ry-a', DomainCount: 10 },
  { Name: 'two', RyID: 'ry-b', DomainCount: 500 },
  { Name: 'three', RyID: 'ry-b', DomainCount: 2000 },
];

describe('RegistryOperatorsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(operatorHooks.useAllRegistryOperators).mockReturnValue({
      data: { operators: OPERATORS, complete: true },
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    } as any);
    vi.mocked(tldHooks.useAllTLDs).mockReturnValue({ data: { tlds: TLDS, complete: true }, isLoading: false, error: null } as any);
  });

  it('lists operators by the domains under their TLDs, largest first', () => {
    render(<RegistryOperatorsPage />);

    const rows = screen.getAllByRole('row').slice(1);
    expect(rows[0]).toHaveTextContent('Beta Registry');
    expect(rows[0]).toHaveTextContent('2,500');
    expect(rows[1]).toHaveTextContent('Alpha Registry');
    expect(rows[2]).toHaveTextContent('Empty Registry');
    // An operator's TLDs, largest first, each a link to it.
    const links = Array.from(rows[0].querySelectorAll('a[href^="/tlds/"]')).map((a) => a.textContent);
    expect(links).toEqual(['.three', '.two']);
    expect(screen.getByText('3 operators')).toBeInTheDocument();
  });

  it('searches by name, ID and TLD', () => {
    render(<RegistryOperatorsPage />);
    const search = screen.getByRole('searchbox', { name: 'Search operators' });

    fireEvent.change(search, { target: { value: 'alpha' } });
    expect(screen.getAllByRole('row')).toHaveLength(2);

    fireEvent.change(search, { target: { value: '.three' } });
    expect(screen.getAllByRole('row')[1]).toHaveTextContent('Beta Registry');

    fireEvent.change(search, { target: { value: 'nothing-like-this' } });
    expect(screen.getByRole('status')).toHaveTextContent('No registry operators match this search');
  });

  it('opens an operator from its row and the create dialog from the bar', () => {
    render(<RegistryOperatorsPage />);

    fireEvent.click(screen.getAllByRole('row')[1]);
    expect(mockPush).toHaveBeenCalledWith('/registry-operators/ry-b');

    fireEvent.click(screen.getByRole('button', { name: 'Create operator' }));
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('shows no figures, and says why, when the TLDs could not be read', () => {
    vi.mocked(tldHooks.useAllTLDs).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('tlds forbidden'),
      refetch: vi.fn(),
    } as any);
    render(<RegistryOperatorsPage />);

    expect(screen.getByRole('alert')).toHaveTextContent('The domains and TLDs of each operator could not be shown.');
    const row = screen.getAllByRole('row')[1];
    expect(row).toHaveTextContent('Alpha Registry');
    expect(row).not.toHaveTextContent('0');
  });

  it('says why when the list could not be read', () => {
    vi.mocked(operatorHooks.useAllRegistryOperators).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('forbidden'),
      refetch: vi.fn(),
    } as any);
    render(<RegistryOperatorsPage />);

    expect(screen.getByRole('alert')).toHaveTextContent('The registry operators could not be shown.');
  });
});
