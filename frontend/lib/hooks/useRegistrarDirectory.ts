'use client';

import { useMemo } from 'react';
import { usePortfolioAnalytics } from '@/lib/hooks/usePortfolioAnalytics';
import { useRegistrars } from '@/lib/hooks/useRegistrars';
import { buildRegistrarRows } from '@/lib/portfolio/registrarDirectory';

/** The directory lists one page of registrars; more than this needs paging first. */
export const REGISTRAR_DIRECTORY_LIMIT = 1000;

/**
 * Everything the Registrars directory shows, joined into rows: the registrar
 * list with its counts and accreditations, and the last 30 days of movement.
 * The list decides when the page can draw; the movement fills its column in
 * afterwards, and failing does not take the list away. Narrowed to a TLD, the
 * figures are that TLD's alone.
 */
export function useRegistrarDirectory(tld = '') {
  const registrars = useRegistrars({ pagesize: REGISTRAR_DIRECTORY_LIMIT });
  const analytics = usePortfolioAnalytics(null, '30d', 'none');

  const rows = useMemo(
    () => buildRegistrarRows(registrars.data?.Data ?? [], analytics.data, tld),
    [registrars.data, analytics.data, tld]
  );

  return {
    rows,
    isLoading: registrars.isLoading,
    isError: registrars.isError,
    refetch: registrars.refetch,
    /** Why the 30-day figures are missing, when they are. */
    analyticsError: analytics.errorMessage,
    /** True when there are more registrars than the directory lists. */
    truncated: Boolean(registrars.data?.Meta?.PageCursor),
  };
}
