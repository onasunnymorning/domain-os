import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import DomainsPage from '../page';
import * as domainHooks from '@/lib/hooks/useDomains';
import * as registrarHooks from '@/lib/hooks/useRegistrars';
import * as tldHooks from '@/lib/hooks/useTLDs';

vi.mock('@/lib/hooks/useDomains');
vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useTLDs');
vi.mock('@/lib/hooks/useEPP', () => ({ useRegistrarFamilies: () => ({ data: [{ name: 'acme', display_name: 'Acme Group' }] }) }));
vi.mock('@/lib/hooks/useListExport', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useListExport')>();
  return { ...actual, useExports: () => ({ data: { Data: [] }, isLoading: false, error: null }) };
});

// Mock the DashboardLayout to avoid layout complexity in tests
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div data-testid="layout">{children}</div>,
}));

// Router and navigation mocks
const mockReplace = vi.fn();
const mockPush = vi.fn();
const mockBack = vi.fn();
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: mockReplace, push: mockPush, back: mockBack }),
  usePathname: () => '/domains',
  useSearchParams: () => new URLSearchParams(''),
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

describe('DomainsPage', () => {
  let lastParams: any;

  beforeEach(() => {
    vi.clearAllMocks();
    // "Exact match" is remembered for the tab; each test starts without it.
    sessionStorage.clear();
    mockReplace.mockReset();
    mockPush.mockReset();
    mockBack.mockReset();
    lastParams = undefined;

    // Default registrars and TLDs for dropdowns
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
      data: { Data: [{ ClID: 'REG1', Name: 'Example Registrar', GurID: 1, Status: 'ok', Autorenew: true }] },
      isLoading: false,
    } as any);

    vi.mocked(tldHooks.useTLDs).mockReturnValue({
      data: { Data: [{ Name: 'example', UName: 'EXAMPLE' }] },
      isLoading: false,
    } as any);

    // Default domains list/count
    vi.mocked(domainHooks.useDomainCount).mockReturnValue({
      data: { ObjectType: 'Domain', Count: 1, Timestamp: '2024-01-01T00:00:00Z' },
    } as any);

    vi.mocked(domainHooks.useDomains).mockImplementation((params?: any) => {
      lastParams = params;
      return {
        data: {
          Data: [
            { Name: 'example.test', TLDName: 'test', ClID: 'REG1', ExpiryDate: '2025-01-01T00:00:00Z' },
          ],
          Meta: { PageCursor: undefined },
        },
        isLoading: false,
        error: null,
      } as any;
    });
  });

  it('renders domain rows', () => {
    render(<DomainsPage />, { wrapper: createWrapper() });
    expect(screen.getByText('example.test')).toBeInTheDocument();
    expect(screen.getByText('REG1')).toBeInTheDocument();
  });

  it('uses name_like for fuzzy search by default', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    const input = screen.getByRole('searchbox', { name: 'Search domains' });
    fireEvent.change(input, { target: { value: 'foo' } });

    await waitFor(() => {
      expect(lastParams?.name_like).toBe('foo');
      expect(lastParams?.name_equals).toBeUndefined();
    });
  });

  it('switches to name_equals when Exact match is checked', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    const input = screen.getByRole('searchbox', { name: 'Search domains' });
    fireEvent.change(input, { target: { value: 'bar.example' } });
    fireEvent.click(screen.getByRole('button', { name: 'Filter' }));
    fireEvent.click(screen.getByRole('button', { name: 'Exact match' }));

    await waitFor(() => {
      expect(lastParams?.name_equals).toBe('bar.example');
      expect(lastParams?.name_like).toBeUndefined();
    });
  });

  it('applies clid_equals filter when selecting a registrar', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    fireEvent.click(screen.getByRole('button', { name: 'Registrar: All' }));
    fireEvent.click(screen.getByRole('option', { name: /Example Registrar/ }));

    await waitFor(() => {
      expect(lastParams?.clid_equals).toBe('REG1');
    });
  });

  it('applies tld_equals filter when selecting a TLD', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    fireEvent.click(screen.getByRole('button', { name: 'TLD: All' }));
    fireEvent.click(screen.getByRole('option', { name: '.example' }));

    await waitFor(() => {
      expect(lastParams?.tld_equals).toBe('example');
    });
  });

  it('narrows a long selector as its search field is typed in', () => {
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
      data: { Data: [{ ClID: 'REG1', Name: 'Example Registrar' }, { ClID: 'OTHER', Name: 'Other Co' }] },
      isLoading: false,
    } as any);
    render(<DomainsPage />, { wrapper: createWrapper() });

    fireEvent.click(screen.getByRole('button', { name: 'Registrar: All' }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search Registrar' }), { target: { value: 'other' } });

    expect(screen.getByRole('option', { name: /Other Co/ })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: /Example Registrar/ })).not.toBeInTheDocument();
  });

  /** Picks a filter in the "Filter" menu; a typed one is left open. */
  const addFilter = (name: string) => {
    fireEvent.click(screen.getByRole('button', { name: 'Filter' }));
    fireEvent.click(screen.getByRole('button', { name }));
  };
  /** Types into the open editor and closes it with Enter. */
  const type = (label: string, value: string) => {
    const input = screen.getByLabelText(label);
    fireEvent.change(input, { target: { value } });
    fireEvent.keyDown(input, { key: 'Enter' });
  };

  it('keeps the less used filters behind Filter, sends them and shows each as a chip', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    expect(screen.queryByRole('group', { name: 'Filters in use' })).not.toBeInTheDocument();
    addFilter('Created');
    type('Created from', '2025-01-02');
    addFilter('RoID range');
    type('RoID below', '900');

    await waitFor(() => {
      expect(lastParams?.created_after).toBe('2025-01-02T00:00:00Z');
      expect(lastParams?.roid_less_than).toBe('900');
    });
    const inUse = screen.getByRole('group', { name: 'Filters in use' });
    expect(inUse).toHaveTextContent('Created from 2025-01-02');
    expect(inUse).toHaveTextContent('RoID below 900');

    addFilter('Contact');
    type('Contact', 'c-1');
    addFilter('Nameserver');
    type('Nameserver', 'ns1.example.net');
    addFilter('IDN only');
    addFilter('DNSSEC');
    fireEvent.click(screen.getByRole('option', { name: 'Signed' }));
    await waitFor(() => {
      expect(lastParams?.contact_id).toBe('c-1');
      expect(lastParams?.nameserver).toBe('ns1.example.net');
      expect(lastParams?.idn).toBe('true');
      expect(lastParams?.dnssec).toBe('signed');
    });

    // No nameservers and a nameserver cannot both be asked for.
    addFilter('No nameservers');
    await waitFor(() => {
      expect(lastParams?.no_nameservers).toBe('true');
      expect(lastParams?.nameserver).toBeUndefined();
    });
    expect(inUse).not.toHaveTextContent('Nameserver ns1.example.net');
    expect(inUse).toHaveTextContent('No nameservers');
  });

  it('changes a filter from its chip and removes it by its cross', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    addFilter('Contact');
    type('Contact', 'c-1');
    await waitFor(() => expect(lastParams?.contact_id).toBe('c-1'));

    fireEvent.click(screen.getByRole('button', { name: 'Change filter: Contact c-1' }));
    type('Contact', 'c-2');
    await waitFor(() => expect(lastParams?.contact_id).toBe('c-2'));

    fireEvent.click(screen.getByRole('button', { name: 'Remove filter: Contact c-2' }));
    await waitFor(() => expect(lastParams?.contact_id).toBeUndefined());
    expect(screen.queryByRole('group', { name: 'Filters in use' })).not.toBeInTheDocument();
  });

  it('offers to pin the view once it differs from the whole list', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    expect(screen.queryByRole('button', { name: 'Pin view' })).not.toBeInTheDocument();
    addFilter('IDN only');
    expect(await screen.findByRole('button', { name: 'Pin view' })).toBeInTheDocument();
  });

  it('filters by status and lifecycle, sorts, and counts what the filters match', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    fireEvent.click(screen.getByRole('button', { name: 'Status: All' }));
    fireEvent.click(screen.getByRole('option', { name: 'Client hold' }));
    addFilter('Lifecycle');
    fireEvent.click(screen.getByRole('option', { name: /Redemption/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Sort: RoID' }));
    fireEvent.click(screen.getByRole('option', { name: 'Expiring soonest' }));

    await waitFor(() => {
      expect(lastParams?.status).toBe('clientHold');
      expect(lastParams?.lifecycle).toBe('redemption');
      expect(lastParams?.sort_by).toBe('expiry');
      expect(lastParams?.sort_order).toBe('asc');
    });
    // The count is asked with the same filters, and without the order.
    await waitFor(() => {
      const counted = vi.mocked(domainHooks.useDomainCount).mock.calls.at(-1)?.[0];
      expect(counted).toEqual({ status: 'clientHold', lifecycle: 'redemption' });
    });

    // Reset clears the filters and keeps the order.
    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => {
      expect(lastParams?.status).toBeUndefined();
      expect(lastParams?.sort_by).toBe('expiry');
    });
  });

  it('never sends a cursor with an order that did not issue it', async () => {
    const asked: any[] = [];
    vi.mocked(domainHooks.useDomains).mockImplementation((params?: any) => {
      asked.push(params);
      lastParams = params;
      return {
        data: {
          Data: Array.from({ length: 50 }, (_, i) => ({ Name: `d${i}.test`, TLDName: 'test', ClID: 'REG1', ExpiryDate: '2025-01-01T00:00:00Z' })),
          Meta: { PageCursor: 'cursor-of-roid-order' },
        },
        isLoading: false,
        error: null,
      } as any;
    });
    render(<DomainsPage />, { wrapper: createWrapper() });

    fireEvent.click(screen.getByRole('button', { name: 'Next' }));
    await waitFor(() => expect(lastParams?.cursor).toBe('cursor-of-roid-order'));

    fireEvent.click(screen.getByRole('button', { name: 'Sort: RoID' }));
    fireEvent.click(screen.getByRole('option', { name: 'Name A–Z' }));
    await waitFor(() => expect(lastParams?.sort_by).toBe('name'));

    expect(asked.filter((p) => p.sort_by === 'name' && p.cursor)).toEqual([]);
    expect(lastParams?.cursor).toBeUndefined();
  });

  it('says when a count stopped at its cap', () => {
    vi.mocked(domainHooks.useDomainCount).mockReturnValue({
      data: { ObjectType: 'Domain', Count: 100000, Capped: true, Timestamp: '2024-01-01T00:00:00Z' },
    } as any);
    render(<DomainsPage />, { wrapper: createWrapper() });
    expect(screen.getByText(/of 100,000\+/)).toBeInTheDocument();
  });

  it('shows statuses and only the grace periods still running', () => {
    vi.mocked(domainHooks.useDomains).mockReturnValue({
      data: {
        Data: [
          {
            Name: 'held.test',
            TLDName: 'test',
            ClID: 'REG1',
            Status: { ServerHold: true, OK: false },
            RGPStatus: { addPeriodEnd: '2999-01-01T00:00:00Z', renewPeriodEnd: '2001-01-01T00:00:00Z' },
          },
        ],
        Meta: {},
      },
      isLoading: false,
      error: null,
    } as any);
    render(<DomainsPage />, { wrapper: createWrapper() });

    expect(screen.getByText('Server Hold')).toBeInTheDocument();
    expect(screen.queryByText('OK')).not.toBeInTheDocument();
    expect(screen.getByText('Add GP')).toBeInTheDocument();
    expect(screen.queryByText('Renew GP')).not.toBeInTheDocument();
  });

  it('pages forward and back, and offers no Next on a short page', async () => {
    const full = Array.from({ length: 50 }, (_, i) => ({ Name: `d${i}.test`, TLDName: 'test', ClID: 'REG1' }));
    vi.mocked(domainHooks.useDomains).mockImplementation((params?: any) => {
      lastParams = params;
      return {
        data: params?.cursor
          ? { Data: [{ Name: 'last.test', TLDName: 'test', ClID: 'REG1' }], Meta: { PageCursor: 'c2' } }
          : { Data: full, Meta: { PageCursor: 'c1' } },
        isLoading: false,
        error: null,
      } as any;
    });
    render(<DomainsPage />, { wrapper: createWrapper() });

    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Next' }));

    await waitFor(() => expect(lastParams?.cursor).toBe('c1'));
    expect(screen.getByText('last.test')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();

    fireEvent.click(screen.getByRole('button', { name: 'Previous' }));
    await waitFor(() => expect(lastParams?.cursor).toBeUndefined());
  });

  it('says why when the list could not be read', () => {
    vi.mocked(domainHooks.useDomains).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('forbidden'),
      refetch: vi.fn(),
    } as any);
    render(<DomainsPage />, { wrapper: createWrapper() });

    expect(screen.getByRole('alert')).toHaveTextContent('The domain list could not be shown.');
    expect(screen.getByRole('alert')).toHaveTextContent('forbidden');
  });

  it('syncs filters to the URL via router.replace', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    const input = screen.getByRole('searchbox', { name: 'Search domains' });
    fireEvent.change(input, { target: { value: 'syncme' } });

    // Toggling exact match triggers an immediate URL update
    fireEvent.click(screen.getByRole('button', { name: 'Filter' }));
    fireEvent.click(screen.getByRole('button', { name: 'Exact match' }));

    // Eventually, one of the replace calls should include the exact flag
    await waitFor(() => {
      const anyWithExact = mockReplace.mock.calls.some(([url]) => String(url).includes('exact=1'));
      expect(anyWithExact).toBe(true);
    });

    // Eventually, one of the replace calls should include the debounced query string
    await waitFor(() => {
      const anyWithQuery = mockReplace.mock.calls.some(([url]) => String(url).includes('q=syncme'));
      expect(anyWithQuery).toBe(true);
    });
  });

  it('Reset filters clears all filters and URL query', async () => {
    render(<DomainsPage />, { wrapper: createWrapper() });

    // set something first
    const input = screen.getByRole('searchbox', { name: 'Search domains' });
    fireEvent.change(input, { target: { value: 'clearme' } });

    // click Reset
    const resetBtn = screen.getByRole('button', { name: 'Reset' });
    fireEvent.click(resetBtn);

    await waitFor(() => {
      const lastUrl = mockReplace.mock.calls.at(-1)?.[0] as string;
      expect(lastUrl).toBe('/domains');
    });
  });

  it('row click navigates to domain details, registrar badge opens registrar', async () => {
    const { container } = render(<DomainsPage />, { wrapper: createWrapper() });

    // Click the table row (not the link) to trigger row navigation
    const regCell = screen.getByText('REG1');
    const row = regCell.closest('tr')!;
    fireEvent.click(row);

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalled();
      const target = mockPush.mock.calls[0]?.[0];
      expect(String(target)).toContain('/domains/');
    });

    // registrar badge link href should point to registrar detail
    const regLink = container.querySelector('a[href^="/registrars/"]') as HTMLAnchorElement;
    expect(regLink).toBeTruthy();
    expect(regLink.getAttribute('href')).toBe('/registrars/REG1');
  });

  it('asks the API for an export of the domains the filters match', async () => {
    const exportsApi = await import('@/lib/api/exports');
    const request = vi.spyOn(exportsApi, 'requestExport').mockResolvedValue({ file: new Blob(['Domain Name\n']) });
    const save = vi.spyOn(exportsApi, 'saveFile').mockImplementation(() => {});

    render(<DomainsPage />, { wrapper: createWrapper() });
    fireEvent.click(screen.getByRole('button', { name: 'Filter' }));
    fireEvent.click(screen.getByRole('button', { name: 'Exact match' }));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'alpha.example' } });
    await waitFor(() => expect(lastParams?.name_equals).toBe('alpha.example'));
    fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));

    await waitFor(() => expect(save).toHaveBeenCalled());
    // The list's own parameters, and no page size: the API pages it.
    expect(request).toHaveBeenCalledWith('domains', { name_equals: 'alpha.example' });
    expect(save.mock.calls[0][0]).toMatch(/^domains-.*\.csv$/);
  });
});
