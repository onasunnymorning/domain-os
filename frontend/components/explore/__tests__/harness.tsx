import type { ReactElement } from 'react';
import { useSyncExternalStore } from 'react';
import { act, render } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { vi } from 'vitest';
import { EXPLORE_API_PREFIX } from '@/lib/api/explore';

export const EXPLORE_API = 'https://explore.test';

export interface Answer {
  status?: number;
  body: unknown;
  headers?: Record<string, string>;
}

/**
 * Stands in for the Explore API: `routes` maps a path with its query, as the
 * API would see it after its prefix ("/search?q=accounting"), to an answer.
 * A request for anything else is a 404 in the API's own shape. Returns the
 * mock, whose calls are every address the page asked for.
 */
export function exploreApiAnswers(routes: Record<string, Answer | (() => Answer)>) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const url = new URL(String(input));
    const key = decodeURIComponent(url.pathname.slice(EXPLORE_API_PREFIX.length)) + decodeURIComponent(url.search);
    const route = routes[key];
    const answer =
      typeof route === 'function'
        ? route()
        : (route ?? { status: 404, body: { error: { code: 'not_found', message: 'not found' } } });
    return new Response(JSON.stringify(answer.body), {
      status: answer.status ?? 200,
      headers: { 'Content-Type': 'application/json', ...answer.headers },
    });
  });
  vi.stubGlobal('fetch', fetchMock);
  vi.stubEnv('NEXT_PUBLIC_EXPLORE_API_URL', EXPLORE_API);
  return fetchMock;
}

/** Every address asked of the API so far, as path and query after the prefix. */
export function asked(fetchMock: ReturnType<typeof exploreApiAnswers>): string[] {
  return fetchMock.mock.calls.map(([input]) => {
    const url = new URL(String(input));
    return decodeURIComponent(url.pathname.slice(EXPLORE_API_PREFIX.length)) + decodeURIComponent(url.search);
  });
}

/**
 * A browser's address bar and history for the mocked next/navigation: push
 * adds an entry, replace rewrites the current one, back returns to the one
 * before, and whatever reads the address re-renders when it changes.
 */
export function addressBar(initial: string) {
  const entries = [initial];
  let index = 0;
  const listeners = new Set<() => void>();
  const changed = () => listeners.forEach((listener) => listener());
  const subscribe = (listener: () => void) => {
    listeners.add(listener);
    return () => listeners.delete(listener);
  };
  const current = () => entries[index];

  const router = {
    push: vi.fn((href: string) => {
      entries.splice(index + 1);
      entries.push(href);
      index += 1;
      changed();
    }),
    replace: vi.fn((href: string) => {
      entries[index] = href;
      changed();
    }),
    back: vi.fn(() => {
      if (index > 0) {
        index -= 1;
        changed();
      }
    }),
    prefetch: vi.fn(),
  };

  vi.mocked(useRouter).mockReturnValue(router as unknown as ReturnType<typeof useRouter>);
  vi.mocked(useSearchParams).mockImplementation(() => {
    const address = useSyncExternalStore(subscribe, current);
    return new URLSearchParams(address.split('?')[1] ?? '') as unknown as ReturnType<typeof useSearchParams>;
  });
  vi.mocked(usePathname).mockImplementation(() => useSyncExternalStore(subscribe, current).split('?')[0]);

  return {
    router,
    current,
    entries: () => [...entries],
    /** The browser's back button. */
    back: () => act(() => router.back()),
  };
}

/** Renders with a query cache of its own, as a newly opened window has. */
export function renderExplore(ui: ReactElement) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>);
}
