import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  DEMO_APPLICATION_ID,
  applicationAccounting,
  comparisonAccountantsAugust,
  comparisonAugust,
  comparisonJuly,
  comparisonMonthChange,
  comparisonUnavailable,
} from '@/lib/api/__tests__/fixtures/explore';
import type { ExploreComparisonComplete } from '@/lib/api/explore';
import { ExploreComparison } from '../ExploreComparison';
import { addressBar, asked, exploreApiAnswers, renderExplore } from './harness';

const BOTH = 'tlds=accountant,accountants';
const AUGUST = `/explore/compare?${BOTH}&month=2026-08`;

const answers = {
  [`/comparison?${BOTH}`]: { body: comparisonAugust },
  [`/comparison?${BOTH}&month=2026-08`]: { body: comparisonAugust },
  [`/comparison?${BOTH}&month=2026-07`]: { body: comparisonJuly },
  [`/comparison?${BOTH}&month=2026-09`]: { body: comparisonMonthChange },
  '/comparison?tlds=accountants&month=2026-08': { body: comparisonAccountantsAugust },
  '/comparison?tlds=accountants,nosuchtld': { body: comparisonUnavailable },
  [`/applications/${DEMO_APPLICATION_ID}`]: { body: applicationAccounting },
};

const ranking = () => screen.findByRole('table', { name: 'Registrars ranked by sponsored domains, August 2026' });

function rowOf(table: HTMLElement, ianaId: number): HTMLElement {
  const row = within(table)
    .getAllByRole('row')
    .find((r) => within(r).queryByText(`IANA ${ianaId}`));
  if (!row) throw new Error(`no row for IANA ${ianaId}`);
  return row;
}

/** The cells of a row as text: rank, registrar, combined, share, one per TLD, coverage. */
function cells(row: HTMLElement): string[] {
  return [...row.querySelectorAll('td, th')].map((c) => c.textContent ?? '');
}

describe('ExploreComparison', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it('says the month and the leading registrar before anything else', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const answer = await screen.findByRole('region', { name: 'Answer' });
    expect(answer).toHaveTextContent('Reporting month');
    expect(answer).toHaveTextContent(
      'August 2026. Across .accountant and .accountants, GoDaddy.com, LLC sponsored 493 of 3,325 domains (14.83%). It ranks first.'
    );
    // In the document, the answer comes before the selection, the totals and the table.
    const order = (el: Element) => answer.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING;
    expect(order(screen.getByRole('region', { name: 'Compared TLDs' }))).toBeTruthy();
    expect(order(screen.getByRole('region', { name: 'Totals' }))).toBeTruthy();
    expect(order(await ranking())).toBeTruthy();
  });

  it('shows the combined total and reconciles it to the reported totals', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const totals = await screen.findByRole('region', { name: 'Totals' });
    expect(within(totals).getByText('Sponsored domains').parentElement).toHaveTextContent('3,325');
    expect(within(totals).getByText('Sponsoring registrars').parentElement).toHaveTextContent('103');
    expect(within(totals).getByText('Share of the top 5').parentElement).toHaveTextContent('42.53%');
    expect(totals).toHaveTextContent('1,414 domains with the 5 largest registrars');

    expect(totals).toHaveTextContent(
      'The registries reported 3,428 domains for August 2026: 3,325 sponsored by registrars and compared here, plus 103 excluded from the comparison.'
    );
    expect(totals).toHaveTextContent('The two add up to the reported total.');
    expect(totals).toHaveTextContent('Held by the registry operator: 101 domains in 4 report rows');
    expect(totals).toHaveTextContent('ICANN monitoring: 2 domains in 2 report rows');
    // A verified zero stays visible.
    expect(totals).toHaveTextContent('Test identifiers: 0 domains in 2 report rows');
  });

  it('ranks the registrars as the API ranked them, with the count in each TLD beside the total', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const table = await ranking();
    expect(within(table).getAllByRole('columnheader').map((h) => h.textContent)).toEqual([
      'Rank',
      'Registrar',
      'Combined',
      'Share',
      '.accountant',
      '.accountants',
      'In TLDs',
    ]);
    const body = within(table).getAllByRole('row').slice(1);
    expect(body).toHaveLength(25);
    expect(cells(body[0])).toEqual(['1', expect.stringContaining('GoDaddy.com, LLC'), '493', '14.83%', '203', '290', expect.stringContaining('2/2')]);
    expect(cells(body[1])).toEqual(['2', expect.stringContaining('NameCheap, Inc.'), '348', '10.47%', '163', '185', expect.stringContaining('2/2')]);
    expect(cells(body[2])).toEqual(['3', expect.stringContaining('Dynadot Inc'), '262', '7.88%', '211', '51', expect.stringContaining('2/2')]);
    expect(within(body[0]).getByRole('rowheader')).toHaveTextContent('IANA 146');
  });

  it("gives the report's own spelling of a registrar's name where it differs from the directory's", async () => {
    exploreApiAnswers(answers);
    addressBar('/explore/compare?tlds=accountants&month=2026-08');
    renderExplore(<ExploreComparison />);

    const row = rowOf(await ranking(), 151);
    expect(row).toHaveTextContent('InternetX GmbH');
    expect(row).toHaveTextContent('reported as InterNetX GmbH');
  });

  it('labels partial coverage as the API does, and tells "not listed" from a reported zero', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    // IANA 3882 is in .accountants' report and not in .accountant's.
    const row = rowOf(await ranking(), 3882);
    const [, , combined, , accountant, accountants, coverage] = cells(row);
    expect(combined).toBe('79');
    expect(accountant).toBe('—not listed in this report');
    expect(accountants).toBe('79');
    expect(coverage).toContain('1/2');
    expect(coverage).toContain('1 of 2');
    expect(screen.getByText(/A dash means the registrar is not listed in that TLD's report; a 0 is a count the registry reported/)).toBeInTheDocument();
  });

  it('shows every registrar on request', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const table = await ranking();
    await userEvent.click(screen.getByRole('button', { name: 'Show all 103 registrars' }));
    expect(within(table).getAllByRole('row').slice(1)).toHaveLength(comparisonAugust.rows.length);
    expect(screen.getByRole('button', { name: 'Show the first 25 only' })).toHaveAttribute('aria-expanded', 'true');
  });

  it('can be reached and scrolled from the keyboard', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const table = await ranking();
    const scroller = table.closest('[role="region"]') as HTMLElement;
    expect(scroller).toHaveAttribute('tabindex', '0');
    expect(scroller).toHaveAccessibleName('Registrars ranked by sponsored domains, August 2026');
    // Every control on the page is a link, a button or a field: nothing is a clickable div.
    for (const el of document.querySelectorAll('[onclick]')) {
      expect(['A', 'BUTTON', 'INPUT']).toContain(el.tagName);
    }
    await userEvent.tab();
    expect(document.activeElement).toHaveAccessibleName(/Search|Application/);
  });

  it('leads from the figures to the source file the API names', async () => {
    exploreApiAnswers(answers);
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    await ranking();
    const viewSources = screen.getAllByRole('link', { name: 'View sources' });
    expect(viewSources.length).toBeGreaterThanOrEqual(2);
    for (const link of viewSources) expect(link).toHaveAttribute('href', '#explore-sources');

    const sources = screen.getByRole('region', { name: 'Sources' });
    expect(sources).toHaveAttribute('id', 'explore-sources');
    for (const coverage of comparisonAugust.coverage) {
      const item = within(sources).getByRole('heading', { name: `.${coverage.tld}` }).closest('li')!;
      const file = within(item).getByRole('link', { name: /ICANN monthly registry report, August 2026/ });
      expect(file).toHaveAttribute('href', coverage.source!.sourceUrl);
      expect(file).toHaveAttribute('rel', 'noopener noreferrer');
      expect(item).toHaveTextContent('Version 1');
      expect(item).toHaveTextContent('retrieved 21 December 2026');
    }
    const accountant = within(sources).getByRole('heading', { name: '.accountant' }).closest('li')!;
    expect(within(accountant).getByText('Reported total').parentElement).toHaveTextContent('1,621');
    expect(within(accountant).getByText('Excluded').parentElement).toHaveTextContent('99');
    expect(sources).toHaveTextContent('explore-comparison/1');

    // And from each TLD's column.
    expect(
      screen.getByRole('link', { name: 'Source report for .accountant, August 2026 (opens icann.org)' })
    ).toHaveAttribute('href', 'https://www.icann.org/sites/default/files/mrr/accountant/accountant-transactions-202608-en.csv');
  });

  it('says so when the file shown is a correction', async () => {
    const corrected: ExploreComparisonComplete = {
      ...comparisonAugust,
      coverage: comparisonAugust.coverage.map((c, i) =>
        i === 0 ? { ...c, source: { ...c.source!, fileVersion: 2, publishedAt: '2026-12-22T09:00:00Z' } } : c
      ),
    };
    exploreApiAnswers({ ...answers, [`/comparison?${BOTH}&month=2026-08`]: { body: corrected } });
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const sources = await screen.findByRole('region', { name: 'Sources' });
    const item = within(sources).getByRole('heading', { name: '.accountant' }).closest('li')!;
    expect(item).toHaveTextContent('Version 2 (the report was corrected; this is the version now published)');
    expect(item).toHaveTextContent('published here 22 December 2026');
  });

  it("shows the API's figures as given and calculates none of its own", async () => {
    // Figures that agree with nothing: were the page to add, divide or rank, it would show something else.
    const odd: ExploreComparisonComplete = {
      ...comparisonAugust,
      totals: {
        sponsoredDomains: 999999,
        sponsoringRegistrars: 7,
        topFiveShare: { available: true, numerator: 1, denominator: 2, basisPoints: 1234, percent: '77.77%' },
        topFiveCount: 3,
        topFiveDomains: 55555,
      },
      reconciliation: { reportedTotal: 111, eligible: 222, excluded: 333, reconciles: false },
      rows: [
        { ...comparisonAugust.rows[1], rank: 9, combined: 4, share: { available: true, numerator: 4, denominator: 3325, basisPoints: 9999, percent: '88.88%' } },
        { ...comparisonAugust.rows[0], rank: 2, share: { available: false, numerator: 493, denominator: 0 } },
      ],
    };
    exploreApiAnswers({ ...answers, [`/comparison?${BOTH}&month=2026-08`]: { body: odd } });
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const body = within(await ranking()).getAllByRole('row').slice(1);
    // The order and the ranks are the API's, not sorted here.
    expect(cells(body[0]).slice(0, 4)).toEqual(['9', expect.stringContaining('NameCheap, Inc.'), '4', '88.88%']);
    expect(cells(body[1]).slice(0, 4)).toEqual(['2', expect.stringContaining('GoDaddy.com, LLC'), '493', 'Unavailable']);

    const totals = screen.getByRole('region', { name: 'Totals' });
    expect(within(totals).getByText('Sponsored domains').parentElement).toHaveTextContent('999,999');
    expect(within(totals).getByText('Sponsoring registrars').parentElement).toHaveTextContent('7');
    expect(within(totals).getByText('Share of the top 3').parentElement).toHaveTextContent('77.77%');
    expect(totals).toHaveTextContent('reported 111 domains for August 2026: 222 sponsored by registrars and compared here, plus 333 excluded');
    expect(within(totals).getByRole('alert')).toHaveTextContent('The two do not add up to the reported total.');
    expect(screen.getByRole('region', { name: 'Answer' })).toHaveTextContent('NameCheap, Inc. sponsored 4 of 999,999 domains (88.88%)');
  });

  it('writes the month the API chose into the address, so a copied link keeps meaning that month', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar(`/explore/compare?${BOTH}`);
    renderExplore(<ExploreComparison />);

    await ranking();
    await waitFor(() => expect(bar.current()).toBe(AUGUST));
    // Rewritten in place: the back button does not stop at the address without a month.
    expect(bar.entries()).toEqual([AUGUST]);
  });

  it('asks the API once when it pins the month, not again for the same answer', async () => {
    const api = exploreApiAnswers(answers);
    const bar = addressBar(`/explore/compare?${BOTH}`);
    renderExplore(<ExploreComparison />);

    await waitFor(() => expect(bar.current()).toBe(AUGUST));
    await ranking();
    expect(asked(api)).toEqual([`/comparison?${BOTH}`]);
  });

  it('copies the address of the view, month included', async () => {
    exploreApiAnswers(answers);
    addressBar(`${AUGUST}&from=${DEMO_APPLICATION_ID}`);
    const user = userEvent.setup();
    renderExplore(<ExploreComparison />);

    await ranking();
    await user.click(screen.getByRole('button', { name: 'Copy link' }));
    expect(await screen.findByText('Link copied')).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(
      `${window.location.origin}/explore/compare?${BOTH}&month=2026-08&from=${DEMO_APPLICATION_ID}`
    );
  });

  it('removes a peer by moving to a new address, which the back button undoes', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    let table = await ranking();
    expect(cells(within(table).getAllByRole('row')[3])[1]).toContain('Dynadot Inc');

    await userEvent.click(screen.getByRole('button', { name: 'Remove .accountant from the comparison' }));
    expect(bar.current()).toBe('/explore/compare?tlds=accountants&month=2026-08');

    // The ranking changes: third place is another registrar, and the totals are those of one TLD.
    await waitFor(() =>
      expect(screen.getByRole('region', { name: 'Answer' })).toHaveTextContent(
        'In .accountants, GoDaddy.com, LLC sponsored 290 of 1,803 domains (16.08%)'
      )
    );
    table = await ranking();
    expect(cells(within(table).getAllByRole('row')[3]).slice(0, 4)).toEqual(['3', expect.stringContaining('InternetX GmbH'), '140', '7.76%']);
    expect(within(table).getAllByRole('columnheader').map((h) => h.textContent)).not.toContain('.accountant');
    expect(screen.getByRole('region', { name: 'Totals' })).toHaveTextContent('The registry reported 1,807 domains');

    await bar.back();
    expect(bar.current()).toBe(AUGUST);
    table = await ranking();
    await waitFor(() => expect(cells(within(table).getAllByRole('row')[3])[1]).toContain('Dynadot Inc'));
    expect(screen.getByRole('button', { name: 'Remove .accountant from the comparison' })).toBeInTheDocument();
  });

  it('adds a peer typed by hand, and refuses one already there', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar('/explore/compare?tlds=accountants&month=2026-08');
    renderExplore(<ExploreComparison />);
    await ranking();

    const field = screen.getByRole('textbox', { name: 'Add a delegated gTLD' });
    await userEvent.type(field, '.Accountants{Enter}');
    expect(screen.getByRole('alert')).toHaveTextContent('.accountants is already in the comparison.');
    expect(bar.entries()).toHaveLength(1);

    await userEvent.clear(field);
    await userEvent.type(field, 'nosuchtld');
    await userEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(bar.current()).toBe('/explore/compare?tlds=accountants,nosuchtld&month=2026-08');
    expect(bar.entries()).toHaveLength(2);
  });

  it('offers the application\'s other suggested peers, one click each', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar(`/explore/compare?tlds=accountants&month=2026-08&from=${DEMO_APPLICATION_ID}`);
    renderExplore(<ExploreComparison />);
    await ranking();

    expect(await screen.findByText('Suggested for .accounting')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Add .accountant to the comparison' }));
    expect(bar.current()).toBe(`/explore/compare?tlds=accountants,accountant&month=2026-08&from=${DEMO_APPLICATION_ID}`);
    expect(screen.getByRole('link', { name: `Application ${DEMO_APPLICATION_ID}` })).toHaveAttribute(
      'href',
      `/explore/applications/${DEMO_APPLICATION_ID}`
    );
  });

  it('holds at most five TLDs', async () => {
    exploreApiAnswers(answers);
    addressBar('/explore/compare?tlds=a1,b2,c3,d4,e5');
    renderExplore(<ExploreComparison />);
    expect(await screen.findByText('A comparison holds at most 5 TLDs. Remove one to add another.')).toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Add a delegated gTLD' })).not.toBeInTheDocument();
  });

  it('switches month by moving to a new address', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar(AUGUST);
    renderExplore(<ExploreComparison />);
    expect(cells(rowOf(await ranking(), 472)).slice(0, 6)).toEqual(['3', expect.stringContaining('Dynadot Inc'), '262', '7.88%', '211', '51']);

    await userEvent.click(screen.getByRole('button', { name: 'Reporting month: August 2026' }));
    // Only months every selected TLD has published are offered, newest first.
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['August 2026', 'July 2026']);
    await userEvent.click(screen.getByRole('option', { name: 'July 2026' }));
    expect(bar.current()).toBe(`/explore/compare?${BOTH}&month=2026-07`);

    const july = await screen.findByRole('table', { name: 'Registrars ranked by sponsored domains, July 2026' });
    // Dynadot's .accountant count: 211 in August, 60 in July.
    expect(cells(rowOf(july, 472)).slice(0, 6)).toEqual(['6', expect.stringContaining('Dynadot Inc'), '106', '3.34%', '60', '46']);
    expect(screen.getByRole('region', { name: 'Totals' })).toHaveTextContent('The registries reported 3,272 domains for July 2026');

    await bar.back();
    expect(await ranking()).toBeInTheDocument();
  });

  it('shows "a different month is needed" as a state with a choice, not as an empty table', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar(`/explore/compare?${BOTH}&month=2026-09`);
    renderExplore(<ExploreComparison />);

    const state = await screen.findByRole('status', { name: 'A different month is needed' });
    expect(state).toHaveTextContent('September 2026 cannot be compared for this selection.');
    expect(state).toHaveTextContent('The latest month all of them have is August 2026.');
    const coverage = within(state).getByRole('list', { name: 'What each selected TLD has published' });
    expect(within(coverage).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      '.accountantNo report published for September 2026Published months: July 2026 and August 2026',
      '.accountantsNo report published for September 2026Published months: July 2026 and August 2026',
    ]);
    // No numbers, no table, and nothing switched by itself.
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Totals' })).not.toBeInTheDocument();
    expect(bar.entries()).toEqual([`/explore/compare?${BOTH}&month=2026-09`]);
    // The selection can still be changed from here.
    expect(screen.getByRole('button', { name: 'Remove .accountant from the comparison' })).toBeInTheDocument();

    await userEvent.click(within(state).getByRole('button', { name: 'Show August 2026' }));
    expect(bar.current()).toBe(AUGUST);
    expect(await ranking()).toBeInTheDocument();
  });

  it('shows an unavailable comparison as a state, with why and what each TLD has', async () => {
    exploreApiAnswers(answers);
    const bar = addressBar('/explore/compare?tlds=accountants,nosuchtld');
    renderExplore(<ExploreComparison />);

    const state = await screen.findByRole('status', { name: 'The comparison is unavailable' });
    expect(state).toHaveTextContent('This selection cannot be compared.');
    expect(state).toHaveTextContent('At least one selected name is not a gTLD Explore knows.');
    const items = within(state).getAllByRole('listitem').map((li) => li.textContent);
    expect(items[0]).toBe('.accountantsPublished months: July 2026 and August 2026');
    expect(items[1]).toBe('.nosuchtldNot a gTLD Explore knowsNo published report');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Remove .nosuchtld from the comparison' }));
    expect(bar.current()).toBe('/explore/compare?tlds=accountants');
  });

  it.each([
    ['quarantined', 'failed its checks'],
    ['withdrawn', 'was withdrawn'],
    ['not_yet_published', 'has no published report yet'],
    ['no_common_month', 'no published month in common'],
  ] as const)('explains the reason %s', async (reason, text) => {
    exploreApiAnswers({
      ...answers,
      [`/comparison?${BOTH}&month=2026-08`]: {
        body: {
          status: 'unavailable',
          selection: ['accountant', 'accountants'],
          requestedMonth: '2026-08',
          reason,
          coverage: [
            { tld: 'accountant', months: ['2026-07'], latest: '2026-07', state: reason === 'quarantined' || reason === 'withdrawn' ? reason : 'not_published' },
            { tld: 'accountants', months: ['2026-07', '2026-08'], latest: '2026-08', state: 'published' },
          ],
        },
      },
    });
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);

    const state = await screen.findByRole('status', { name: 'The comparison is unavailable' });
    expect(state).toHaveTextContent('This selection cannot be compared for August 2026.');
    expect(state).toHaveTextContent(text);
    expect(within(state).getAllByRole('listitem')[1]).toHaveTextContent('Published for August 2026');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('asks for a selection when the address has none, and asks the API nothing', async () => {
    const api = exploreApiAnswers(answers);
    const bar = addressBar('/explore/compare');
    renderExplore(<ExploreComparison />);

    expect(screen.getByText('No TLD is selected.')).toBeInTheDocument();
    expect(api).not.toHaveBeenCalled();
    await userEvent.type(screen.getByRole('textbox', { name: 'Add a delegated gTLD' }), 'accountants{Enter}');
    expect(bar.current()).toBe('/explore/compare?tlds=accountants');
  });

  it("gives the API's reason when it refuses the selection", async () => {
    exploreApiAnswers({
      '/comparison?tlds=bad_name': {
        status: 400,
        body: { error: { code: 'invalid_selection', message: 'a comparison takes 1 to 5 TLDs' } },
      },
    });
    addressBar('/explore/compare?tlds=bad_name');
    renderExplore(<ExploreComparison />);
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('The comparison could not be shown.');
    expect(alert).toHaveTextContent('A comparison takes 1 to 5 TLDs.');
  });

  it('handles the rate limit with its wait', async () => {
    exploreApiAnswers({
      [`/comparison?${BOTH}&month=2026-08`]: {
        status: 429,
        headers: { 'Retry-After': '4' },
        body: { error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 4s' } },
      },
    });
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Too many requests from your network.');
    expect(alert).toHaveTextContent('Try again in 4 seconds.');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('counts the wait again when it is refused a second time with the same wait', async () => {
    const user = userEvent.setup();
    exploreApiAnswers({
      [`/comparison?${BOTH}&month=2026-08`]: {
        status: 429,
        headers: { 'Retry-After': '1' },
        body: { error: { code: 'rate_limited', message: 'rate limit exceeded; retry after 1s' } },
      },
    });
    addressBar(AUGUST);
    renderExplore(<ExploreComparison />);
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Try again in 1 second.');
    await waitFor(() => expect(alert).toHaveTextContent('You can try again now.'), { timeout: 3000 });

    await user.click(within(alert).getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Try again in 1 second.'));
  });

  it('sends the API only the selection and the month', async () => {
    const api = exploreApiAnswers(answers);
    addressBar(`${AUGUST}&from=${DEMO_APPLICATION_ID}&utm_source=mail`);
    renderExplore(<ExploreComparison />);
    await ranking();
    expect(asked(api).sort()).toEqual([`/applications/${DEMO_APPLICATION_ID}`, `/comparison?${BOTH}&month=2026-08`]);
  });
});
