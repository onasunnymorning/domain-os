import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ExploreApiError, exploreApi } from '../explore';
import {
  DEMO_APPLICATION_ID,
  applicationAccounting,
  comparisonAugust,
  comparisonMonthChange,
  comparisonUnavailable,
  searchForAccounting,
} from './fixtures/explore';

const API = 'https://explore.test';

function answer(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } });
}

const fetchMock = vi.fn();

async function refusal(run: () => Promise<unknown>): Promise<ExploreApiError> {
  try {
    await run();
  } catch (error) {
    expect(error).toBeInstanceOf(ExploreApiError);
    return error as ExploreApiError;
  }
  throw new Error('the request was answered');
}

describe('exploreApi', () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
    vi.stubEnv('NEXT_PUBLIC_EXPLORE_API_URL', `${API}/`);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it('asks the six routes under the public prefix', async () => {
    fetchMock.mockImplementation(async () => answer({}));
    await exploreApi.search('.accounting');
    await exploreApi.application(DEMO_APPLICATION_ID);
    await exploreApi.tld('在线');
    await exploreApi.organisation('glass-emotion-llc-aae6e08038');
    await exploreApi.registrar(472);
    await exploreApi.comparison(['accountants', 'accountant'], '2026-08');

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      `${API}/public/v1/explore/search?q=.accounting`,
      `${API}/public/v1/explore/applications/GEL2647T-T42189`,
      `${API}/public/v1/explore/tlds/%E5%9C%A8%E7%BA%BF`,
      `${API}/public/v1/explore/organisations/glass-emotion-llc-aae6e08038`,
      `${API}/public/v1/explore/registrars/472`,
      `${API}/public/v1/explore/comparison?tlds=accountants%2Caccountant&month=2026-08`,
    ]);
  });

  it('sends no token, no cookie and no referrer, and only reads', async () => {
    localStorage.setItem('auth_token', 'a-signed-in-users-token');
    vi.stubEnv('NEXT_PUBLIC_API_TOKEN', 'devtoken');
    fetchMock.mockResolvedValue(answer(searchForAccounting));

    await exploreApi.search('accounting');

    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.method).toBe('GET');
    expect(init.credentials).toBe('omit');
    expect(init.referrerPolicy).toBe('no-referrer');
    expect(init.headers).toEqual({ Accept: 'application/json' });
    localStorage.removeItem('auth_token');
  });

  it('leaves the month out when none is asked for, so the API chooses the latest shared month', async () => {
    fetchMock.mockResolvedValue(answer(comparisonAugust));
    await exploreApi.comparison(['accountant', 'accountants']);
    expect(fetchMock.mock.calls[0][0]).toBe(`${API}/public/v1/explore/comparison?tlds=accountant%2Caccountants`);
  });

  it('returns the answers as the API wrote them', async () => {
    fetchMock.mockResolvedValueOnce(answer(searchForAccounting));
    await expect(exploreApi.search('accounting')).resolves.toEqual(searchForAccounting);

    fetchMock.mockResolvedValueOnce(answer(applicationAccounting));
    const application = await exploreApi.application(DEMO_APPLICATION_ID);
    expect(application.application.applicant).toBe('Glass Emotion, LLC');
    expect(application.comparison).toEqual({ tlds: ['accountant', 'accountants'], month: '2026-08' });

    fetchMock.mockResolvedValueOnce(answer(comparisonAugust));
    const comparison = await exploreApi.comparison(['accountant', 'accountants'], '2026-08');
    expect(comparison.status).toBe('complete');
    if (comparison.status !== 'complete') return;
    expect(comparison.reconciliation).toEqual({ reportedTotal: 3428, eligible: 3325, excluded: 103, reconciles: true });
    expect(comparison.rows[0]).toMatchObject({ rank: 1, ianaId: 146, combined: 493, share: { percent: '14.83%' } });
  });

  it('gives a month that cannot be compared as an answer, not as an error', async () => {
    fetchMock.mockResolvedValueOnce(answer(comparisonMonthChange));
    await expect(exploreApi.comparison(['accountant', 'accountants'], '2026-09')).resolves.toMatchObject({
      status: 'month_change_required',
      requestedMonth: '2026-09',
      commonMonth: '2026-08',
    });

    fetchMock.mockResolvedValueOnce(answer(comparisonUnavailable));
    await expect(exploreApi.comparison(['accountants', 'nosuchtld'])).resolves.toMatchObject({
      status: 'unavailable',
      reason: 'unknown_tld',
    });
  });

  it("carries the API's code and sentence on a refusal", async () => {
    fetchMock.mockResolvedValue(answer({ error: { code: 'invalid_search', message: 'a search has 2 to 64 characters' } }, 400));
    const error = await refusal(() => exploreApi.search('a'));
    expect(error).toMatchObject({ status: 400, code: 'invalid_search', message: 'a search has 2 to 64 characters' });
  });

  it('reads how long to wait from Retry-After on a 429', async () => {
    fetchMock.mockResolvedValue(
      answer({ error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 7s' } }, 429, { 'Retry-After': '7' })
    );
    const error = await refusal(() => exploreApi.search('accounting'));
    expect(error).toMatchObject({ status: 429, code: 'rate_limited', retryAfterSeconds: 7 });
  });

  it('still says rate limited when the browser is not shown Retry-After', async () => {
    fetchMock.mockResolvedValue(answer({ error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 7s' } }, 429));
    const error = await refusal(() => exploreApi.search('accounting'));
    expect(error.code).toBe('rate_limited');
    expect(error.retryAfterSeconds).toBeUndefined();
  });

  it('tells no answer from a refusal, and an unreadable answer from both', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    expect(await refusal(() => exploreApi.search('accounting'))).toMatchObject({ status: 0, code: 'unreachable' });

    fetchMock.mockResolvedValueOnce(new Response('<html>Bad Gateway</html>', { status: 502 }));
    expect(await refusal(() => exploreApi.search('accounting'))).toMatchObject({ status: 502, code: 'unexpected' });

    fetchMock.mockResolvedValueOnce(new Response('not json', { status: 200 }));
    expect(await refusal(() => exploreApi.search('accounting'))).toMatchObject({ status: 200, code: 'unexpected' });
  });

  it('lets a cancelled request through as a cancellation', async () => {
    fetchMock.mockRejectedValue(new DOMException('The operation was aborted.', 'AbortError'));
    await expect(exploreApi.search('accounting')).rejects.toMatchObject({ name: 'AbortError' });
  });

  it('asks nothing when the installation has no Explore API', async () => {
    vi.stubEnv('NEXT_PUBLIC_EXPLORE_API_URL', '');
    const error = await refusal(() => exploreApi.search('accounting'));
    expect(error.code).toBe('not_configured');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('never puts what was searched for into an error or the console', async () => {
    const typed = 'zebra-secret-brand';
    const spies = (['log', 'info', 'warn', 'error', 'debug'] as const).map((level) =>
      vi.spyOn(console, level).mockImplementation(() => {})
    );

    const failures = [
      () => fetchMock.mockRejectedValueOnce(new TypeError(`Failed to fetch ${API}/public/v1/explore/search?q=${typed}`)),
      () => fetchMock.mockResolvedValueOnce(new Response(`no route for q=${typed}`, { status: 500 })),
      () => fetchMock.mockResolvedValueOnce(answer({ error: { code: 'internal', message: 'internal error' } }, 500)),
      () => fetchMock.mockResolvedValueOnce(answer({ error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 1s' } }, 429)),
    ];
    for (const fail of failures) {
      fail();
      const error = await refusal(() => exploreApi.search(typed));
      expect(`${error.message} ${error.stack} ${JSON.stringify(error)}`).not.toContain(typed);
    }
    for (const spy of spies) {
      expect(spy).not.toHaveBeenCalled();
      spy.mockRestore();
    }
  });
});
