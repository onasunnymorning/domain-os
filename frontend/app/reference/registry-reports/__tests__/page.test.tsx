import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { toast } from 'sonner';
import RegistryReportsPage from '../page';
import {
  registryReportFileName,
  registryReportsApi,
  type RegistryReportCoverage,
  type RegistryReportFile,
  type RegistryReportSeries,
} from '@/lib/api/registryReports';

vi.mock('@/lib/api/registryReports', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  registryReportsApi: {
    series: vi.fn(),
    coverage: vi.fn(),
    file: vi.fn(),
    original: vi.fn(),
    withdraw: vi.fn(),
  },
}));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const series = vi.mocked(registryReportsApi.series);
const coverage = vi.mocked(registryReportsApi.coverage);
const fileDetail = vi.mocked(registryReportsApi.file);
const original = vi.mocked(registryReportsApi.original);
const withdraw = vi.mocked(registryReportsApi.withdraw);

const line = (over: Partial<RegistryReportSeries>): RegistryReportSeries => ({
  tld: 'accountant',
  kind: 'transactions',
  months: 2,
  first: '2026-07',
  latest: '2026-08',
  versions: 3,
  published: 2,
  quarantined: 0,
  superseded: 1,
  withdrawn: 0,
  lastRetrievedAt: new Date(Date.now() - 3600_000).toISOString(),
  ...over,
});

const version = (over: Partial<RegistryReportFile>): RegistryReportFile => ({
  id: 1,
  tld: 'accountant',
  month: '2026-08',
  kind: 'transactions',
  version: 1,
  sha256: 'a'.repeat(64),
  byteSize: 20480,
  sourceUrl: 'https://www.icann.org/sites/default/files/mrr/accountant/accountant-transactions-202608-en.csv',
  retrievedAt: new Date(Date.now() - 3600_000).toISOString(),
  parserVersion: '1',
  state: 'published',
  reportedTotal: 100,
  rowTotal: 100,
  ...over,
});

const first = version({ id: 11, version: 1, state: 'superseded', supersededBy: 12 });
const second = version({ id: 12, version: 2, sha256: 'b'.repeat(64) });
const held = version({ id: 13, month: '2026-07', state: 'quarantined', problems: ['the totals row says 100 and the rows add up to 99'] });

const months: RegistryReportCoverage[] = [
  { tld: 'accountant', month: '2026-07', kind: 'transactions', state: 'quarantined', versions: [held] },
  { tld: 'accountant', month: '2026-08', kind: 'transactions', state: 'published', published: second, versions: [first, second] },
];

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <RegistryReportsPage />
    </QueryClientProvider>,
  );

const openAugust = async () => {
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole('button', { name: '.accountant' }));
  await user.click(await screen.findByRole('button', { name: 'Transactions 2026-08: published' }));
  return user;
};

describe('RegistryReportsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    series.mockResolvedValue([line({}), line({ tld: 'accountants', kind: 'activity', months: 1, first: '2026-08', quarantined: 0, versions: 1 })]);
    coverage.mockResolvedValue(months);
  });

  it('says so when nothing is stored', async () => {
    series.mockResolvedValue([]);
    show();
    expect(await screen.findByText(/No report is stored yet/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Fetch reports' })).toHaveAttribute('href', '/workflows?launch=refresh-registry-reports');
  });

  it('lists each TLD once, with what each kind holds', async () => {
    series.mockResolvedValue([
      line({ quarantined: 1 }),
      line({ kind: 'activity', months: 1, first: '2026-08', versions: 1 }),
      line({ tld: 'accountants', kind: 'activity', months: 1, first: '2026-08', versions: 1 }),
    ]);
    show();
    const row = (await screen.findByRole('button', { name: '.accountant' })).closest('tr')!;
    expect(within(row).getByText('2 months, 2026-07 to 2026-08 · 1 quarantined')).toBeInTheDocument();
    expect(within(row).getByText('1 month, 2026-08')).toBeInTheDocument();
    const other = screen.getByRole('button', { name: '.accountants' }).closest('tr')!;
    expect(within(other).getByText('none stored')).toBeInTheDocument();
    expect(coverage).not.toHaveBeenCalled();
  });

  it("opens a TLD's months, and a month's versions newest first", async () => {
    await openAugust();
    expect(coverage).toHaveBeenCalledWith('accountant');
    expect(screen.getByRole('button', { name: 'Transactions 2026-07: quarantined' })).toBeInTheDocument();
    expect(screen.getAllByText('not stored')).toHaveLength(2);
    expect(screen.getByRole('link', { name: 'Backfill' })).toHaveAttribute('href', '/workflows?launch=refresh-registry-reports&tlds=accountant');

    const rows = screen.getAllByTestId(/^version-/);
    expect(rows.map((r) => r.getAttribute('data-testid'))).toEqual(['version-12', 'version-11']);
    // Only the published version can be withdrawn.
    expect(within(rows[0]).getByRole('button', { name: /Withdraw/ })).toBeInTheDocument();
    expect(within(rows[1]).queryByRole('button', { name: /Withdraw/ })).not.toBeInTheDocument();
  });

  it('shows why a version is quarantined', async () => {
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByRole('button', { name: '.accountant' }));
    await user.click(await screen.findByRole('button', { name: 'Transactions 2026-07: quarantined' }));
    expect(screen.getByText('the totals row says 100 and the rows add up to 99')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Withdraw/ })).not.toBeInTheDocument();
  });

  it('withdraws only after a confirmation, and reads the lists again', async () => {
    withdraw.mockResolvedValue({ file: { ...second, state: 'withdrawn' }, republished: { ...first, state: 'published' } });
    const user = await openAugust();
    await user.click(screen.getByRole('button', { name: /Withdraw/ }));
    expect(withdraw).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/v2 of the transactions report of \.accountant for 2026-08/)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Withdraw' }));
    await waitFor(() => expect(withdraw).toHaveBeenCalledWith(12));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith('Withdrew v2 of accountant transactions 2026-08. v1 is published again.'),
    );
    await waitFor(() => expect(series).toHaveBeenCalledTimes(2));
    expect(coverage).toHaveBeenCalledTimes(2);
  });

  it('cancelling the confirmation withdraws nothing', async () => {
    const user = await openAugust();
    await user.click(screen.getByRole('button', { name: /Withdraw/ }));
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Cancel' }));
    expect(withdraw).not.toHaveBeenCalled();
  });

  it('says what the API refused', async () => {
    withdraw.mockRejectedValue({ response: { status: 409, data: { error: 'version 2 is withdrawn' } } });
    const user = await openAugust();
    await user.click(screen.getByRole('button', { name: /Withdraw/ }));
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Withdraw' }));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('version 2 is withdrawn'));
  });

  it('downloads the original under the name of its version', async () => {
    const createObjectURL = vi.fn(() => 'blob:x');
    URL.createObjectURL = createObjectURL;
    URL.revokeObjectURL = vi.fn();
    const blob = new Blob(['csv']);
    original.mockResolvedValue(blob);
    const user = await openAugust();
    await user.click(within(screen.getByTestId('version-12')).getByRole('button', { name: /Original/ }));
    await waitFor(() => expect(original).toHaveBeenCalledWith(12));
    await waitFor(() => expect(createObjectURL).toHaveBeenCalledWith(blob));
    expect(registryReportFileName(second)).toBe('accountant-transactions-202608-en.v2.csv');
  });

  it('shows what was read from a version', async () => {
    fileDetail.mockResolvedValue({
      file: second,
      rows: [{ ianaId: 1068, reportedName: 'NameCheap, Inc.', totalDomains: 12345, class: 'registrar' }],
    });
    const user = await openAugust();
    await user.click(within(screen.getByTestId('version-12')).getByRole('button', { name: 'Contents' }));
    expect(await screen.findByText('NameCheap, Inc.')).toBeInTheDocument();
    expect(fileDetail).toHaveBeenCalledWith(12);
  });

  it("stops showing a version's contents when another month is picked", async () => {
    fileDetail.mockResolvedValue({
      file: second,
      rows: [{ ianaId: 1068, reportedName: 'NameCheap, Inc.', totalDomains: 12345, class: 'registrar' }],
    });
    const user = await openAugust();
    await user.click(within(screen.getByTestId('version-12')).getByRole('button', { name: 'Contents' }));
    expect(await screen.findByText('NameCheap, Inc.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Transactions 2026-07: quarantined' }));
    expect(screen.queryByText('NameCheap, Inc.')).not.toBeInTheDocument();
  });

  it('says when the reader has no permission', async () => {
    series.mockRejectedValue({ response: { status: 403, data: {} } });
    show();
    expect(await screen.findByText('You do not have the permission this action needs.')).toBeInTheDocument();
  });
});
