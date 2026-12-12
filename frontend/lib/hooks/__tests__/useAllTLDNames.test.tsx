import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useAllTLDNames } from '../useTLDs';
import { tldsApi } from '@/lib/api/tlds';

vi.mock('@/lib/api/tlds', () => ({ tldsApi: { list: vi.fn() } }));

const wrapper = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
);

describe('useAllTLDNames', () => {
  beforeEach(() => vi.clearAllMocks());

  it('follows the cursor to the last page', async () => {
    vi.mocked(tldsApi.list)
      .mockResolvedValueOnce({ Data: [{ Name: 'net' }, { Name: 'com' }], Meta: { PageCursor: 'bmV0' } } as any)
      .mockResolvedValueOnce({ Data: [{ Name: 'org' }], Meta: { PageCursor: '' } } as any);
    const { result } = renderHook(() => useAllTLDNames(), { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(['com', 'net', 'org']));
    expect(vi.mocked(tldsApi.list).mock.calls).toEqual([[{ pagesize: 1000, cursor: undefined, counts: false }], [{ pagesize: 1000, cursor: 'bmV0', counts: false }]]);
  });
});
