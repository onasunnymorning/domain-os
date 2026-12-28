import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { ReactElement, ReactNode } from 'react';
import { render as rtlRender, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import ContactsPage from '../page';
import * as contactHooks from '@/lib/hooks/useContacts';
import * as registrarHooks from '@/lib/hooks/useRegistrars';

vi.mock('@/lib/hooks/useContacts');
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
  usePathname: () => '/contacts',
  useSearchParams: () => new URLSearchParams(search),
}));

const anna = { ID: 'cs-anna', RoID: '1_CONT-APEX', Name: 'Anna Müller', Org: 'Müller GmbH', Email: 'anna@example.com', CC: 'DE', ClID: 'REG1', CrDate: '2026-01-01T00:00:00Z', Used: true };
const fred = { ID: 'cs-fred', RoID: '2_CONT-APEX', Name: 'Fred', Org: '', Email: 'fred@example.net', CC: 'MX', ClID: 'REG2', CrDate: '2026-02-01T00:00:00Z', Used: false };

describe('ContactsPage', () => {
  let lastParams: any;
  let lastCountParams: any;

  beforeEach(() => {
    vi.clearAllMocks();
    search = '';
    lastParams = undefined;
    lastCountParams = undefined;
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
      data: { Data: [{ ClID: 'REG1', Name: 'Example Registrar' }] },
      isLoading: false,
    } as any);
    vi.mocked(contactHooks.useContactCount).mockImplementation((params?: any) => {
      lastCountParams = params;
      return { data: { ObjectType: 'Contact', Count: 2, Timestamp: '' } } as any;
    });
    vi.mocked(contactHooks.useContacts).mockImplementation((params?: any) => {
      lastParams = params;
      return { data: { Data: [anna, fred], Meta: {} }, isLoading: false, error: null, refetch: vi.fn() } as any;
    });
  });

  it('lists contacts with whose they are and whether they are used', () => {
    render(<ContactsPage />);
    expect(screen.getByRole('link', { name: 'cs-anna' })).toHaveAttribute('href', '/contacts/cs-anna');
    expect(screen.getByText('Anna Müller')).toBeInTheDocument();
    expect(screen.getByText('Müller GmbH')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'REG1' })).toHaveAttribute('href', '/registrars/REG1');
    expect(screen.getByText('In use')).toBeInTheDocument();
    expect(screen.getByText('Unused')).toBeInTheDocument();
    expect(lastParams).toEqual({ pagesize: 50, cursor: undefined, sort_order: 'desc' });
    expect(lastCountParams).toEqual({});
  });

  it('reads its filters from the address and asks the list and the count the same', () => {
    search = 'q=stone&clid=REG9&usage=unused&age=30';
    render(<ContactsPage />);
    expect(lastParams).toMatchObject({ q: 'stone', clid_equals: 'REG9', usage: 'unused', sort_order: 'desc' });
    expect(lastParams.created_before).toMatch(/T00:00:00Z$/);
    expect(lastCountParams).toEqual({ q: 'stone', clid_equals: 'REG9', usage: 'unused', created_before: lastParams.created_before });
  });

  it('says that today’s contacts are left out of the unused ones', () => {
    search = 'usage=unused';
    render(<ContactsPage />);
    expect(screen.getByText(/Contacts created today are left out/)).toBeInTheDocument();
  });

  it('does not ask for a search too short to be answered, and says so', async () => {
    search = 'q=ab';
    render(<ContactsPage />);
    expect(lastParams.q).toBeUndefined();
    expect(screen.getByRole('status')).toHaveTextContent('Type at least 3 characters');
  });

  it('narrows to a country when one is picked from a row, and clears it', async () => {
    render(<ContactsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'MX' }));
    await waitFor(() => expect(lastParams.country_equals).toBe('MX'));
    await waitFor(() => expect(mockReplace).toHaveBeenLastCalledWith('/contacts?country=MX', { scroll: false }));
    // The selector shows the country in force, and "All" clears it.
    fireEvent.click(screen.getByRole('button', { name: /Country/ }));
    fireEvent.click(await screen.findByRole('option', { name: /^All/ }));
    await waitFor(() => expect(lastParams.country_equals).toBeUndefined());
  });

  it('exports the contacts the filters match, in the order shown', async () => {
    search = 'usage=unused&age=90&country=MX';
    const exportsApi = await import('@/lib/api/exports');
    const request = vi.spyOn(exportsApi, 'requestExport').mockResolvedValue({ file: new Blob(['Contact ID\n']) });
    vi.spyOn(exportsApi, 'saveFile').mockImplementation(() => {});
    render(<ContactsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));
    await waitFor(() => expect(request).toHaveBeenCalled());
    const [list, params] = request.mock.calls[0];
    expect(list).toBe('contacts');
    expect(params).toMatchObject({ usage: 'unused', country_equals: 'MX', sort_order: 'desc' });
    expect(String(params.created_before)).toMatch(/T00:00:00Z$/);
  });

  it('narrows to a country chosen by name', async () => {
    render(<ContactsPage />);
    fireEvent.click(screen.getByRole('button', { name: /Country/ }));
    fireEvent.click(await screen.findByRole('option', { name: /Germany/ }));
    await waitFor(() => expect(lastParams.country_equals).toBe('DE'));
  });

  it('shows an estimated count as about, and a cut-off one as more than', () => {
    vi.mocked(contactHooks.useContactCount).mockReturnValue({ data: { Count: 2400000, Estimated: true } } as any);
    const { unmount } = render(<ContactsPage />);
    expect(screen.getByTitle('about 2,400,000 contacts')).toBeInTheDocument();
    unmount();
    vi.mocked(contactHooks.useContactCount).mockReturnValue({ data: { Count: 100000, Capped: true } } as any);
    render(<ContactsPage />);
    expect(screen.getByTitle('more than 100,000 contacts')).toBeInTheDocument();
  });

  it('shows the list without a count', () => {
    vi.mocked(contactHooks.useContactCount).mockReturnValue({ data: undefined, error: new Error('timeout') } as any);
    render(<ContactsPage />);
    expect(screen.getByRole('link', { name: 'cs-fred' })).toBeInTheDocument();
  });

  it('pages forward with the cursor the API gave', async () => {
    const full = Array.from({ length: 50 }, (_, i) => ({ ...fred, ID: `c-${i}` }));
    vi.mocked(contactHooks.useContacts).mockImplementation((params?: any) => {
      lastParams = params;
      return { data: { Data: full, Meta: { PageCursor: 'next-1' } }, isLoading: false, error: null, refetch: vi.fn() } as any;
    });
    render(<ContactsPage />);
    fireEvent.click(screen.getByRole('button', { name: /Next/ }));
    await waitFor(() => expect(lastParams.cursor).toBe('next-1'));
  });

  it('says in the API’s words why the list could not be read', () => {
    vi.mocked(contactHooks.useContacts).mockReturnValue({
      data: undefined,
      isLoading: false,
      error: { message: 'Request failed with status code 503', response: { data: { error: 'the contact search took too long and was stopped; narrow the filters' } } },
      refetch: vi.fn(),
    } as any);
    render(<ContactsPage />);
    expect(screen.getByText(/narrow the filters/)).toBeInTheDocument();
  });
});
