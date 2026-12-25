import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import TLDsPage from '../page';
import * as tldHooks from '@/lib/hooks/useTLDs';
import * as operatorHooks from '@/lib/hooks/useRegistryOperators';

vi.mock('@/lib/hooks/useTLDs');
vi.mock('@/lib/hooks/useRegistryOperators');
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));
vi.mock('@/components/shared/WorkflowShortcuts', () => ({ WorkflowShortcuts: () => null }));
vi.mock('@/components/tlds/TLDCreateDialog', () => ({
  TLDCreateDialog: ({ open }: { open: boolean }) => (open ? <div role="dialog">create TLD</div> : null),
}));
vi.mock('@/components/tlds/TLDActivePhases', () => ({ TLDActivePhases: () => null }));

const mockPush = vi.fn();
let search = '';
vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: mockPush }),
  useSearchParams: () => new URLSearchParams(search),
}));

const TLDS = [
  { Name: 'small', UName: 'small', Type: 'generic', RyID: 'ry-a', DomainCount: 5, RegistrarCount: 1, EnableDNS: false, AllowEscrowImport: false },
  { Name: 'big', UName: 'big', Type: 'country-code', RyID: 'ry-b', DomainCount: 12000, RegistrarCount: 7, EnableDNS: true, AllowEscrowImport: true },
];

describe('TLDsPage', () => {
  let lastParams: any;

  beforeEach(() => {
    vi.clearAllMocks();
    search = '';
    lastParams = undefined;
    vi.mocked(operatorHooks.useRegistryOperators).mockReturnValue({
      data: { Data: [{ RyID: 'ry-a', Name: 'Alpha Registry' }, { RyID: 'ry-b', Name: 'Beta Registry' }, { RyID: 'ry-c', Name: 'No TLDs' }] },
    } as any);
    vi.mocked(tldHooks.useTLDs).mockImplementation((params?: any) => {
      // The list is the read that does not ask for every TLD.
      if (params?.pagesize !== 1000) lastParams = params;
      return { data: { Data: TLDS }, isLoading: false, error: null, refetch: vi.fn() } as any;
    });
  });

  it('lists the TLDs, largest first, with their figures', () => {
    render(<TLDsPage />);

    const rows = screen.getAllByRole('row').slice(1);
    expect(rows[0]).toHaveTextContent('.big');
    expect(rows[0]).toHaveTextContent('12,000');
    expect(rows[0]).toHaveTextContent('ccTLD');
    expect(rows[0]).toHaveTextContent('Enabled');
    expect(rows[1]).toHaveTextContent('.small');
    expect(screen.getByRole('link', { name: '.big' })).toHaveAttribute('href', '/tlds/big');
    expect(screen.getByRole('link', { name: 'ry-b' })).toHaveAttribute('href', '/registry-operators/ry-b');
    expect(screen.getByText('2 TLDs')).toBeInTheDocument();
  });

  it('filters by name, type and operator', async () => {
    render(<TLDsPage />);

    fireEvent.change(screen.getByRole('searchbox', { name: 'Search TLDs' }), { target: { value: 'bi' } });
    fireEvent.click(screen.getByRole('button', { name: 'Type: All' }));
    fireEvent.click(screen.getByRole('option', { name: 'Country code (ccTLD)' }));
    fireEvent.click(screen.getByRole('button', { name: 'Operator: All' }));
    // Only an operator that has TLDs is offered.
    expect(screen.queryByRole('option', { name: /No TLDs/ })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('option', { name: /Beta Registry/ }));

    await waitFor(() => {
      expect(lastParams).toEqual({ name_like: 'bi', type_equals: 'country-code', ryid_equals: 'ry-b' });
    });

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => {
      expect(lastParams).toEqual({ name_like: undefined, type_equals: undefined, ryid_equals: undefined });
    });
  });

  it('opens on the operator the address names', () => {
    search = 'ryid_equals=ry-a';
    render(<TLDsPage />);

    expect(lastParams?.ryid_equals).toBe('ry-a');
    expect(screen.getByRole('button', { name: 'Operator: Alpha Registry' })).toBeInTheDocument();
  });

  it('opens a TLD from its row and the create dialog from the bar', () => {
    render(<TLDsPage />);

    fireEvent.click(screen.getAllByRole('row')[1]);
    expect(mockPush).toHaveBeenCalledWith('/tlds/big');

    fireEvent.click(screen.getByRole('button', { name: 'Create TLD' }));
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('says why when the list could not be read', () => {
    vi.mocked(tldHooks.useTLDs).mockReturnValue({ data: undefined, isLoading: false, error: new Error('forbidden'), refetch: vi.fn() } as any);
    render(<TLDsPage />);

    expect(screen.getByRole('alert')).toHaveTextContent('The TLD list could not be shown.');
  });
});
