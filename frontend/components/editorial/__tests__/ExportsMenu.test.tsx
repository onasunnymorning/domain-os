import { describe, it, expect, vi, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactElement } from 'react';
import { ExportsMenu } from '../ExportsMenu';
import * as exportsApi from '@/lib/api/exports';

vi.mock('@/lib/api/exports', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/api/exports')>();
  return { ...actual, listExports: vi.fn(), getExportFile: vi.fn(), saveFile: vi.fn() };
});

const mount = (ui: ReactElement) => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>);
};

const hours = (n: number) => new Date(Date.now() + n * 3600_000).toISOString();

const record = (over: Partial<exportsApi.ExportRecord>): exportsApi.ExportRecord => ({
  id: 'e-1',
  kind: 'domains',
  state: 'completed',
  rows: 250000,
  createdAt: '2026-12-26T10:00:00Z',
  ...over,
});

describe('ExportsMenu', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('lists the exports with where each one is, and downloads a ready one', async () => {
    const file = new Blob(['Domain Name\n']);
    vi.mocked(exportsApi.listExports).mockResolvedValue({
      Data: [
        record({ id: 'e-4', kind: 'registrars', state: 'running', rows: 12000, criteria: [] }),
        record({ id: 'e-3', expiresAt: hours(48), criteria: ['TLD co', 'Status serverHold'] }),
        record({ id: 'e-2', state: 'failed', error: 'the export matches more rows than one export may hold' }),
        record({ id: 'e-1', expiresAt: hours(-1), criteria: null }),
      ],
    });
    vi.mocked(exportsApi.getExportFile).mockResolvedValue(file);

    mount(<ExportsMenu />);
    // The trigger says one is being written, before the list is opened.
    expect(await screen.findByLabelText('1 in progress')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Exports/ }));

    const items = within(await screen.findByRole('list', { name: 'Your exports' })).getAllByRole('listitem');
    expect(items).toHaveLength(4);
    expect(items[0]).toHaveTextContent('Registrars');
    expect(items[0]).toHaveTextContent('Preparing… 12,000 rows');
    expect(items[1]).toHaveTextContent('250,000 rows · kept for');
    expect(items[2]).toHaveTextContent('Failed: the export matches more rows than one export may hold');
    expect(items[3]).toHaveTextContent('the file has expired');
    // Each says what it was made with; one from before that was recorded says nothing.
    expect(items[0]).toHaveTextContent('Whole list, no filters');
    expect(items[1]).toHaveTextContent('TLD co · Status serverHold');
    expect(items[3]).not.toHaveTextContent('no filters');

    // Only the ready, unexpired one can be downloaded.
    const downloads = screen.getAllByRole('button', { name: /^Download/ });
    expect(downloads).toHaveLength(1);
    fireEvent.click(downloads[0]);
    await waitFor(() => expect(exportsApi.saveFile).toHaveBeenCalledWith('domains-20261226-100000.csv', file));
    expect(exportsApi.getExportFile).toHaveBeenCalledWith('e-3');
    expect(exportsApi.listExports).toHaveBeenCalledWith({ pagesize: 10 });
  });

  it('says so when a file could not be downloaded', async () => {
    vi.mocked(exportsApi.listExports).mockResolvedValue({ Data: [record({ expiresAt: hours(48) })] });
    vi.mocked(exportsApi.getExportFile).mockRejectedValue(new Error('410'));

    mount(<ExportsMenu />);
    fireEvent.click(screen.getByRole('button', { name: /Exports/ }));
    fireEvent.click(await screen.findByRole('button', { name: /^Download/ }));

    expect(await screen.findByText('The file could not be downloaded.')).toBeInTheDocument();
    expect(exportsApi.saveFile).not.toHaveBeenCalled();
  });

  it('says when there are none, and when they could not be read', async () => {
    vi.mocked(exportsApi.listExports).mockResolvedValueOnce({ Data: [] });
    const first = mount(<ExportsMenu />);
    fireEvent.click(screen.getByRole('button', { name: /Exports/ }));
    expect(await screen.findByText('No background exports yet.')).toBeInTheDocument();
    first.unmount();

    vi.mocked(exportsApi.listExports).mockRejectedValueOnce(new Error('500'));
    mount(<ExportsMenu />);
    fireEvent.click(screen.getByRole('button', { name: /Exports/ }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Your exports could not be read.');
  });

  it('reads the list again while an export is being written', async () => {
    vi.mocked(exportsApi.listExports)
      .mockResolvedValueOnce({ Data: [record({ state: 'running', rows: 1000 })] })
      .mockResolvedValue({ Data: [record({ expiresAt: hours(48) })] });

    mount(<ExportsMenu />);
    expect(await screen.findByLabelText('1 in progress')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByLabelText('1 in progress')).not.toBeInTheDocument(), { timeout: 6000 });
    expect(vi.mocked(exportsApi.listExports).mock.calls.length).toBeGreaterThanOrEqual(2);
  }, 10000);
});
