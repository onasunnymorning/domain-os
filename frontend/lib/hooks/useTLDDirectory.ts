'use client';

import { useMemo } from 'react';
import { useQueries } from '@tanstack/react-query';
import { currentPhaseKey, fetchCurrentPhase } from '@/lib/hooks/useCurrentPhase';
import { usePortfolioAnalytics } from '@/lib/hooks/usePortfolioAnalytics';
import { useTLDs } from '@/lib/hooks/useTLDs';
import { buildTLDRows } from '@/lib/portfolio/tldDirectory';
import type { Phase } from '@/lib/types/phase';

/** The directory lists one page of TLDs; a portfolio larger than this needs paging first. */
export const TLD_DIRECTORY_LIMIT = 1000;

/**
 * Everything the TLDs directory shows, joined into rows: the TLD list with its
 * counts, each TLD's current phase, and the last 30 days of movement.
 *
 * The list decides when the page can draw. Phases and movement arrive
 * afterwards and fill their columns in; neither failing takes the list away.
 */
export function useTLDDirectory() {
  const tlds = useTLDs({ pagesize: TLD_DIRECTORY_LIMIT });
  const analytics = usePortfolioAnalytics(null, '30d', 'none');
  const names = useMemo(() => (tlds.data?.Data ?? []).map((t) => t.Name), [tlds.data]);

  // The list does not carry phases, so each TLD is asked for its own. The key
  // is the one useCurrentPhase uses: the overview's TLD block reads the same
  // answer without asking again.
  const phases = useQueries({
    queries: names.map((name) => ({
      queryKey: currentPhaseKey(name),
      queryFn: () => fetchCurrentPhase(name),
      staleTime: 60_000,
    })),
    combine: (results) => ({
      pending: results.some((r) => r.isLoading),
      data: results.map((r) => r.data),
    }),
  });

  const rows = useMemo(() => {
    const byTLD: Record<string, Phase | null | undefined> = {};
    names.forEach((name, i) => (byTLD[name] = phases.data[i]));
    return buildTLDRows(tlds.data?.Data ?? [], byTLD, analytics.data);
    // `combine` hands back the same object until a phase answer changes.
  }, [tlds.data, names, analytics.data, phases.data]);

  return {
    rows,
    isLoading: tlds.isLoading,
    isError: tlds.isError,
    error: tlds.error,
    refetch: tlds.refetch,
    phasesPending: phases.pending,
    /** Why the 30-day figures are missing, when they are. */
    analyticsError: analytics.errorMessage,
    /** True when the portfolio holds more TLDs than the directory lists. */
    truncated: Boolean(tlds.data?.Meta?.PageCursor),
  };
}
