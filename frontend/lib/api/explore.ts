import { getExploreApiUrl } from '@/lib/env';

/**
 * The client of Explore's public API (docs/adr/0029-public-explore-surface.md,
 * "The public read service"): six GET routes under /public/v1/explore, served
 * by cmd/api/explore, a different binary from the admin API.
 *
 * The types are the response types of internal/interface/rest/public/dto.go,
 * field for field. A field marked optional is one that file writes with
 * `omitempty`; lists are never null.
 *
 * Three rules this file keeps, each for a reason outside it:
 *
 * - It does not go through lib/api/client.ts. That client attaches the
 *   signed-in user's token and logs the address of a failed request; Explore
 *   takes no token, and the address of a search holds what was typed.
 * - Nothing here logs, and no error carries the address or the search: an
 *   error has the status, the API's code and the API's own sentence.
 * - Nothing here calculates. Every share, rank and total is the API's, from
 *   entities.NewExploreComparison; the pages show them as received.
 */

export const EXPLORE_API_PREFIX = '/public/v1/explore';

/** Months are "YYYY-MM"; times are RFC 3339 in UTC. */
export type ExploreMonth = string;

export interface ExploreApplication {
  applicationId: string;
  string: string;
  uLabel?: string;
  applicant: string;
  /** Absent for an application a search does not find (deactivated, replacement string). */
  applicantSlug?: string;
  type?: string;
  status: string;
  processingStage?: string;
}

export interface ExploreTLD {
  name: string;
  uLabel?: string;
  registryOperator?: string;
  registryOperatorSlug?: string;
  contractSignedOn?: string;
  delegatedOn?: string;
  removedOn?: string;
  contractTerminated: boolean;
}

export interface ExploreRegistrar {
  ianaId: number;
  name: string;
  status: string;
}

/** How a search result matched, in the order results are returned. */
export type ExploreMatch = 'application_id' | 'iana_id' | 'label' | 'prefix' | 'substring';

export type ExploreSearchGroup = 'applications' | 'tlds' | 'applicants' | 'operators' | 'registrars';

export interface ExploreOrganisationHit {
  name: string;
  slug: string;
  match: ExploreMatch;
}

export interface ExploreSearchResponse {
  applications: { application: ExploreApplication; match: ExploreMatch }[];
  tlds: { tld: ExploreTLD; match: ExploreMatch }[];
  applicants: ExploreOrganisationHit[];
  operators: ExploreOrganisationHit[];
  registrars: { registrar: ExploreRegistrar; match: ExploreMatch }[];
  /** The groups that have more results than were returned. */
  more: ExploreSearchGroup[];
}

export interface ExploreObservation {
  string: string;
  uLabel?: string;
  applicant: string;
  type?: string;
  status: string;
  processingStage?: string;
  observedAt: string;
  lastObservedAt: string;
}

export interface ExplorePeer {
  tld: ExploreTLD;
  matching: string[];
  differences: string[];
  /** Whether a person reviewed the link. */
  reviewed: boolean;
  /** A link of this application, or of its string. */
  basis: 'application' | 'string';
  latestMonth?: ExploreMonth;
}

export interface ExploreApplicationResponse {
  application: ExploreApplication;
  /** False when the stored list no longer has the application: it is then as last observed. */
  listed: boolean;
  listAsOf?: string;
  observations: ExploreObservation[];
  sameString: ExploreApplication[];
  peers: ExplorePeer[];
  /** What to ask the comparison for; absent with no peers or no common month. */
  comparison?: { tlds: string[]; month: ExploreMonth };
}

/** The file a reported number came from. */
export interface ExploreSource {
  fileVersion: number;
  sourceUrl: string;
  retrievedAt: string;
  publishedAt?: string;
}

/** A share with the two counts it is made of. basisPoints and percent are absent, not 0, when unavailable. */
export interface ExploreShare {
  available: boolean;
  numerator: number;
  denominator: number;
  basisPoints?: number;
  /** As the API writes it: "14.83%". */
  percent?: string;
}

/** What is stored for a TLD in the month asked for, when the answer is not complete. */
export type ExploreCoverageState = 'published' | 'not_published' | 'quarantined' | 'withdrawn' | 'unknown_tld' | '';

export interface ExploreCoverage {
  tld: string;
  /** Months with a published report, oldest first. */
  months: ExploreMonth[];
  latest?: ExploreMonth;
  state?: ExploreCoverageState;
  /** Complete answers only, with the four counts below. */
  source?: ExploreSource;
  reportedTotal?: number;
  sponsoredDomains?: number;
  sponsoringRegistrars?: number;
  excludedDomains?: number;
}

export interface ExploreComparisonRow {
  rank: number;
  ianaId: number;
  name: string;
  nameBasis: 'directory' | 'directory_other_time' | 'reported';
  reportedName: string;
  /** By TLD. `reported: false` is a registrar the TLD's report does not list, not a reported zero. */
  perTld: Record<string, { domains: number; reported: boolean }>;
  combined: number;
  share: ExploreShare;
  peerCoverage: { covered: number; selected: number; label: string };
}

export type ExploreRowClass = 'sponsor' | 'registry' | 'test' | 'monitoring' | 'unidentified';

export interface ExploreTotals {
  sponsoredDomains: number;
  sponsoringRegistrars: number;
  topFiveShare: ExploreShare;
  topFiveCount: number;
  topFiveDomains: number;
}

export interface ExploreReconciliation {
  reportedTotal: number;
  eligible: number;
  excluded: number;
  reconciles: boolean;
}

export interface ExploreComparisonComplete {
  status: 'complete';
  selection: string[];
  month: ExploreMonth;
  method: string;
  coverage: ExploreCoverage[];
  totals: ExploreTotals;
  rows: ExploreComparisonRow[];
  /** Only on a TLD page's `leading`. */
  moreRows?: boolean;
  excluded: { class: ExploreRowClass; domains: number; rows: number }[];
  reconciliation: ExploreReconciliation;
}

/** The month asked for is not published for every TLD, and another month is. No numbers. */
export interface ExploreComparisonMonthChange {
  status: 'month_change_required';
  selection: string[];
  requestedMonth: ExploreMonth;
  commonMonth: ExploreMonth;
  coverage: ExploreCoverage[];
}

export type ExploreUnavailableReason =
  | 'unknown_tld'
  | 'quarantined'
  | 'withdrawn'
  | 'not_yet_published'
  | 'no_common_month';

/** No month can be compared for the selection. No numbers. */
export interface ExploreComparisonUnavailable {
  status: 'unavailable';
  selection: string[];
  requestedMonth?: ExploreMonth;
  reason: ExploreUnavailableReason;
  coverage: ExploreCoverage[];
}

export type ExploreComparisonResponse =
  | ExploreComparisonComplete
  | ExploreComparisonMonthChange
  | ExploreComparisonUnavailable;

export interface ExploreTLDResponse {
  tld: ExploreTLD;
  /** The organisation IANA's root data names. Not the registry operator. */
  ianaManager?: string;
  months: ExploreMonth[];
  latestMonth?: ExploreMonth;
  /** This TLD alone for its latest month, cut to its first registrars. */
  leading?: ExploreComparisonResponse;
  applications: ExploreApplication[];
}

export interface ExploreOrganisationResponse {
  name: string;
  slug: string;
  applications: { application: ExploreApplication; role: 'applicant' }[];
  moreApplications: boolean;
  tlds: { tld: ExploreTLD; role: 'registry_operator' }[];
  moreTlds: boolean;
}

export interface ExploreRegistrarResponse {
  registrar: ExploreRegistrar;
  names: { name: string; status: string; firstSeen: string; lastSeen: string }[];
  /** Each row is from that TLD's own latest month: the counts are not to be added up. */
  tlds: {
    tld: string;
    month: ExploreMonth;
    domains: number;
    class: ExploreRowClass;
    reportedName: string;
    source: ExploreSource;
  }[];
  moreTlds: boolean;
  relatedApplications: { application: ExploreApplication; peers: string[] }[];
}

/** The codes the API answers with, plus three for answers that never arrived or were not the API's. */
export type ExploreErrorCode =
  | 'invalid_search'
  | 'invalid_selection'
  | 'invalid_month'
  | 'invalid_request'
  | 'not_found'
  | 'method_not_allowed'
  | 'rate_limited'
  | 'internal'
  | 'timeout'
  /** No answer: the service is down, unreachable, or refused this origin. */
  | 'unreachable'
  /** NEXT_PUBLIC_EXPLORE_API_URL is not set for this installation. */
  | 'not_configured'
  /** An answer that is not the API's JSON. */
  | 'unexpected';

/**
 * A request Explore's API did not answer with a 200. The message is the
 * API's own sentence or a fixed one from this file: never the address, so an
 * error that reaches a log or an error report cannot carry a search.
 */
export class ExploreApiError extends Error {
  readonly status: number;
  readonly code: ExploreErrorCode;
  /** Seconds to wait, from Retry-After on a 429. Absent when the browser was not shown the header. */
  readonly retryAfterSeconds?: number;

  constructor(status: number, code: ExploreErrorCode, message: string, retryAfterSeconds?: number) {
    super(message);
    this.name = 'ExploreApiError';
    this.status = status;
    this.code = code;
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

export function isExploreApiError(error: unknown): error is ExploreApiError {
  return error instanceof ExploreApiError;
}

/** Retry-After as whole seconds. The API writes seconds; an HTTP date is not read. */
function retryAfter(headers: Headers): number | undefined {
  const value = headers.get('Retry-After');
  if (!value || !/^\d+$/.test(value.trim())) return undefined;
  const seconds = Number(value.trim());
  return seconds > 0 ? seconds : undefined;
}

async function get<T>(path: string, params?: Record<string, string | undefined>, signal?: AbortSignal): Promise<T> {
  const base = getExploreApiUrl();
  if (!base) {
    throw new ExploreApiError(0, 'not_configured', 'Explore is not set up for this installation.');
  }
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params ?? {})) {
    if (value !== undefined && value !== '') query.set(key, value);
  }
  const text = query.toString();
  const url = `${base.replace(/\/+$/, '')}${EXPLORE_API_PREFIX}${path}${text ? `?${text}` : ''}`;

  let response: Response;
  try {
    // No credentials and no referrer: the API takes neither, and a page
    // address is nothing it needs to see.
    response = await fetch(url, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      credentials: 'omit',
      referrerPolicy: 'no-referrer',
      signal,
    });
  } catch (cause) {
    // A cancelled request is not a failure of the service.
    if (cause instanceof DOMException && cause.name === 'AbortError') throw cause;
    throw new ExploreApiError(0, 'unreachable', 'The Explore service did not answer.');
  }

  let body: unknown;
  try {
    body = await response.json();
  } catch {
    body = undefined;
  }

  if (!response.ok) {
    const error = (body as { error?: { code?: string; message?: string } } | undefined)?.error;
    if (error?.code && error.message) {
      throw new ExploreApiError(
        response.status,
        error.code as ExploreErrorCode,
        error.message,
        response.status === 429 ? retryAfter(response.headers) : undefined
      );
    }
    throw new ExploreApiError(
      response.status,
      response.status === 429 ? 'rate_limited' : 'unexpected',
      response.status === 429 ? 'Too many requests.' : 'The Explore service gave an answer that could not be read.',
      response.status === 429 ? retryAfter(response.headers) : undefined
    );
  }
  if (body === undefined || body === null || typeof body !== 'object') {
    throw new ExploreApiError(response.status, 'unexpected', 'The Explore service gave an answer that could not be read.');
  }
  return body as T;
}

export const exploreApi = {
  /** Typed result groups for 2 to 64 characters (one digit alone is an IANA ID). */
  search: (q: string, signal?: AbortSignal) => get<ExploreSearchResponse>('/search', { q }, signal),

  /** `id` is ICANN's application ID in capitals, as a search result gives it. */
  application: (id: string, signal?: AbortSignal) =>
    get<ExploreApplicationResponse>(`/applications/${encodeURIComponent(id)}`, undefined, signal),

  /** A-label or U-label, with or without the dot. */
  tld: (name: string, signal?: AbortSignal) =>
    get<ExploreTLDResponse>(`/tlds/${encodeURIComponent(name)}`, undefined, signal),

  /** `slug` comes from applicantSlug, registryOperatorSlug or a search hit. */
  organisation: (slug: string, signal?: AbortSignal) =>
    get<ExploreOrganisationResponse>(`/organisations/${encodeURIComponent(slug)}`, undefined, signal),

  registrar: (ianaId: number, signal?: AbortSignal) =>
    get<ExploreRegistrarResponse>(`/registrars/${encodeURIComponent(String(ianaId))}`, undefined, signal),

  /**
   * One to five TLDs in the order given. Without a month the API answers for
   * the latest month every selected TLD has published. A month that cannot be
   * compared is a 200 with a status, not an error.
   */
  comparison: (tlds: string[], month?: ExploreMonth, signal?: AbortSignal) =>
    get<ExploreComparisonResponse>('/comparison', { tlds: tlds.join(','), month }, signal),
};
