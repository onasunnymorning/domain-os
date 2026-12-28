import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { ReactElement, ReactNode } from 'react';
import { render as rtlRender, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import HostsPage from '../page';
import * as hostHooks from '@/lib/hooks/useHosts';
import * as registrarHooks from '@/lib/hooks/useRegistrars';

vi.mock('@/lib/hooks/useHosts');
vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useListExport', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useListExport')>();
  return { ...actual, useExports: () => ({ data: { Data: [] }, isLoading: false, error: null }) };
});
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div data-testid="layout">{children}</div>,
}));

const mockReplace = vi.fn();
const mockPush = vi.fn();
let search = '';

// The Export button keeps its own state in the query client.
function render(ui: ReactElement) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return rtlRender(ui, {
    wrapper: ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: mockReplace, push: mockPush }),
  usePathname: () => '/hosts',
  useSearchParams: () => new URLSearchParams(search),
}));

const busy = { RoID: '1_HOST-APEX', Name: 'ns1.big.example', Addresses: ['192.0.2.1', '192.0.2.2', '2001:db8::1'], ClID: 'REG1', CrDate: '2026-01-01T00:00:00Z', Domains: 1000, DomainsCapped: true, Used: true };
const idle = { RoID: '2_HOST-APEX', Name: 'ns1.idle.example', Addresses: [], ClID: 'REG2', CrDate: '2026-02-01T00:00:00Z', Domains: 0, DomainsCapped: false, Used: false };

describe('HostsPage', () => {
  let lastParams: any;
  let lastCountParams: any;
  let lastName: string | undefined;

  beforeEach(() => {
    vi.clearAllMocks();
    search = '';
    lastParams = undefined;
    lastCountParams = undefined;
    lastName = undefined;
    vi.mocked(registrarHooks.isNotFound).mockImplementation((e: any) => e?.response?.status === 404);
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
      data: { Data: [{ ClID: 'REG1', Name: 'Example Registrar' }] },
      isLoading: false,
    } as any);
    vi.mocked(hostHooks.useHostCount).mockImplementation((params?: any) => {
      lastCountParams = params;
      return { data: { ObjectType: 'Host', Count: 2, Timestamp: '' } } as any;
    });
    vi.mocked(hostHooks.useHosts).mockImplementation((params?: any) => {
      lastParams = params;
      return { data: { Data: [busy, idle], Meta: {} }, isLoading: false, error: null, refetch: vi.fn() } as any;
    });
    vi.mocked(hostHooks.useHostName).mockImplementation((name: string) => {
      lastName = name;
      return { data: { Name: name, Hosts: 40, Domains: 1250000, CountedAt: '2026-06-01T07:00:00Z' }, isLoading: false, error: null } as any;
    });
  });

  it('lists hosts with whose they are and how much uses them', () => {
    render(<HostsPage />);
    expect(screen.getByRole('link', { name: 'ns1.big.example' })).toHaveAttribute('href', '/hosts/1_HOST-APEX');
    expect(screen.getByRole('link', { name: 'REG1' })).toHaveAttribute('href', '/registrars/REG1');
    expect(screen.getByText('1,000+')).toBeInTheDocument();
    expect(screen.getByText('In use')).toBeInTheDocument();
    expect(screen.getByText('Unused')).toBeInTheDocument();
    // Two addresses are shown and the rest counted.
    expect(screen.getByRole('button', { name: '192.0.2.2' })).toBeInTheDocument();
    expect(screen.getByText('+1')).toBeInTheDocument();
    expect(lastParams).toEqual({ pagesize: 50, cursor: undefined, sort_order: 'desc' });
    expect(lastCountParams).toEqual({});
    expect(screen.getByRole('link', { name: 'Names' })).toHaveAttribute('href', '/hosts/names');
  });

  it('reads its filters from the address and asks the list and the count the same', () => {
    search = 'q=cloud&clid=REG9&usage=unused&age=30';
    render(<HostsPage />);
    expect(lastParams).toMatchObject({ q: 'cloud', clid_equals: 'REG9', usage: 'unused', sort_order: 'desc' });
    expect(lastParams.created_before).toMatch(/T00:00:00Z$/);
    expect(lastCountParams).toEqual({ q: 'cloud', clid_equals: 'REG9', usage: 'unused', created_before: lastParams.created_before });
  });

  it('narrows to an address when one is clicked', async () => {
    render(<HostsPage />);
    fireEvent.click(screen.getByRole('button', { name: '192.0.2.1' }));
    await waitFor(() => expect(lastParams).toMatchObject({ address: '192.0.2.1' }));
    expect(lastParams.q).toBeUndefined();
    expect(mockPush).not.toHaveBeenCalled();
  });

  it('says what is known of a name over the list of its hosts', () => {
    search = 'name=ns1.big.example&sort=oldest';
    render(<HostsPage />);
    expect(lastParams).toMatchObject({ name_equals: 'ns1.big.example', sort_order: 'asc' });
    expect(lastName).toBe('ns1.big.example');
    const note = screen.getByRole('note');
    expect(note).toHaveTextContent('held by 40 registrars');
    expect(screen.getByRole('link', { name: '1,250,000 domains' })).toHaveAttribute('href', '/domains?ns=ns1.big.example');
  });

  it('says so when a name has not been counted', () => {
    search = 'name=new.example';
    vi.mocked(hostHooks.useHostName).mockReturnValue({ data: undefined, isLoading: false, error: { response: { status: 404 } } } as any);
    render(<HostsPage />);
    expect(screen.getByRole('note')).toHaveTextContent('No figures are kept for new.example yet');
  });

  it('labels an estimated count', () => {
    vi.mocked(hostHooks.useHostCount).mockReturnValue({ data: { ObjectType: 'Host', Count: 2400000, Estimated: true, Capped: true, Timestamp: '' } } as any);
    render(<HostsPage />);
    expect(screen.getByText(/of about 2,400,000/)).toBeInTheDocument();
  });

  it('shows why the list could not be read', () => {
    vi.mocked(hostHooks.useHosts).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: { message: 'Request failed', response: { data: { error: 'the host search took too long' } } },
      refetch: vi.fn(),
    } as any);
    render(<HostsPage />);
    expect(screen.getByText(/the host search took too long/)).toBeInTheDocument();
  });

  it('pages forward and back by cursor', async () => {
    const page = Array.from({ length: 50 }, (_, i) => ({ ...idle, RoID: `${i}_HOST-APEX`, Name: `ns${i}.idle.example` }));
    vi.mocked(hostHooks.useHosts).mockImplementation((params?: any) => {
      lastParams = params;
      return { data: { Data: page, Meta: { PageCursor: 'next-1' } }, isLoading: false, error: null, refetch: vi.fn() } as any;
    });
    render(<HostsPage />);
    fireEvent.click(screen.getByRole('button', { name: /next/i }));
    await waitFor(() => expect(lastParams.cursor).toBe('next-1'));
    fireEvent.click(screen.getByRole('button', { name: /previous/i }));
    await waitFor(() => expect(lastParams.cursor).toBeUndefined());
  });
});
