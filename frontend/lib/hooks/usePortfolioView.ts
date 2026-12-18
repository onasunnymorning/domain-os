'use client';

import { useCallback, useMemo } from 'react';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import {
  DEFAULT_COMPARE,
  DEFAULT_PERIOD,
  isCompareId,
  isPeriodId,
  type CompareId,
  type PeriodId,
} from '@/lib/portfolio/periods';

export interface PortfolioView {
  /** The TLD the view is narrowed to, without its dot; null for the portfolio. */
  tld: string | null;
  period: PeriodId;
  compare: CompareId;
}

/**
 * The query string for a view. Defaults are left out, so the plain address is
 * the default view and a shared link stays short.
 */
export function viewQuery(view: PortfolioView): string {
  const params = new URLSearchParams();
  if (view.tld) params.set('tld', view.tld);
  if (view.period !== DEFAULT_PERIOD) params.set('period', view.period);
  if (view.compare !== DEFAULT_COMPARE) params.set('compare', view.compare);
  const q = params.toString();
  return q ? `?${q}` : '';
}

/** Reads a view from a query string. Anything unknown falls back to the default. */
export function viewFromParams(params: { get(name: string): string | null }): PortfolioView {
  const tld = (params.get('tld') ?? '').trim().toLowerCase().replace(/^\./, '');
  const period = params.get('period');
  const compare = params.get('compare');
  return {
    tld: tld || null,
    period: isPeriodId(period) ? period : DEFAULT_PERIOD,
    compare: isCompareId(compare) ? compare : DEFAULT_COMPARE,
  };
}

/**
 * The view of the operator workspace — which TLD, which period, compared with
 * what — kept in the address.
 *
 * That is what makes the period survive a drill-down and the way back: every
 * link between operator views is built with `hrefFor`, which carries the view
 * along, and the browser's back button restores whatever address it had.
 */
export function usePortfolioView() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const view = useMemo(() => viewFromParams(searchParams), [searchParams]);

  /** Change part of the view in place. Not a new history entry per filter. */
  const setView = useCallback(
    (change: Partial<PortfolioView>) => {
      router.replace(`${pathname}${viewQuery({ ...view, ...change })}`, { scroll: false });
    },
    [router, pathname, view]
  );

  /** The address of an operator view with this view (or a changed one) carried along. */
  const hrefFor = useCallback(
    (path: string, change: Partial<PortfolioView> = {}) =>
      `${path}${viewQuery({ ...view, ...change })}`,
    [view]
  );

  return { view, setView, hrefFor, href: `${pathname}${viewQuery(view)}` };
}
