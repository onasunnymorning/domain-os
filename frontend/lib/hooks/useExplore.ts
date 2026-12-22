import { useQuery } from '@tanstack/react-query';
import { exploreApi } from '@/lib/api/explore';
import { isSearchable, searchText } from '@/lib/explore/search';

// The API marks profiles and comparisons as good for five minutes
// (EXPLORE_CACHE_MAX_AGE); the page keeps them as long.
const EXPLORE_STALE_MS = 5 * 60 * 1000;

/**
 * Nothing here is retried by itself. A refused request (a 400, a 429 with its
 * wait) must be shown, not repeated, and each page offers its own way to try
 * again.
 */

/** Typed result groups for what was typed. Asks nothing until the text can be searched. */
export function useExploreSearch(typed: string) {
  const q = searchText(typed);
  return useQuery({
    // The text is in the key, so it stays in this tab's memory until the
    // entry is collected; it is not persisted anywhere.
    queryKey: ['explore', 'search', q],
    queryFn: ({ signal }) => exploreApi.search(q, signal),
    enabled: isSearchable(q),
    staleTime: 60 * 1000,
    gcTime: 60 * 1000,
    retry: false,
  });
}

export function useExploreApplication(id: string | undefined) {
  return useQuery({
    queryKey: ['explore', 'application', id],
    queryFn: ({ signal }) => exploreApi.application(id as string, signal),
    enabled: !!id,
    staleTime: EXPLORE_STALE_MS,
    retry: false,
  });
}

/** The cache entry of a comparison: the selection in order, and the month or null for "the latest they share". */
export function exploreComparisonKey(tlds: string[], month?: string) {
  return ['explore', 'comparison', tlds, month ?? null] as const;
}

/** The comparison of `tlds` in that order, for `month` or the latest month they share. */
export function useExploreComparison(tlds: string[], month?: string, enabled: boolean = true) {
  return useQuery({
    queryKey: exploreComparisonKey(tlds, month),
    queryFn: ({ signal }) => exploreApi.comparison(tlds, month, signal),
    enabled: enabled && tlds.length > 0,
    staleTime: EXPLORE_STALE_MS,
    retry: false,
  });
}
