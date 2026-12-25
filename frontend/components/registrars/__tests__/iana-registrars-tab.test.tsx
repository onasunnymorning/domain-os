import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent, within } from '@testing-library/react';
import { IANARegistrarsTab } from '../iana-registrars-tab';
import * as registrarHooks from '@/lib/hooks/useRegistrars';
import * as referenceHooks from '@/lib/hooks/useReference';
import { toast } from 'sonner';
import { IANARegistrarStatus, type IANARegistrar } from '@/lib/types/registrar';

vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useReference', () => ({ useReferenceStatus: vi.fn(() => ({ data: undefined })) }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() } }));

const registrar = (GurID: number, Name: string, extra: Partial<IANARegistrar> = {}): IANARegistrar => ({
  GurID,
  Name,
  Status: IANARegistrarStatus.Accredited,
  RdapURL: `https://rdap.example/${GurID}`,
  CreatedAt: '2024-01-01T00:00:00Z',
  ...extra,
});

describe('IANARegistrarsTab', () => {
  const mutateAsync = vi.fn();
  const refetch = vi.fn();

  /** What the list answers, and what the hooks around it do. */
  const list = (data: unknown, extra: object = {}) =>
    vi.mocked(registrarHooks.useIANARegistrars).mockReturnValue({ data, isLoading: false, error: null, refetch, ...extra } as any);
  const lastListParams = () => vi.mocked(registrarHooks.useIANARegistrars).mock.lastCall?.[0];
  const row = (name: string) => screen.getByText(name).closest('tr') as HTMLElement;

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(referenceHooks.useReferenceStatus).mockReturnValue({ data: undefined } as any);
    vi.mocked(registrarHooks.useIANARegistrar).mockReturnValue({ data: undefined, isLoading: false } as any);
    vi.mocked(registrarHooks.useIANARegistrarCount).mockReturnValue({ data: { Count: 4500 } } as any);
    vi.mocked(registrarHooks.useSyncIANARegistrars).mockReturnValue({ mutateAsync, isPending: false } as any);
  });

  it('lists each registrar with its IANA ID, status and RDAP address', () => {
    list({
      Data: [
        registrar(1, 'Example Registrar'),
        registrar(2, 'Gone Registrar', { Status: IANARegistrarStatus.Terminated, RdapURL: '' }),
      ],
    });
    render(<IANARegistrarsTab />);

    expect(screen.getByRole('table', { name: 'IANA directory' })).toBeInTheDocument();
    expect(within(row('Example Registrar')).getByText('IANA 1')).toBeInTheDocument();
    expect(within(row('Example Registrar')).getByText('Accredited')).toBeInTheDocument();
    const rdap = within(row('Example Registrar')).getByRole('link', { name: 'https://rdap.example/1' });
    expect(rdap).toHaveAttribute('href', 'https://rdap.example/1');
    expect(rdap).toHaveAttribute('target', '_blank');
    expect(rdap).toHaveAttribute('rel', 'noopener noreferrer');

    expect(within(row('Gone Registrar')).getByText('Terminated')).toBeInTheDocument();
    expect(within(row('Gone Registrar')).queryByRole('link', { name: /rdap/ })).toBeNull();
    expect(screen.getByText('1–2 of 4,500')).toBeInTheDocument();
  });

  it('offers to onboard a registrar, but not a reserved ID', () => {
    list({ Data: [registrar(1, 'Example Registrar'), registrar(9999, 'Reserved', { Status: IANARegistrarStatus.Reserved })] });
    render(<IANARegistrarsTab />);
    expect(screen.getByRole('link', { name: 'Onboard Example Registrar' })).toHaveAttribute('href', '/registrars/onboard/1');
    expect(screen.queryByRole('link', { name: 'Onboard Reserved' })).toBeNull();
  });

  it('shows rows of placeholders while the list is read', () => {
    list(undefined, { isLoading: true });
    render(<IANARegistrarsTab />);
    expect(screen.getByRole('table', { name: 'IANA directory' })).toBeInTheDocument();
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('says so when the directory is empty', () => {
    list({ Data: [] });
    render(<IANARegistrarsTab />);
    expect(screen.getByRole('status')).toHaveTextContent(/No registrars found/);
    expect(screen.getByRole('button', { name: /Export CSV/ })).toBeDisabled();
  });

  it('shows a read failure where the list would be, with a way to try again', () => {
    list(undefined, { error: new Error('Failed to fetch') });
    render(<IANARegistrarsTab />);
    expect(screen.getByRole('alert')).toHaveTextContent(/The IANA directory could not be shown.*Failed to fetch/);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(refetch).toHaveBeenCalled();
  });

  it('asks the list for a name and a status, and resets both', async () => {
    list({ Data: [] });
    render(<IANARegistrarsTab />);
    expect(lastListParams()).toEqual({ pagesize: 50, cursor: undefined });

    fireEvent.change(screen.getByRole('searchbox', { name: 'Search directory' }), { target: { value: 'example' } });
    await waitFor(() => expect(lastListParams()).toMatchObject({ name_like: 'example' }));

    fireEvent.click(screen.getByRole('button', { name: 'Status: All' }));
    fireEvent.click(screen.getByRole('option', { name: 'Terminated' }));
    await waitFor(() => expect(lastListParams()).toMatchObject({ name_like: 'example', status: IANARegistrarStatus.Terminated }));
    expect(screen.getByRole('status')).toHaveTextContent('No registrars match these filters');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => expect(lastListParams()).toEqual({ pagesize: 50, cursor: undefined }));
  });

  it('looks one IANA ID up on its own, and shows it only while the other filters match', () => {
    list({ Data: [registrar(1, 'Example Registrar')] });
    vi.mocked(registrarHooks.useIANARegistrar).mockImplementation(
      ((id: number, enabled: boolean) => ({ data: enabled && id === 146 ? registrar(146, 'GoDaddy.com, LLC') : undefined, isLoading: false })) as any,
    );
    render(<IANARegistrarsTab />);

    fireEvent.change(screen.getByPlaceholderText('any'), { target: { value: '146' } });
    expect(registrarHooks.useIANARegistrar).toHaveBeenLastCalledWith(146, true);
    expect(screen.getByText('GoDaddy.com, LLC')).toBeInTheDocument();
    expect(screen.queryByText('Example Registrar')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Status: All' }));
    fireEvent.click(screen.getByRole('option', { name: 'Terminated' }));
    expect(screen.queryByText('GoDaddy.com, LLC')).toBeNull();

    // An ID IANA does not list is an empty answer, not a failure.
    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    fireEvent.change(screen.getByPlaceholderText('any'), { target: { value: '7' } });
    expect(screen.getByRole('status')).toHaveTextContent('No registrars match these filters');
  });

  it('tells an ID IANA does not list from a lookup that failed', () => {
    const lookupRefetch = vi.fn();
    const lookup = (error: unknown) =>
      vi.mocked(registrarHooks.useIANARegistrar).mockReturnValue({ data: undefined, isLoading: false, error, refetch: lookupRefetch } as any);
    vi.mocked(registrarHooks.isNotFound).mockImplementation((e: any) => e?.response?.status === 404);
    list({ Data: [registrar(1, 'Example Registrar')] });

    lookup({ response: { status: 404 }, message: 'Request failed with status code 404' });
    render(<IANARegistrarsTab />);
    fireEvent.change(screen.getByPlaceholderText('any'), { target: { value: '7' } });
    expect(screen.getByRole('status')).toHaveTextContent('No registrars match these filters');
    expect(screen.queryByRole('alert')).toBeNull();

    lookup({ response: { status: 500 }, message: 'Request failed with status code 500' });
    fireEvent.change(screen.getByPlaceholderText('any'), { target: { value: '8' } });
    expect(screen.getByRole('alert')).toHaveTextContent(/could not be shown.*status code 500/);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(lookupRefetch).toHaveBeenCalled();
    expect(refetch).not.toHaveBeenCalled();
  });

  it('turns the page only when this one is full, and back again', () => {
    const full = Array.from({ length: 50 }, (_, i) => registrar(i + 1, `Registrar ${i + 1}`));
    list({ Data: full, Meta: { PageCursor: 'NTA=', PageSize: 50 } });
    render(<IANARegistrarsTab />);
    expect(screen.getByText('1–50 of 4,500')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();

    // The API names a cursor on a short page too; there is nothing after it.
    list({ Data: full.slice(0, 3), Meta: { PageCursor: 'NTM=', PageSize: 50 } });
    fireEvent.click(screen.getByRole('button', { name: 'Next' }));
    expect(lastListParams()).toMatchObject({ cursor: 'NTA=' });
    expect(screen.getByText('51–53 of 4,500')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();

    fireEvent.click(screen.getByRole('button', { name: 'Previous' }));
    expect(lastListParams()).toMatchObject({ cursor: undefined });
  });

  it('keeps the way back on an empty page after a last page that was full', () => {
    const full = Array.from({ length: 50 }, (_, i) => registrar(i + 1, `Registrar ${i + 1}`));
    list({ Data: full, Meta: { PageCursor: 'NTA=', PageSize: 50 } });
    render(<IANARegistrarsTab />);

    list({ Data: [] });
    fireEvent.click(screen.getByRole('button', { name: 'Next' }));
    expect(screen.getByRole('status')).toHaveTextContent(/No more registrars/);
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();

    list({ Data: full, Meta: { PageCursor: 'NTA=', PageSize: 50 } });
    fireEvent.click(screen.getByRole('button', { name: 'Previous' }));
    expect(screen.getByText('1–50 of 4,500')).toBeInTheDocument();
  });

  describe('refreshing from IANA', () => {
    const stored = { source: 'iana-registrars', generatedAt: '2026-12-18T14:30:00Z', fetchedAt: '2026-12-21T02:00:00Z', url: 'https://www.iana.org/registrar-ids.xml', entries: 4500 };
    const open = () => {
      list({ Data: [] });
      render(<IANARegistrarsTab />);
    };
    const refresh = () => fireEvent.click(screen.getByRole('button', { name: 'Refresh from IANA' }));

    it('names the source, when IANA last changed the list and when it was checked', () => {
      vi.mocked(referenceHooks.useReferenceStatus).mockReturnValue({ data: [{ source: 'iana-registrars', enabled: true, stored }] } as any);
      open();
      expect(screen.getByRole('link', { name: /IANA Registrar IDs Registry/ })).toHaveAttribute(
        'href',
        'https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml',
      );
      expect(screen.getByText(/IANA last changed it .* · checked /)).toBeInTheDocument();
    });

    it('says so when the list was never fetched', () => {
      vi.mocked(referenceHooks.useReferenceStatus).mockReturnValue({ data: [{ source: 'iana-registrars', enabled: true, stored: null }] } as any);
      open();
      expect(screen.getByText(/never fetched/)).toBeInTheDocument();
    });

    it('cannot be asked twice at once', () => {
      vi.mocked(registrarHooks.useSyncIANARegistrars).mockReturnValue({ mutateAsync, isPending: true } as any);
      open();
      expect(screen.getByRole('button', { name: 'Refreshing…' })).toBeDisabled();
    });

    it('reports what the refresh did', async () => {
      mutateAsync.mockResolvedValueOnce({ source: 'iana-registrars', outcome: 'refreshed', status: stored });
      open();
      refresh();
      await waitFor(() => expect(toast.success).toHaveBeenCalledWith(expect.stringMatching(/4,500 registrars/)));
      expect(mutateAsync).toHaveBeenCalledWith(false);
      expect(refetch).toHaveBeenCalled();

      mutateAsync.mockResolvedValueOnce({ source: 'iana-registrars', outcome: 'unchanged', status: stored });
      refresh();
      await waitFor(() => expect(toast.info).toHaveBeenCalledWith(expect.stringMatching(/has not changed/)));
    });

    it('offers to replace a list the API refused as much shorter, and forces only then', async () => {
      mutateAsync.mockRejectedValueOnce({ response: { status: 409, data: { error: 'IANA registrars: 10 entries fetched, 4500 stored' } } });
      open();
      refresh();
      await waitFor(() => expect(toast.error).toHaveBeenCalled());
      const [message, options] = vi.mocked(toast.error).mock.calls[0] as [string, { action: { label: string; onClick: () => void } }];
      expect(message).toMatch(/10 entries fetched, 4500 stored.*Nothing was changed/);
      expect(options.action.label).toBe('Replace anyway');

      mutateAsync.mockResolvedValueOnce({ source: 'iana-registrars', outcome: 'refreshed', status: { ...stored, entries: 10 } });
      options.action.onClick();
      await waitFor(() => expect(mutateAsync).toHaveBeenLastCalledWith(true));
    });

    it('says which permission is missing', async () => {
      mutateAsync.mockRejectedValueOnce({ response: { status: 403, data: { error: 'forbidden' } } });
      open();
      refresh();
      await waitFor(() => expect(toast.error).toHaveBeenCalledWith(expect.stringMatching(/registry:policy:admin/)));
    });
  });
});
