'use client';

import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { isAxiosError } from 'axios';
import { getPortfolioAnalytics, type PortfolioAnalytics } from '@/lib/api/analytics';
import {
  comparisonWindow,
  windowFor,
  type CompareId,
  type PeriodId,
  type Window,
} from '@/lib/portfolio/periods';

export const portfolioAnalyticsKeys = {
  all: ['portfolio-analytics'] as const,
  window: (tld: string | null, w: Window) =>
    ['portfolio-analytics', tld ?? '', w.from.toISOString(), w.to.toISOString(), w.bucket] as const,
};

function useWindow(tld: string | null, window: Window | null) {
  return useQuery<PortfolioAnalytics>({
    queryKey: window ? portfolioAnalyticsKeys.window(tld, window) : portfolioAnalyticsKeys.all,
    queryFn: () =>
      getPortfolioAnalytics({
        tld: tld ?? undefined,
        from: window!.from.toISOString(),
        to: window!.to.toISOString(),
        bucket: window!.bucket,
      }),
    enabled: window !== null,
    staleTime: 60_000,
    // A refusal (bad window, missing permission) will not get better by asking again.
    retry: (count, error) => !isRefusal(error) && count < 2,
  });
}

function isRefusal(error: unknown): boolean {
  const status = isAxiosError(error) ? error.response?.status : undefined;
  return status !== undefined && status >= 400 && status < 500;
}

/**
 * Why the numbers could not be read, in words for the person looking at the
 * page. The API's own message is used when it sent one: it names the missing
 * permission.
 */
export function analyticsErrorMessage(error: unknown): string {
  if (isAxiosError(error)) {
    const fromAPI = (error.response?.data as { error?: string } | undefined)?.error;
    if (fromAPI) return fromAPI;
    if (!error.response) return 'The registry API did not answer.';
  }
  return 'The portfolio figures could not be read.';
}

/**
 * Portfolio movement for a period, with the same figures for the period it is
 * compared with. The two are separate requests: the comparison arriving late,
 * or failing, never holds back the current figures.
 */
export function usePortfolioAnalytics(tld: string | null, period: PeriodId, compare: CompareId) {
  // The window depends on today's date. Computed once per mount and per
  // change of period, so the query key is stable between renders.
  const window = useMemo(() => windowFor(period), [period]);
  const baseline = useMemo(() => comparisonWindow(window, compare), [window, compare]);

  const current = useWindow(tld, window);
  const previous = useWindow(tld, baseline);

  return {
    window,
    baseline,
    data: current.data,
    previous: baseline ? previous.data : undefined,
    isLoading: current.isLoading,
    isError: current.isError,
    error: current.error,
    errorMessage: current.isError ? analyticsErrorMessage(current.error) : null,
    refetch: current.refetch,
  };
}
