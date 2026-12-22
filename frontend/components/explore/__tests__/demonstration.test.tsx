import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  DEMO_APPLICATION_ID,
  applicationAccounting,
  comparisonAccountantsAugust,
  comparisonAugust,
  comparisonJuly,
  searchForAccounting,
} from '@/lib/api/__tests__/fixtures/explore';
import { useExploreSearchStore } from '@/lib/stores/useExploreSearchStore';
import { ExploreApplication } from '../ExploreApplication';
import { ExploreComparison } from '../ExploreComparison';
import { ExploreSearch } from '../ExploreSearch';
import { addressBar, exploreApiAnswers, renderExplore } from './harness';

/**
 * The demonstration of the plan (section 6), steps 1 to 5 and 8, on the
 * answers the Explore binary gave for the demonstration case. Each page is
 * opened at the address the page before it linked to, as a click would.
 *
 * Steps 6 and 7 (following a source to icann.org, the registrar's page) and
 * 9 (running the backfill again) are not the pages' to prove.
 */
describe('the Explore demonstration', () => {
  beforeEach(() => {
    useExploreSearchStore.setState({ text: '' });
    exploreApiAnswers({
      '/search?q=accounting': { body: searchForAccounting },
      [`/applications/${DEMO_APPLICATION_ID}`]: { body: applicationAccounting },
      '/comparison?tlds=accountant,accountants&month=2026-08': { body: comparisonAugust },
      '/comparison?tlds=accountant,accountants&month=2026-07': { body: comparisonJuly },
      '/comparison?tlds=accountants&month=2026-08': { body: comparisonAccountantsAugust },
    });
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it('runs from the search to a shared link', async () => {
    // 1. Search "accounting". One application result, GEL2647T-T42189. Open it.
    addressBar('/explore');
    renderExplore(<ExploreSearch />);
    await userEvent.type(screen.getByRole('searchbox'), 'accounting');
    const applications = within(await screen.findByRole('region', { name: 'Applications' })).getAllByRole('listitem');
    expect(applications).toHaveLength(1);
    expect(applications[0]).toHaveTextContent(DEMO_APPLICATION_ID);
    const toApplication = within(applications[0]).getByRole('link', { name: '.accounting' }).getAttribute('href')!;
    expect(toApplication).toBe(`/explore/applications/${DEMO_APPLICATION_ID}`);
    cleanup();

    // 2. Read applicant, status and observation date. Two suggested peers, each with its reason.
    addressBar(toApplication);
    renderExplore(<ExploreApplication id={toApplication.split('/').pop()!} />);
    await screen.findByRole('heading', { level: 1, name: '.accounting' });
    expect(screen.getByText('Applicant').closest('div')).toHaveTextContent('Glass Emotion, LLC');
    expect(screen.getByText('Status published by ICANN').closest('div')).toHaveTextContent('Active, String Evaluation Processing');
    expect(screen.getByText('Observed').closest('div')).toHaveTextContent('21 December 2026');
    for (const peer of ['.accountant', '.accountants']) {
      const item = screen.getByRole('heading', { level: 3, name: peer }).closest('li')!;
      expect(within(item).getByRole('heading', { name: `Why ${peer} is comparable` })).toBeInTheDocument();
      expect(within(item).getByText('Names the same profession as .accounting: accountancy')).toBeInTheDocument();
    }
    const toComparison = screen.getByRole('link', { name: 'Compare registrars across these TLDs' }).getAttribute('href')!;
    expect(toComparison).toBe(`/explore/compare?tlds=accountant,accountants&month=2026-08&from=${DEMO_APPLICATION_ID}`);
    cleanup();

    // 3. The comparison for August 2026: the leading registrar, the combined total and the reconciliation line.
    const bar = addressBar(toComparison);
    renderExplore(<ExploreComparison />);
    const august = () => screen.findByRole('table', { name: 'Registrars ranked by sponsored domains, August 2026' });
    const place = (table: HTMLElement, n: number) => within(table).getAllByRole('row')[n];
    expect(place(await august(), 1)).toHaveTextContent('GoDaddy.com, LLC');
    expect(screen.getByRole('region', { name: 'Answer' })).toHaveTextContent('GoDaddy.com, LLC sponsored 493 of 3,325 domains (14.83%)');
    expect(screen.getByRole('region', { name: 'Totals' })).toHaveTextContent(
      'The registries reported 3,428 domains for August 2026: 3,325 sponsored by registrars and compared here, plus 103 excluded from the comparison.'
    );

    // 4. Remove .accountant: the ranking changes. The back button restores it.
    expect(place(await august(), 3)).toHaveTextContent('Dynadot Inc');
    await userEvent.click(screen.getByRole('button', { name: 'Remove .accountant from the comparison' }));
    await waitFor(async () => expect(place(await august(), 3)).toHaveTextContent('InternetX GmbH'));
    expect(screen.queryByRole('button', { name: 'Remove .accountant from the comparison' })).not.toBeInTheDocument();
    await bar.back();
    await waitFor(async () => expect(place(await august(), 3)).toHaveTextContent('Dynadot Inc'));
    expect(bar.current()).toBe(toComparison);

    // 5. Switch to July 2026: Dynadot's .accountant count drops from 211 to 60.
    const dynadot = (table: HTMLElement) =>
      within(table).getAllByRole('row').find((r) => within(r).queryByText('IANA 472'))!;
    const accountantColumn = (table: HTMLElement) =>
      within(table).getAllByRole('columnheader').findIndex((h) => h.textContent === '.accountant');
    const table = await august();
    expect(dynadot(table).children[accountantColumn(table)]).toHaveTextContent('211');
    await userEvent.click(screen.getByRole('button', { name: 'Reporting month: August 2026' }));
    await userEvent.click(screen.getByRole('option', { name: 'July 2026' }));
    const july = await screen.findByRole('table', { name: 'Registrars ranked by sponsored domains, July 2026' });
    expect(dynadot(july).children[accountantColumn(july)]).toHaveTextContent('60');

    // 8. Copy the link and open it in a private window: same selection and month.
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Copy link' }));
    const copied = await navigator.clipboard.readText();
    expect(copied).toBe(`${window.location.origin}/explore/compare?tlds=accountant,accountants&month=2026-07&from=${DEMO_APPLICATION_ID}`);
    const seen = { totals: screen.getByRole('region', { name: 'Totals' }).textContent, table: july.textContent };
    cleanup();

    // A private window: nothing remembered, only the address.
    useExploreSearchStore.setState({ text: '' });
    localStorage.clear();
    sessionStorage.clear();
    addressBar(copied.slice(window.location.origin.length));
    renderExplore(<ExploreComparison />);
    const again = await screen.findByRole('table', { name: 'Registrars ranked by sponsored domains, July 2026' });
    expect(dynadot(again).children[accountantColumn(again)]).toHaveTextContent('60');
    expect(screen.getByRole('button', { name: 'Remove .accountant from the comparison' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Remove .accountants from the comparison' })).toBeInTheDocument();
    // The same figures, to the last cell.
    expect(screen.getByRole('region', { name: 'Totals' }).textContent).toBe(seen.totals);
    expect(again.textContent).toBe(seen.table);
  });
});
