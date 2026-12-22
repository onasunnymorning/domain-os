import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import {
  DEMO_APPLICATION_ID,
  applicationAccounting,
  comparisonAugust,
  comparisonMonthChange,
} from '@/lib/api/__tests__/fixtures/explore';
import type { ExploreApplicationResponse } from '@/lib/api/explore';
import { ExploreApplication } from '../ExploreApplication';
import { addressBar, asked, exploreApiAnswers, renderExplore } from './harness';

const APPLICATION = `/applications/${DEMO_APPLICATION_ID}`;
const AUGUST = '/comparison?tlds=accountant,accountants&month=2026-08';

function withProfile(change: Partial<ExploreApplicationResponse>): ExploreApplicationResponse {
  return { ...applicationAccounting, ...change };
}

describe('ExploreApplication', () => {
  beforeEach(() => {
    addressBar(`/explore/applications/${DEMO_APPLICATION_ID}`);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it('shows the applicant, the published status and when it was observed', async () => {
    exploreApiAnswers({ [APPLICATION]: { body: applicationAccounting }, [AUGUST]: { body: comparisonAugust } });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    expect(await screen.findByRole('heading', { level: 1, name: '.accounting' })).toBeInTheDocument();
    const fact = (term: string) => screen.getByText(term).closest('div')!;
    expect(fact('Applicant')).toHaveTextContent('Glass Emotion, LLC');
    expect(fact('Application ID')).toHaveTextContent('GEL2647T-T42189');
    expect(fact('Status published by ICANN')).toHaveTextContent('Active, String Evaluation Processing');
    expect(fact('Observed')).toHaveTextContent('21 December 2026');
    // The applicant has no page yet, so its name is not a link.
    expect(screen.queryByRole('link', { name: /Glass Emotion/ })).not.toBeInTheDocument();
  });

  it('gives each suggested peer with the reasons for it and how it differs', async () => {
    exploreApiAnswers({ [APPLICATION]: { body: applicationAccounting }, [AUGUST]: { body: comparisonAugust } });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    const section = await screen.findByRole('region', { name: 'Activity in comparable TLDs' });
    const peers = within(section).getAllByRole('heading', { level: 3 }).filter((h) => h.textContent?.startsWith('.'));
    expect(peers.map((h) => h.textContent)).toEqual(['.accountant', '.accountants']);

    const accountant = peers[0].closest('li')!;
    expect(accountant).toHaveTextContent('Operated by dot Accountant Limited.');
    expect(accountant).toHaveTextContent('Delegated 25 March 2015.');
    expect(accountant).toHaveTextContent('Latest report: August 2026.');
    expect(accountant).toHaveTextContent('Reviewed by a person, chosen for this application.');
    expect(within(accountant).getByRole('heading', { name: 'Why .accountant is comparable' })).toBeInTheDocument();
    for (const reason of applicationAccounting.peers[0].matching) {
      expect(within(accountant).getByText(reason)).toBeInTheDocument();
    }
    expect(within(accountant).getByRole('heading', { name: 'How it differs' })).toBeInTheDocument();
    for (const difference of applicationAccounting.peers[0].differences) {
      expect(within(accountant).getByText(difference)).toBeInTheDocument();
    }
    // The peers' volumes are said to be theirs.
    expect(section).toHaveTextContent('their figures are theirs, not a forecast for .accounting');
  });

  it('answers first with the leading registrar, from the comparison the API suggests, and links to it', async () => {
    const api = exploreApiAnswers({ [APPLICATION]: { body: applicationAccounting }, [AUGUST]: { body: comparisonAugust } });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    expect(
      await screen.findByText(/GoDaddy\.com, LLC/, { selector: 'span' })
    ).toBeInTheDocument();
    const answer = screen.getByText(/It ranks first\./);
    expect(answer).toHaveTextContent(
      'August 2026. Across .accountant and .accountants, GoDaddy.com, LLC sponsored 493 of 3,325 domains (14.83%). It ranks first.'
    );
    expect(screen.getByRole('link', { name: 'Compare registrars across these TLDs' })).toHaveAttribute(
      'href',
      '/explore/compare?tlds=accountant,accountants&month=2026-08&from=GEL2647T-T42189'
    );
    // The selection and the month asked for are the API's suggestion, unchanged.
    expect(asked(api)).toEqual([APPLICATION, AUGUST]);
  });

  it('still offers the comparison when its figures are not available for the answer', async () => {
    exploreApiAnswers({ [APPLICATION]: { body: applicationAccounting }, [AUGUST]: { body: comparisonMonthChange } });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    expect(await screen.findByText(/The figures for August 2026 could not be shown here/)).toBeInTheDocument();
    expect(screen.queryByText(/It ranks first/)).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Compare registrars across these TLDs' })).toBeInTheDocument();
  });

  it('says there is no month to compare when the API suggests none, and asks for no comparison', async () => {
    const api = exploreApiAnswers({ [APPLICATION]: { body: withProfile({ comparison: undefined }) } });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    expect(await screen.findByText('No month can be compared across these TLDs yet.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See what each TLD has published' })).toHaveAttribute(
      'href',
      '/explore/compare?tlds=accountant,accountants&from=GEL2647T-T42189'
    );
    expect(asked(api)).toEqual([APPLICATION]);
  });

  it('says so when no peer has been suggested, and offers a manual selection', async () => {
    exploreApiAnswers({ [APPLICATION]: { body: withProfile({ peers: [], comparison: undefined }) } });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    expect(
      await screen.findByText('No comparable TLDs have been suggested for this application yet.')
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Choose TLDs to compare' })).toHaveAttribute(
      'href',
      '/explore/compare?from=GEL2647T-T42189'
    );
  });

  it('lists the other applications for the string as records of their own, naming no winner', async () => {
    exploreApiAnswers({
      [APPLICATION]: {
        body: withProfile({
          sameString: [
            { applicationId: 'ZZZ9999Y-X88888', string: 'accounting', applicant: 'Another Applicant Ltd', status: 'Active' },
          ],
        }),
      },
      [AUGUST]: { body: comparisonAugust },
    });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    const others = await screen.findByRole('region', { name: 'Other applications for .accounting' });
    expect(within(others).getByRole('link', { name: 'ZZZ9999Y-X88888' })).toHaveAttribute(
      'href',
      '/explore/applications/ZZZ9999Y-X88888'
    );
    expect(others).toHaveTextContent('Another Applicant Ltd');
    expect(others).toHaveTextContent('nothing here says which will proceed');
  });

  it('shows an application that left the list as last observed, with its earlier states', async () => {
    exploreApiAnswers({
      [APPLICATION]: {
        body: withProfile({
          listed: false,
          application: { ...applicationAccounting.application, status: 'Withdrawn', processingStage: undefined },
          observations: [
            { string: 'accounting', applicant: 'Glass Emotion, LLC', status: 'Active', processingStage: 'String Evaluation Processing', observedAt: '2026-10-01T00:00:00Z', lastObservedAt: '2026-11-30T00:00:00Z' },
            { string: 'accounting', applicant: 'Glass Emotion, LLC', status: 'Withdrawn', observedAt: '2026-12-01T00:00:00Z', lastObservedAt: '2026-12-14T00:00:00Z' },
          ],
        }),
      },
      [AUGUST]: { body: comparisonAugust },
    });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);

    expect(await screen.findByText(/no longer in ICANN's published list/)).toBeInTheDocument();
    expect(screen.getByText('Last observed').closest('div')).toHaveTextContent('14 December 2026');
    const earlier = screen.getByRole('region', { name: 'Earlier published states' });
    expect(earlier).toHaveTextContent('Active, String Evaluation Processing');
    expect(earlier).toHaveTextContent('observed 1 October 2026 to 30 November 2026');
  });

  it('says an unknown ID is unknown, which is not a failure', async () => {
    exploreApiAnswers({});
    renderExplore(<ExploreApplication id="NOPE" />);
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Explore has no application with the ID NOPE.');
    expect(within(alert).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Search' })).toHaveAttribute('href', '/explore');
  });

  it('shows a rate limit as a wait, not as a missing application', async () => {
    exploreApiAnswers({
      [APPLICATION]: {
        status: 429,
        headers: { 'Retry-After': '3' },
        body: { error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 3s' } },
      },
    });
    renderExplore(<ExploreApplication id={DEMO_APPLICATION_ID} />);
    expect(await screen.findByRole('alert')).toHaveTextContent('Try again in 3 seconds.');
  });
});
