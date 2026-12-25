import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useAllTLDs } from '../useTLDs';
import { tldsApi } from '@/lib/api/tlds';

vi.mock('@/lib/api/tlds', () => ({ tldsApi: { list: vi.fn() } }));

const wrapper = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    {children}
  </QueryClientProvider>
);

describe('useAllTLDs', () => {
  beforeEach(() => vi.clearAllMocks());

  it('follows the cursor to the last page', async () => {
    vi.mocked(tldsApi.list)
      .mockResolvedValueOnce({ Data: [{ Name: 'a' }], Meta: { PageCursor: 'c1' } } as any)
      .mockResolvedValueOnce({ Data: [{ Name: 'b' }], Meta: { PageCursor: '' } } as any);

    const { result } = renderHook(() => useAllTLDs(), { wrapper });

    await waitFor(() => expect(result.current.data).toBeDefined());
    expect(result.current.data?.tlds.map((t) => t.Name)).toEqual(['a', 'b']);
    expect(result.current.data?.complete).toBe(true);
    expect(vi.mocked(tldsApi.list).mock.calls[1][0]).toMatchObject({ pagesize: 1000, cursor: 'c1' });
  });
});
