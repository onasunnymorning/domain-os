import { describe, it, expect, vi, beforeEach } from 'vitest';
import { apiClient } from '../client';
import { exportFileName, getExport, getExportFile, requestExport } from '../exports';

describe('list exports API', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('asks the list for an export with the list filters, and gives the file of a small one', async () => {
    const file = new Blob(['Domain Name\na.example\n'], { type: 'text/csv' });
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({ status: 200, data: file });

    const answer = await requestExport('domains', { tld_equals: 'example', name_like: 'shop' });

    expect(post).toHaveBeenCalledWith('/domains/exports', null, {
      params: { tld_equals: 'example', name_like: 'shop' },
      responseType: 'blob',
    });
    expect(answer.file).toBe(file);
    expect(answer.export).toBeUndefined();
  });

  it('gives the record of a large one, which the API hands to the worker', async () => {
    const record = { id: 'e-1', kind: 'domains', state: 'pending', rows: 0, createdAt: '2026-12-26T10:00:00Z' };
    vi.spyOn(apiClient, 'post').mockResolvedValue({ status: 202, data: new Blob([JSON.stringify(record)]) });

    const answer = await requestExport('domains', {});

    expect(answer.file).toBeUndefined();
    expect(answer.export).toEqual(record);
  });

  it('reads an export and fetches its file', async () => {
    const get = vi
      .spyOn(apiClient, 'get')
      .mockResolvedValueOnce({ data: { id: 'e-1', state: 'running', rows: 4000 } })
      .mockResolvedValueOnce({ data: new Blob(['x']) });

    expect((await getExport('e-1')).rows).toBe(4000);
    await getExportFile('e-1');

    expect(get).toHaveBeenNthCalledWith(1, '/exports/e-1');
    expect(get).toHaveBeenNthCalledWith(2, '/exports/e-1/file', { responseType: 'blob' });
  });

  it('names a file after the list and the time', () => {
    expect(exportFileName('registrars', new Date('2026-12-26T10:05:09Z'))).toBe('registrars-20261226-100509.csv');
  });
});
