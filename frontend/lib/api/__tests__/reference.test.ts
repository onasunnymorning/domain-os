import { beforeEach, describe, expect, it, vi } from 'vitest';
import { apiClient } from '../client';
import { referenceApi } from '../reference';

vi.mock('../client', () => ({
  apiClient: {
    get: vi.fn(),
    post: vi.fn(),
  },
}));

const get = vi.mocked(apiClient.get);
const post = vi.mocked(apiClient.post);

describe('referenceApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('reads a registrar suggestion and asks for a lookup, forced only when told to', async () => {
    get.mockResolvedValue({ data: { known: true } });
    await expect(referenceApi.suggestRegistrar(81)).resolves.toEqual({ known: true });
    expect(get).toHaveBeenCalledWith('/reference/registrars/81/suggestion');

    post.mockResolvedValue({ data: { gurId: 81, outcome: 'started' } });
    await expect(referenceApi.requestRegistrarLookup(81)).resolves.toEqual({ gurId: 81, outcome: 'started' });
    expect(post).toHaveBeenLastCalledWith('/reference/registrars/81/lookup', undefined, undefined);
    await referenceApi.requestRegistrarLookup(81, true);
    expect(post).toHaveBeenLastCalledWith('/reference/registrars/81/lookup', undefined, { params: { force: 'true' } });
  });

  it('reads the sources out of the status envelope', async () => {
    get.mockResolvedValue({ data: { sources: [{ source: 'icann-gtlds', enabled: true, stored: null }] } });
    await expect(referenceApi.status()).resolves.toEqual([{ source: 'icann-gtlds', enabled: true, stored: null }]);
    expect(get).toHaveBeenCalledWith('/reference');
  });

  it('escapes the TLD name in the lookup path', async () => {
    get.mockResolvedValue({ data: { name: 'xn--3ds443g', gtldContract: null, icannGtlds: null } });
    await referenceApi.lookupTLD('在线');
    expect(get).toHaveBeenCalledWith('/reference/tlds/%E5%9C%A8%E7%BA%BF');
  });

  it('passes the search and page to the operator search and never returns a missing list', async () => {
    get.mockResolvedValue({ data: { Meta: { PageSize: 5 } } });
    const page = await referenceApi.searchOperators({ search: 'veri', pagesize: 5 });
    expect(get).toHaveBeenCalledWith('/reference/operators', { params: { search: 'veri', pagesize: 5 } });
    expect(page.Data).toEqual([]);
  });

  it('returns the result of a refresh', async () => {
    const result = { startedAt: 'a', completedAt: 'b', sources: [{ source: 'icann-gtlds', outcome: 'refreshed' }] };
    post.mockResolvedValue({ data: result });
    await expect(referenceApi.refresh()).resolves.toEqual(result);
    expect(post).toHaveBeenCalledWith('/reference/refresh');
  });

  it('returns the per-source result when a source failed (502), so the caller can say which', async () => {
    const result = { startedAt: 'a', completedAt: 'b', sources: [{ source: 'icann-gtlds', outcome: 'failed', error: 'timeout' }] };
    post.mockRejectedValue({ response: { status: 502, data: { error: 'icann-gtlds: timeout', result } } });
    await expect(referenceApi.refresh()).resolves.toEqual(result);
  });

  it('still throws when the refresh was refused', async () => {
    const refused = { response: { status: 403, data: { error: 'this action requires the registry:policy:admin permission' } } };
    post.mockRejectedValue(refused);
    await expect(referenceApi.refresh()).rejects.toBe(refused);
  });

  it('uploads the applications export as a multipart form, under the field the API reads', async () => {
    const result = { source: 'icann-gtld-applications', stored: 2783, rejected: 0, problems: [], status: null };
    post.mockResolvedValue({ data: result });
    const file = new File(['Priority,Primary String'], 'gtld-applications.csv', { type: 'text/csv' });

    await expect(referenceApi.uploadGTLDApplications(file)).resolves.toEqual(result);

    const [path, body, config] = post.mock.calls[0];
    expect(path).toBe('/reference/gtld-applications');
    expect(body).toBeInstanceOf(FormData);
    expect((body as FormData).get('file')).toBe(file);
    expect(config).toEqual({ headers: { 'Content-Type': 'multipart/form-data' } });
  });

  it('lets a refused upload reach the caller with the API\'s reason', async () => {
    const refused = { response: { status: 400, data: { error: 'the uploaded reference data file has no header row' } } };
    post.mockRejectedValue(refused);
    await expect(referenceApi.uploadGTLDApplications(new File(['x'], 'x.csv'))).rejects.toBe(refused);
  });
});
