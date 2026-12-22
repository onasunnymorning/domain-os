import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useRouter } from 'next/navigation';
import {
  searchForAccounting,
  searchForDynadot,
  searchWithNothing,
} from '@/lib/api/__tests__/fixtures/explore';
import type { ExploreSearchResponse } from '@/lib/api/explore';
import { useExploreSearchStore } from '@/lib/stores/useExploreSearchStore';
import { ExploreSearch } from '../ExploreSearch';
import { addressBar, asked, exploreApiAnswers, renderExplore } from './harness';

/** Two organisations applied for the same string, and the string is also a delegated TLD's neighbour. */
const competing: ExploreSearchResponse = {
  applications: [
    {
      application: { applicationId: 'AAA1111B-C22222', string: 'gym', applicant: 'First Gym Registry Ltd', applicantSlug: 'first-gym-1', type: 'New gTLD', status: 'Active' },
      match: 'label',
    },
    {
      application: { applicationId: 'DDD3333E-F44444', string: 'gym', applicant: 'Second Gym Holdings Inc', applicantSlug: 'second-gym-2', type: 'New gTLD', status: 'Active', processingStage: 'String Evaluation Processing' },
      match: 'label',
    },
  ],
  tlds: [
    { tld: { name: 'fitness', registryOperator: 'Binky Moon, LLC', registryOperatorSlug: 'binky-moon-llc-91d9999425', delegatedOn: '2014-06-05T00:00:00Z', contractTerminated: false }, match: 'substring' },
  ],
  applicants: [{ name: 'First Gym Registry Ltd', slug: 'first-gym-1', match: 'prefix' }],
  operators: [{ name: 'Gym Operator Ltd', slug: 'gym-operator-3', match: 'substring' }],
  registrars: [],
  more: [],
};

describe('ExploreSearch', () => {
  beforeEach(() => {
    useExploreSearchStore.setState({ text: '' });
    addressBar('/explore');
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it('offers one box and asks nothing until something is typed', () => {
    const api = exploreApiAnswers({});
    renderExplore(<ExploreSearch />);
    expect(screen.getAllByRole('searchbox')).toHaveLength(1);
    expect(screen.getByRole('search', { name: 'Explore' })).toBeInTheDocument();
    expect(api).not.toHaveBeenCalled();
  });

  it('finds the application for .accounting and links to its page', async () => {
    const api = exploreApiAnswers({ '/search?q=accounting': { body: searchForAccounting } });
    renderExplore(<ExploreSearch />);

    await userEvent.type(screen.getByRole('searchbox'), 'accounting');

    const group = await screen.findByRole('region', { name: 'Applications' });
    const results = within(group).getAllByRole('listitem');
    expect(results).toHaveLength(1);
    expect(results[0]).toHaveTextContent('GEL2647T-T42189');
    expect(results[0]).toHaveTextContent('Glass Emotion, LLC');
    expect(results[0]).toHaveTextContent('Active, String Evaluation Processing');
    expect(within(results[0]).getByRole('link', { name: '.accounting' })).toHaveAttribute(
      'href',
      '/explore/applications/GEL2647T-T42189'
    );
    // Groups the API returned empty are not drawn.
    expect(screen.queryByRole('region', { name: 'Registrars' })).not.toBeInTheDocument();
    // One request, for the finished word: typing is not sent letter by letter.
    expect(asked(api)).toEqual(['/search?q=accounting']);
  });

  it('keeps competing applications as separate results, each with its own ID and applicant', async () => {
    exploreApiAnswers({ '/search?q=gym': { body: competing } });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'gym');

    const applications = within(await screen.findByRole('region', { name: 'Applications' })).getAllByRole('listitem');
    expect(applications).toHaveLength(2);
    expect(applications[0]).toHaveTextContent('AAA1111B-C22222');
    expect(applications[0]).toHaveTextContent('First Gym Registry Ltd');
    expect(applications[1]).toHaveTextContent('DDD3333E-F44444');
    expect(applications[1]).toHaveTextContent('Second Gym Holdings Inc');
    const links = within(screen.getByRole('region', { name: 'Applications' })).getAllByRole('link');
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      '/explore/applications/AAA1111B-C22222',
      '/explore/applications/DDD3333E-F44444',
    ]);
  });

  it('groups results by kind in the order the API returns them', async () => {
    exploreApiAnswers({ '/search?q=gym': { body: competing } });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'gym');

    await screen.findByRole('region', { name: 'Applications' });
    const results = screen.getByRole('region', { name: 'Search results' });
    expect(within(results).getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Applications',
      'Delegated TLDs',
      'Applicants',
      'Registry operators',
    ]);

    const tld = within(screen.getByRole('region', { name: 'Delegated TLDs' })).getByRole('listitem');
    expect(tld).toHaveTextContent('.fitness');
    expect(tld).toHaveTextContent('Binky Moon, LLC');
    expect(tld).toHaveTextContent('Delegated 5 June 2014');
    expect(within(tld).getByRole('link', { name: 'Registrars in .fitness' })).toHaveAttribute(
      'href',
      '/explore/compare?tlds=fitness'
    );
  });

  it('shows organisations and registrars as text while they have no page', async () => {
    exploreApiAnswers({ '/search?q=dynadot': { body: searchForDynadot } });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'dynadot');

    const registrars = await screen.findByRole('region', { name: 'Registrars' });
    expect(within(registrars).getAllByRole('listitem')).toHaveLength(10);
    expect(within(registrars).queryByRole('link')).not.toBeInTheDocument();
    expect(within(registrars).getAllByRole('listitem')[0]).toHaveTextContent(/IANA \d+/);
    // The API says this group was cut.
    expect(within(registrars).getByText(/More registrars match than are shown/)).toBeInTheDocument();
  });

  it('says so when nothing matches, without repeating the search', async () => {
    exploreApiAnswers({ '/search?q=zzzzqq': { body: searchWithNothing } });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'zzzzqq');

    expect(await screen.findByText('Nothing matches that search.')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Search results' })).not.toHaveTextContent('zzzzqq');
  });

  it('does not ask for a search the API would refuse as too short', async () => {
    const api = exploreApiAnswers({});
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'a');

    expect(await screen.findByText(/Type at least two characters/)).toBeInTheDocument();
    // Past the pause after typing, when a searchable text would have been sent.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 400));
    });
    expect(api).not.toHaveBeenCalled();
  });

  it('tells a failure from an empty result and offers to try again', async () => {
    let fail = true;
    exploreApiAnswers({
      '/search?q=accounting': () =>
        fail
          ? { status: 500, body: { error: { code: 'internal', message: 'internal error' } } }
          : { body: searchForAccounting },
    });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('The search results could not be shown.');
    expect(screen.queryByText('Nothing matches that search.')).not.toBeInTheDocument();

    fail = false;
    await userEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('link', { name: '.accounting' })).toBeInTheDocument();
  });

  it('says the service did not answer when it is unreachable', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    vi.stubEnv('NEXT_PUBLIC_EXPLORE_API_URL', 'https://explore.test');
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');
    expect(await screen.findByRole('alert')).toHaveTextContent('The Explore service did not answer.');
  });

  it('says Explore is not set up when the installation has no API address', async () => {
    vi.stubEnv('NEXT_PUBLIC_EXPLORE_API_URL', '');
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Explore is not set up for this installation.');
    expect(within(alert).queryByRole('button')).not.toBeInTheDocument();
  });

  it('on a 429 says how long to wait, from Retry-After, and holds the retry until then', async () => {
    exploreApiAnswers({
      '/search?q=accounting': {
        status: 429,
        headers: { 'Retry-After': '7' },
        body: { error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 7s' } },
      },
    });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Too many requests from your network.');
    expect(alert).toHaveTextContent('Try again in 7 seconds.');
    expect(within(alert).getByRole('button', { name: 'Try again' })).toBeDisabled();
    // It counts down.
    await waitFor(() => expect(alert).toHaveTextContent('Try again in 6 seconds.'), { timeout: 2000 });
  });

  it('on a 429 without a readable Retry-After still says to wait, and lets the visitor retry', async () => {
    exploreApiAnswers({
      '/search?q=accounting': {
        status: 429,
        body: { error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 7s' } },
      },
    });
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Try again in a moment.');
    expect(within(alert).getByRole('button', { name: 'Try again' })).toBeEnabled();
  });

  it('fills the box from an example', async () => {
    exploreApiAnswers({ '/search?q=accounting': { body: searchForAccounting } });
    renderExplore(<ExploreSearch />);
    await userEvent.click(screen.getByRole('button', { name: 'accounting' }));
    expect(screen.getByRole('searchbox')).toHaveValue('accounting');
    expect(await screen.findByRole('link', { name: '.accounting' })).toBeInTheDocument();
  });

  it('still has the search when the visitor comes back to the page', async () => {
    exploreApiAnswers({ '/search?q=accounting': { body: searchForAccounting } });
    const first = renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');
    await screen.findByRole('link', { name: '.accounting' });
    first.unmount();

    renderExplore(<ExploreSearch />);
    expect(screen.getByRole('searchbox')).toHaveValue('accounting');
    expect(await screen.findByRole('link', { name: '.accounting' })).toBeInTheDocument();
  });

  it('sends what was typed to the Explore API and puts it nowhere else', async () => {
    const typed = 'zebra-secret-brand';
    const api = exploreApiAnswers({ [`/search?q=${typed}`]: { body: searchWithNothing } });
    const bar = addressBar('/explore');
    const spies = (['log', 'info', 'warn', 'error', 'debug'] as const).map((level) =>
      vi.spyOn(console, level).mockImplementation(() => {})
    );
    const titleBefore = document.title;
    localStorage.clear();
    sessionStorage.clear();

    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), typed);
    await screen.findByText('Nothing matches that search.');

    // Sent once, to the Explore API.
    expect(api).toHaveBeenCalledTimes(1);
    expect(String(api.mock.calls[0][0])).toBe(`https://explore.test/public/v1/explore/search?q=${typed}`);
    // Not in the address or the history,
    expect(bar.entries()).toEqual(['/explore']);
    expect(vi.mocked(useRouter)().push).not.toHaveBeenCalled();
    expect(vi.mocked(useRouter)().replace).not.toHaveBeenCalled();
    // not in the title,
    expect(document.title).toBe(titleBefore);
    expect(document.title).not.toContain(typed);
    // not in storage,
    expect(JSON.stringify({ ...localStorage })).not.toContain(typed);
    expect(JSON.stringify({ ...sessionStorage })).not.toContain(typed);
    // not in the console,
    for (const spy of spies) {
      expect(JSON.stringify(spy.mock.calls)).not.toContain(typed);
      spy.mockRestore();
    }
    // and analytics is told to leave the field and the results alone.
    expect(screen.getByRole('searchbox').closest('.ph-no-capture')).not.toBeNull();
    expect(screen.getByRole('region', { name: 'Search results' })).toHaveClass('ph-no-capture');
  });
});
