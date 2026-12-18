import { apiClient } from './client';

/**
 * What happened to a set of domains over a window, and how many were under
 * management when it closed. A domain counts as deleted when it is purged.
 */
export interface Movement {
  registrations: number;
  deletions: number;
  net_adds: number;
  domains_under_management: number;
}

export interface TLDMovement extends Movement {
  tld: string;
  active_registrars: number;
}

/** One registrar's domains in one TLD. */
export interface RegistrarMovement extends Movement {
  tld: string;
  registrar_clid: string;
}

/** One point of the series; domains under management is the count at its end. */
export interface MovementBucket extends Movement {
  start: string;
}

export type AnalyticsBucket = 'day' | 'month';

export interface PortfolioAnalytics {
  from: string;
  to: string;
  bucket: AnalyticsBucket;
  tld?: string;
  totals: Movement;
  active_registrars: number;
  tlds: TLDMovement[];
  registrars: RegistrarMovement[];
  series: MovementBucket[];
}

export interface PortfolioAnalyticsParams {
  /** Narrow to one TLD; leave out for the whole portfolio. */
  tld?: string;
  /** Start of the window, included. ISO 8601. */
  from: string;
  /** End of the window, not included. ISO 8601. */
  to: string;
  bucket: AnalyticsBucket;
}

/** Portfolio movement over the window [from, to). */
export async function getPortfolioAnalytics(
  params: PortfolioAnalyticsParams
): Promise<PortfolioAnalytics> {
  const { data } = await apiClient.get('/analytics/portfolio', { params });
  return data;
}
