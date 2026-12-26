import { describe, it, expect, vi, beforeEach } from 'vitest';
import { fireEvent, render as rtlRender, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactElement } from 'react';
import { ExportButton } from '../ExportButton';
import * as exportsApi from '@/lib/api/exports';
import * as exportHook from '@/lib/hooks/useListExport';

vi.mock('@/lib/api/exports', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/api/exports')>();
  return {
    ...actual,
    requestExport: vi.fn(),
    getExport: vi.fn(),
    getExportFile: vi.fn(),
    listExports: vi.fn(),
    saveFile: vi.fn(),
  };
});

const render = (ui: ReactElement) => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return rtlRender(<QueryClientProvider client={client}>{ui}</QueryClientProvider>);
};

const record = (over: Partial<exportsApi.ExportRecord>): exportsApi.ExportRecord => ({
  id: 'e-1',
  kind: 'domains',
  state: 'pending',
  rows: 0,
  createdAt: '2026-12-26T10:00:00Z',
  ...over,
});

describe('ExportButton', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(exportsApi.listExports).mockResolvedValue({ Data: [] });
  });

  it('saves the file of a small export, asked for with the filters as they are when pressed', async () => {
    const file = new Blob(['Domain Name\n']);
    vi.mocked(exportsApi.requestExport).mockResolvedValue({ file });
    const params = vi.fn(() => ({ tld_equals: 'example' }));

    render(<ExportButton list="domains" params={params} />);
    expect(params).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));

    await waitFor(() => expect(exportsApi.saveFile).toHaveBeenCalled());
    expect(exportsApi.requestExport).toHaveBeenCalledWith('domains', { tld_equals: 'example' });
    const [name, saved] = vi.mocked(exportsApi.saveFile).mock.calls[0];
    expect(name).toMatch(/^domains-\d{8}-\d{6}\.csv$/);
    expect(saved).toBe(file);
    expect(exportsApi.getExport).not.toHaveBeenCalled();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Export CSV' })).toBeEnabled());
  });

  it('follows a large export until it has completed, then fetches its file', async () => {
    const spy = vi.spyOn(exportHook, 'useListExport');
    const file = new Blob(['Domain Name\n']);
    vi.mocked(exportsApi.requestExport).mockResolvedValue({ export: record({}) });
    vi.mocked(exportsApi.getExport)
      .mockResolvedValueOnce(record({ state: 'running', rows: 120000 }))
      .mockResolvedValueOnce(record({ state: 'completed', rows: 250000 }));
    vi.mocked(exportsApi.getExportFile).mockResolvedValue(file);

    function Fast() {
      const { status, start, busy } = exportHook.useListExport('domains', { pollEveryMs: 1 });
      return (
        <button type="button" disabled={busy} onClick={() => start({})}>
          {status.phase === 'preparing' ? `preparing ${status.rows}` : status.phase}
        </button>
      );
    }
    render(<Fast />);
    fireEvent.click(screen.getByRole('button'));

    await waitFor(() => {
      expect(screen.getByRole('button')).toHaveTextContent('preparing 120000');
      expect(screen.getByRole('button')).toBeDisabled();
    });
    await waitFor(() => expect(exportsApi.saveFile).toHaveBeenCalledWith('domains-20261226-100000.csv', file));
    expect(exportsApi.getExportFile).toHaveBeenCalledWith('e-1');
    expect(exportsApi.getExport).toHaveBeenCalledTimes(2);
    await waitFor(() => expect(screen.getByRole('button')).toHaveTextContent('idle'));
    spy.mockRestore();
  });

  it('puts a background export on the list of exports as soon as it exists', async () => {
    vi.mocked(exportsApi.requestExport).mockResolvedValue({ export: record({ state: 'failed', error: 'x' }) });

    render(<ExportButton list="domains" params={() => ({})} />);
    await waitFor(() => expect(exportsApi.listExports).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));

    // The menu beside the button reads the list again.
    await waitFor(() => expect(vi.mocked(exportsApi.listExports).mock.calls.length).toBeGreaterThanOrEqual(2));
  });

  it('says why a background export failed, and saves nothing', async () => {
    vi.mocked(exportsApi.requestExport).mockResolvedValue({
      export: record({ state: 'failed', error: 'the export matches more rows than one export may hold' }),
    });

    render(<ExportButton list="domains" params={() => ({})} />);
    fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('the export matches more rows than one export may hold');
    expect(exportsApi.saveFile).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Export CSV' })).toBeEnabled();
  });

  it('says so when the export could not be made', async () => {
    vi.mocked(exportsApi.requestExport).mockRejectedValue(new Error('503'));

    render(<ExportButton list="registrars" params={() => ({})} />);
    fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('The export could not be made.');
    expect(exportsApi.saveFile).not.toHaveBeenCalled();
  });

  it('cannot be pressed when there is nothing to export', () => {
    render(<ExportButton list="domains" params={() => ({})} disabled />);
    expect(screen.getByRole('button', { name: 'Export CSV' })).toBeDisabled();
  });
});
