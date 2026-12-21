import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { toast } from 'sonner';
import PlatformSettingsPage from '../page';
import { getUnconnectedRegistrarRules, getUnconnectedRegistrarStanding, setUnconnectedRegistrarRules } from '@/lib/api/platform';
import { usePermission } from '@/lib/hooks/usePermission';
import type { UnconnectedRegistrarRules, UnconnectedRegistrarStanding } from '@/lib/types/platform';

vi.mock('@/lib/api/platform', () => ({
  getUnconnectedRegistrarRules: vi.fn(),
  getUnconnectedRegistrarStanding: vi.fn(),
  setUnconnectedRegistrarRules: vi.fn(),
}));
vi.mock('@/lib/hooks/usePermission', () => ({ usePermission: vi.fn() }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const getRules = vi.mocked(getUnconnectedRegistrarRules);
const getStanding = vi.mocked(getUnconnectedRegistrarStanding);
const setRules = vi.mocked(setUnconnectedRegistrarRules);
const permission = vi.mocked(usePermission);

const defaults: UnconnectedRegistrarRules = { autoRenewDays: 90, autoRenewLimit: 500, pollQueueWarning: 1000, updatedAt: '0001-01-01T00:00:00Z' };
const set: UnconnectedRegistrarRules = { autoRenewDays: 30, autoRenewLimit: 200, pollQueueWarning: 1000, updatedAt: '2026-12-01T12:00:00Z' };
const quiet: UnconnectedRegistrarStanding = { pollQueueWarning: 1000, held: [], pollQueues: [] };
const busy: UnconnectedRegistrarStanding = {
  pollQueueWarning: 1000,
  held: [
    { clid: 'acme', heldAt: '2026-12-20T12:00:00Z', reason: 'registrar acme is provisioned and has had 500 auto-renewals, the limit', autoRenewals: 500 },
    { clid: 'old co', heldAt: '2026-12-19T12:00:00Z', reason: 'registrar old co is onboarding and was created more than 90 days ago', autoRenewals: 12 },
  ],
  pollQueues: [
    { clid: 'acme', connection: 'provisioned', depth: 1200 },
    { clid: 'edge', connection: 'onboarding', depth: 1000 },
    { clid: 'small', connection: 'provisioned', depth: 3 },
  ],
};

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PlatformSettingsPage />
    </QueryClientProvider>
  );

const field = (name: RegExp) => screen.findByRole('spinbutton', { name }) as Promise<HTMLInputElement>;

beforeEach(() => {
  vi.clearAllMocks();
  permission.mockReturnValue('granted');
  getRules.mockResolvedValue(defaults);
  getStanding.mockResolvedValue(quiet);
});

describe('Platform Settings page, the bounds', () => {
  it('shows the three bounds, each explained, and says they are still the defaults', async () => {
    show();
    expect(await field(/auto-renew for/i)).toHaveValue(90);
    expect(await field(/auto-renewals in all/i)).toHaveValue(500);
    expect(await field(/poll queue warning/i)).toHaveValue(1000);
    expect(screen.getByText('Defaults')).toBeInTheDocument();
    expect(screen.getByText(/days after a registrar was created on the platform/i)).toBeInTheDocument();
    expect(screen.getByText(/the count is never reset/i)).toBeInTheDocument();
    expect(screen.getByText(/nobody is reading the queue/i)).toBeInTheDocument();
    expect(permission).toHaveBeenCalledWith('registry:policy:admin');
  });

  it('says when the rules were last set once they have been', async () => {
    getRules.mockResolvedValue(set);
    show();
    expect(await screen.findByText(/^Last set 1 Dec 2026/)).toBeInTheDocument();
    expect(screen.queryByText('Defaults')).not.toBeInTheDocument();
  });

  it('is read-only, with the reason, for a session without the permission', async () => {
    permission.mockReturnValue('missing');
    show();
    expect(await field(/auto-renew for/i)).toHaveAttribute('readonly');
    expect(screen.queryByRole('button', { name: /^save$/i })).not.toBeInTheDocument();
    expect(screen.getByText(/which this session does not carry/i)).toBeInTheDocument();
  });

  it('lets a session whose permissions could not be read try: the API decides', async () => {
    permission.mockReturnValue('unknown');
    show();
    expect(await field(/auto-renew for/i)).not.toHaveAttribute('readonly');
    expect(screen.getByRole('button', { name: /^save$/i })).toBeInTheDocument();
  });

  it('refuses a bound outside its range on the field, and asks for nothing', async () => {
    show();
    fireEvent.change(await field(/auto-renew for/i), { target: { value: '731' } });
    fireEvent.change(await field(/auto-renewals in all/i), { target: { value: '' } });
    fireEvent.change(await field(/poll queue warning/i), { target: { value: '0' } });
    fireEvent.click(screen.getByRole('button', { name: /^save$/i }));
    expect(await screen.findByText('The number of days must be 0 to 730')).toBeInTheDocument();
    expect(screen.getByText('The number of renewals is required')).toBeInTheDocument();
    expect(screen.getByText('The warning threshold must be 1 to 10,000,000')).toBeInTheDocument();
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(setRules).not.toHaveBeenCalled();
  });

  it('warns that a save releases every hold, with how many are held, before saving', async () => {
    getStanding.mockResolvedValue(busy);
    setRules.mockResolvedValue({ ...set, autoRenewDays: 120, autoRenewLimit: 500 });
    show();
    await screen.findByRole('link', { name: 'old co' });
    fireEvent.change(await field(/auto-renew for/i), { target: { value: '120' } });
    fireEvent.click(screen.getByRole('button', { name: /^save$/i }));

    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveTextContent(/saving releases every auto-renew hold \(2 registrars are held now\)/i);
    expect(dialog).toHaveTextContent(/the next expiry run decides each registrar again/i);
    expect(dialog).toHaveTextContent('Auto-renew for: 120 days (was 90)');
    expect(setRules).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole('button', { name: /save and release holds/i }));
    await waitFor(() => expect(setRules).toHaveBeenCalledWith({ autoRenewDays: 120, autoRenewLimit: 500, pollQueueWarning: 1000 }));
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    // Holds were released: where registrars stand is read again.
    await waitFor(() => expect(getStanding).toHaveBeenCalledTimes(2));
  });

  it('saves nothing when the warning is cancelled', async () => {
    show();
    fireEvent.change(await field(/auto-renew for/i), { target: { value: '0' } });
    fireEvent.click(screen.getByRole('button', { name: /^save$/i }));
    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveTextContent(/a bound of 0 holds every registrar that is not connected/i);
    fireEvent.click(within(dialog).getByRole('button', { name: /cancel/i }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(setRules).not.toHaveBeenCalled();
    expect(await field(/auto-renew for/i)).toHaveValue(0);
  });

  it("shows the API's message when it refuses the bounds", async () => {
    setRules.mockRejectedValue({
      response: { status: 400, data: { error: 'invalid rules for registrars that are not connected: autoRenewDays must be between 0 and 730' } },
    });
    show();
    fireEvent.change(await field(/auto-renew for/i), { target: { value: '100' } });
    fireEvent.click(screen.getByRole('button', { name: /^save$/i }));
    fireEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: /save and release holds/i }));
    expect(await screen.findByRole('alert')).toHaveTextContent('autoRenewDays must be between 0 and 730');
    // The edit is kept, to be corrected.
    expect(await field(/auto-renew for/i)).toHaveValue(100);
  });

  it('says a save was not allowed when the API answers 403', async () => {
    setRules.mockRejectedValue({ response: { status: 403, data: { error: 'this action requires the registry:policy:admin permission' } } });
    show();
    fireEvent.change(await field(/auto-renew for/i), { target: { value: '100' } });
    fireEvent.click(screen.getByRole('button', { name: /^save$/i }));
    fireEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: /save and release holds/i }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Not allowed: this action requires the registry:policy:admin permission');
  });

  it('says so when the rules cannot be read', async () => {
    getRules.mockRejectedValue({ response: { status: 500, data: { error: 'database is down' } } });
    show();
    expect(await screen.findByText('database is down')).toBeInTheDocument();
  });
});

describe('Platform Settings page, where registrars stand', () => {
  it('says so when no registrar is held and no queue is waiting', async () => {
    show();
    expect(await screen.findByText(/no registrar is held/i)).toBeInTheDocument();
    expect(screen.getByText('No registrar that is not connected has poll messages waiting.')).toBeInTheDocument();
  });

  it('lists the held registrars with a link, when, why and the renewals so far', async () => {
    getStanding.mockResolvedValue(busy);
    show();
    const row = (await screen.findByRole('link', { name: 'old co' })).closest('tr')!;
    expect(within(row).getByRole('link', { name: 'old co' })).toHaveAttribute('href', '/registrars/old%20co');
    expect(within(row).getByText(/19 Dec 2026/)).toBeInTheDocument();
    expect(within(row).getByText('registrar old co is onboarding and was created more than 90 days ago')).toBeInTheDocument();
    expect(within(row).getByText('12')).toBeInTheDocument();
  });

  it('lists the poll queues in the order the API gives, marking those at or above the warning', async () => {
    getStanding.mockResolvedValue(busy);
    show();
    const table = (await screen.findByRole('columnheader', { name: 'Messages waiting' })).closest('table')!;
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows.map((r) => within(r).getByRole('link').textContent)).toEqual(['acme', 'edge', 'small']);
    expect(within(rows[0]).getByText('At or above the warning')).toBeInTheDocument();
    expect(within(rows[0]).getByText('1,200')).toBeInTheDocument();
    // At the threshold counts: the API warns at "at least".
    expect(within(rows[1]).getByText('At or above the warning')).toBeInTheDocument();
    expect(within(rows[1]).getByText('Onboarding')).toBeInTheDocument();
    expect(within(rows[2]).getByText('Below')).toBeInTheDocument();
    expect(screen.getByText('2 of 3 at or above the warning of 1,000 messages')).toBeInTheDocument();
  });

  it('says so when the standing cannot be read, and still shows the bounds', async () => {
    getStanding.mockRejectedValue({ response: { status: 500, data: { error: 'standing unavailable' } } });
    show();
    expect(await screen.findByText('standing unavailable')).toBeInTheDocument();
    expect(await field(/auto-renew for/i)).toHaveValue(90);
  });
});

describe('Platform Settings page, other settings', () => {
  it('links to the platform-wide settings that have their own pages', async () => {
    show();
    expect(screen.getByRole('link', { name: /EPP policies/ })).toHaveAttribute('href', '/epp?tab=policies');
    expect(screen.getByRole('link', { name: /Lifecycle policies/ })).toHaveAttribute('href', '/lifecycle-policies');
    expect(screen.getByRole('link', { name: /Reference data/ })).toHaveAttribute('href', '/reference');
    expect(screen.getByRole('link', { name: /Registrar families/ })).toHaveAttribute('href', '/registrars?tab=families');
  });
});
