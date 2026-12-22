'use client';

import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Check, CircleAlert, CircleCheck, Link2, Plus, X } from 'lucide-react';
import { InlineSelect, MetricStat } from '@/components/editorial';
import { Skeleton } from '@/components/ui/skeleton';
import { ComparisonSources, SOURCES_ID } from '@/components/explore/ComparisonSources';
import { ComparisonTable } from '@/components/explore/ComparisonTable';
import { ExploreFailure } from '@/components/explore/ExploreFailure';
import { LeadingAnswer } from '@/components/explore/LeadingAnswer';
import type {
  ExploreComparisonComplete,
  ExploreComparisonMonthChange,
  ExploreComparisonUnavailable,
  ExploreCoverage,
  ExploreCoverageState,
  ExploreRowClass,
  ExploreUnavailableReason,
} from '@/lib/api/explore';
import {
  EXPLORE_HOME,
  MAX_COMPARED_TLDS,
  applicationHref,
  comparisonHref,
  comparisonViewFromParams,
  normaliseTLD,
  type ComparisonView,
} from '@/lib/explore/address';
import { formatCount, listLabel, monthLabel, tldLabel } from '@/lib/explore/format';
import { exploreComparisonKey, useExploreApplication, useExploreComparison } from '@/lib/hooks/useExplore';

const microLabel = 'font-sans text-[11px] font-semibold uppercase tracking-wider text-muted-foreground';
const linkClass =
  'rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring';

/**
 * The registrars active across a selection of delegated TLDs in one month.
 *
 * The selection, its order and the month are the address and nothing else
 * is: removing or adding a TLD and changing the month each move to a new
 * address, so the browser's back button undoes them one at a time and a
 * copied link opens the same view for anyone. Every figure is the API's; the
 * page adds nothing up and ranks nothing.
 *
 * An answer without numbers (the month is missing for one of the TLDs, or
 * nothing can be compared) is shown as what it is, with what each TLD has
 * published, never as an empty table.
 */
export function ExploreComparison() {
  const params = useSearchParams();
  const router = useRouter();
  const queryClient = useQueryClient();
  const address = params.toString();
  const view = useMemo(() => comparisonViewFromParams(new URLSearchParams(address)), [address]);

  const comparison = useExploreComparison(view.tlds, view.month);
  // Only for the way back and the suggested peers; the page works without it.
  const application = useExploreApplication(view.from);

  const answered = comparison.data;
  const answeredMonth = answered?.status === 'complete' ? answered.month : undefined;

  // An address without a month means "the latest month they share". Once the
  // API has said which month that is, it is written into the address, so the
  // link that gets copied keeps meaning this month after a newer one appears.
  useEffect(() => {
    if (!view.month && answeredMonth) {
      // The answer is the same one the address with the month would get, so
      // it is kept under that address too and the API is not asked twice.
      queryClient.setQueryData(exploreComparisonKey(view.tlds, answeredMonth), answered);
      router.replace(comparisonHref({ ...view, month: answeredMonth }), { scroll: false });
    }
  }, [view, answeredMonth, answered, router, queryClient]);

  const go = (next: ComparisonView) => router.push(comparisonHref(next), { scroll: false });

  const suggestions = (application.data?.peers ?? [])
    .map((p) => p.tld.name)
    .filter((name) => !view.tlds.includes(name));

  const selection = (
    <Selection
      view={view}
      suggestions={suggestions}
      suggestedFor={application.data ? tldLabel(application.data.application.string, application.data.application.uLabel) : undefined}
      onChange={(tlds) => go({ ...view, tlds })}
    />
  );

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-3">
        {view.from ? (
          <Link href={applicationHref(view.from)} className={`${linkClass} inline-flex items-center gap-1 self-start text-sm`}>
            <ArrowLeft aria-hidden="true" className="size-3.5" />
            Application <span className="font-mono">{view.from}</span>
          </Link>
        ) : (
          <Link href={EXPLORE_HOME} className={`${linkClass} inline-flex items-center gap-1 self-start text-sm`}>
            <ArrowLeft aria-hidden="true" className="size-3.5" />
            Search
          </Link>
        )}
        <h1 className="text-headline-lg font-bold text-foreground max-md:text-2xl">Activity in comparable TLDs</h1>
        {application.data && (
          <p className="max-w-3xl text-sm leading-relaxed text-muted-foreground">
            Opened from the application for{' '}
            {tldLabel(application.data.application.string, application.data.application.uLabel)} by{' '}
            {application.data.application.applicant}. The figures are those of the TLDs compared, not of the applied-for
            string.
          </p>
        )}
      </div>

      {view.tlds.length === 0 ? (
        <>
          <div role="status" className="flex max-w-xl flex-col gap-1 text-sm">
            <p className="font-semibold text-foreground">No TLD is selected.</p>
            <p className="text-muted-foreground">
              Add one to five delegated gTLDs to see which registrars sponsor domains in them.
            </p>
          </div>
          {selection}
        </>
      ) : comparison.isLoading ? (
        <>
          <div role="status" aria-label="Loading the comparison" className="flex flex-col gap-4">
            <Skeleton className="h-5 w-40" />
            <Skeleton className="h-12 w-full max-w-xl" />
          </div>
          {selection}
        </>
      ) : comparison.isError || !answered ? (
        <>
          <ExploreFailure what="The comparison" error={comparison.error} onRetry={() => void comparison.refetch()} />
          {selection}
        </>
      ) : answered.status === 'complete' ? (
        <Complete comparison={answered} view={view} onMonth={(month) => go({ ...view, month })}>
          {selection}
        </Complete>
      ) : answered.status === 'month_change_required' ? (
        <>
          <MonthChange answer={answered} onSwitch={() => go({ ...view, month: answered.commonMonth })} />
          {selection}
        </>
      ) : (
        <>
          <Unavailable answer={answered} />
          {selection}
        </>
      )}
    </div>
  );
}

/** The months every selected TLD has published, newest first: the months that can be compared. */
function sharedMonths(coverage: ExploreCoverage[]): string[] {
  const [first, ...rest] = coverage;
  if (!first) return [];
  return first.months.filter((m) => rest.every((c) => c.months.includes(m))).reverse();
}

const EXCLUDED_LABEL: Record<ExploreRowClass, string> = {
  sponsor: 'Sponsoring registrars',
  registry: 'Held by the registry operator',
  test: 'Test identifiers',
  monitoring: 'ICANN monitoring',
  unidentified: 'Unidentified identifiers',
};

function Complete({
  comparison,
  view,
  onMonth,
  children,
}: {
  comparison: ExploreComparisonComplete;
  view: ComparisonView;
  onMonth: (month: string) => void;
  children: ReactNode;
}) {
  const months = sharedMonths(comparison.coverage);
  const options = (months.includes(comparison.month) ? months : [comparison.month, ...months]).map((m) => ({
    value: m,
    label: monthLabel(m),
  }));
  const { totals, reconciliation } = comparison;
  const month = monthLabel(comparison.month);

  return (
    <>
      {/* The answer and its month come first, before any control or table. */}
      <section aria-label="Answer" className="flex flex-col gap-3">
        <div className="flex flex-wrap items-baseline justify-between gap-x-8 gap-y-2">
          <p className="flex flex-wrap items-baseline gap-x-2 text-sm text-muted-foreground">
            <span>Reporting month</span>
            {options.length > 1 ? (
              <InlineSelect
                label="Reporting month"
                value={comparison.month}
                options={options}
                onChange={onMonth}
                className="font-semibold"
              />
            ) : (
              <span className="font-semibold text-foreground">{month}</span>
            )}
          </p>
          <CopyLink view={{ ...view, month: comparison.month }} />
        </div>
        <LeadingAnswer comparison={comparison} />
        <a href={`#${SOURCES_ID}`} className={`${linkClass} self-start text-sm`}>
          View sources
        </a>
      </section>

      {children}

      <section aria-label="Totals" className="flex flex-col gap-5">
        <div className="grid grid-cols-2 gap-x-10 gap-y-6 md:grid-cols-3">
          <MetricStat label="Sponsored domains" value={formatCount(totals.sponsoredDomains)} />
          <MetricStat label="Sponsoring registrars" value={formatCount(totals.sponsoringRegistrars)} />
          <MetricStat
            label={`Share of the top ${totals.topFiveCount}`}
            value={
              totals.topFiveShare.available && totals.topFiveShare.percent ? (
                totals.topFiveShare.percent
              ) : (
                <span className="text-muted-foreground">Unavailable</span>
              )
            }
            className="max-md:col-span-2"
          >
            <span className="text-xs text-muted-foreground">
              {formatCount(totals.topFiveDomains)} domains with the {totals.topFiveCount} largest{' '}
              {totals.topFiveCount === 1 ? 'registrar' : 'registrars'}
            </span>
          </MetricStat>
        </div>

        <div className="flex max-w-3xl flex-col gap-2 border-t border-border pt-4 text-sm">
          <h2 className={microLabel}>Reconciliation with the reported totals</h2>
          <p className="leading-relaxed text-foreground/90">
            The {comparison.selection.length === 1 ? 'registry' : 'registries'} reported{' '}
            <span className="font-semibold tabular-nums text-foreground">{formatCount(reconciliation.reportedTotal)}</span>{' '}
            domains for {month}:{' '}
            <span className="font-semibold tabular-nums text-foreground">{formatCount(reconciliation.eligible)}</span> sponsored
            by registrars and compared here, plus{' '}
            <span className="font-semibold tabular-nums text-foreground">{formatCount(reconciliation.excluded)}</span> excluded
            from the comparison.
          </p>
          {reconciliation.reconciles ? (
            <p className="flex items-center gap-1.5 text-success">
              <CircleCheck aria-hidden="true" className="size-4 shrink-0" />
              The two add up to the reported total.
            </p>
          ) : (
            <p role="alert" className="flex items-center gap-1.5 text-warning">
              <CircleAlert aria-hidden="true" className="size-4 shrink-0" />
              The two do not add up to the reported total.
            </p>
          )}
          {comparison.excluded.length > 0 && (
            <ul className="flex flex-col gap-0.5 text-xs text-muted-foreground">
              {comparison.excluded.map((e) => (
                <li key={e.class}>
                  {EXCLUDED_LABEL[e.class] ?? e.class}:{' '}
                  <span className="font-mono tabular-nums text-foreground">{formatCount(e.domains)}</span>{' '}
                  {e.domains === 1 ? 'domain' : 'domains'} in {formatCount(e.rows)} report {e.rows === 1 ? 'row' : 'rows'}
                </li>
              ))}
            </ul>
          )}
          <a href={`#${SOURCES_ID}`} className={`${linkClass} self-start`}>
            View sources
          </a>
        </div>
      </section>

      <section aria-labelledby="explore-ranking-title" className="flex flex-col gap-4">
        <h2 id="explore-ranking-title" className="text-headline-md font-bold text-foreground">
          Registrars, {month}
        </h2>
        <ComparisonTable comparison={comparison} />
      </section>

      <ComparisonSources comparison={comparison} />
    </>
  );
}

/** Copies the address of this view, with its month written in. */
function CopyLink({ view }: { view: ComparisonView }) {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(timer);
  }, [copied]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}${comparisonHref(view)}`);
      setCopied(true);
    } catch {
      // No clipboard (an insecure origin, a refused permission): the address
      // bar holds the same link.
    }
  };

  return (
    <button
      type="button"
      onClick={() => void copy()}
      className="inline-flex items-center gap-1.5 rounded-sm text-sm text-muted-foreground transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {copied ? <Check aria-hidden="true" className="size-4 text-success" /> : <Link2 aria-hidden="true" className="size-4" />}
      <span aria-live="polite">{copied ? 'Link copied' : 'Copy link'}</span>
    </button>
  );
}

function Selection({
  view,
  suggestions,
  suggestedFor,
  onChange,
}: {
  view: ComparisonView;
  suggestions: string[];
  suggestedFor?: string;
  onChange: (tlds: string[]) => void;
}) {
  const [typed, setTyped] = useState('');
  const [problem, setProblem] = useState('');
  const full = view.tlds.length >= MAX_COMPARED_TLDS;

  const add = (e: FormEvent) => {
    e.preventDefault();
    const tld = normaliseTLD(typed);
    if (!tld) return;
    if (/[\s,/?#&]/.test(tld)) {
      setProblem('Type one TLD, such as accountants.');
      return;
    }
    if (view.tlds.includes(tld)) {
      setProblem(`${tldLabel(tld)} is already in the comparison.`);
      return;
    }
    setTyped('');
    setProblem('');
    onChange([...view.tlds, tld]);
  };

  return (
    <section aria-labelledby="explore-selection-title" className="flex flex-col gap-3">
      <h2 id="explore-selection-title" className={microLabel}>
        Compared TLDs
      </h2>
      {view.tlds.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {view.tlds.map((tld) => (
            <li
              key={tld}
              className="inline-flex items-center gap-1.5 rounded-full border border-border py-1 pl-3 pr-1.5 font-mono text-sm text-foreground"
            >
              {tldLabel(tld)}
              <button
                type="button"
                aria-label={`Remove ${tldLabel(tld)} from the comparison`}
                onClick={() => onChange(view.tlds.filter((t) => t !== tld))}
                className="rounded-full p-0.5 text-muted-foreground transition-colors duration-(--duration-state-change) hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <X aria-hidden="true" className="size-3.5" />
              </button>
            </li>
          ))}
        </ul>
      )}

      {!full && suggestions.length > 0 && (
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-xs text-muted-foreground">
          <span>{suggestedFor ? `Suggested for ${suggestedFor}` : 'Suggested'}</span>
          {suggestions.map((tld) => (
            <button
              key={tld}
              type="button"
              aria-label={`Add ${tldLabel(tld)} to the comparison`}
              onClick={() => onChange([...view.tlds, tld])}
              className="inline-flex items-center gap-1 rounded-full border border-dashed border-border px-2.5 py-0.5 font-mono text-xs text-foreground transition-colors duration-(--duration-state-change) hover:border-primary hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Plus aria-hidden="true" className="size-3" />
              {tldLabel(tld)}
            </button>
          ))}
        </p>
      )}

      {full ? (
        <p className="text-xs text-muted-foreground">
          A comparison holds at most {MAX_COMPARED_TLDS} TLDs. Remove one to add another.
        </p>
      ) : (
        <form onSubmit={add} className="flex flex-col gap-1">
          <label htmlFor="explore-add-tld" className="text-xs text-muted-foreground">
            Add a delegated gTLD
          </label>
          <span className="flex items-center gap-2">
            <span className="flex w-48 items-center gap-1 border-b border-border pb-0.5 font-mono text-sm transition-colors duration-(--duration-state-change) focus-within:border-primary">
              <span aria-hidden="true" className="text-muted-foreground">
                .
              </span>
              <input
                id="explore-add-tld"
                value={typed}
                onChange={(e) => {
                  setTyped(e.target.value);
                  setProblem('');
                }}
                maxLength={64}
                autoComplete="off"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                aria-describedby={problem ? 'explore-add-tld-problem' : undefined}
                aria-invalid={problem ? true : undefined}
                className="min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted-foreground/60"
                placeholder="accountants"
              />
            </span>
            <button
              type="submit"
              className="rounded-md border border-border px-3 py-1 text-sm text-foreground transition-colors duration-(--duration-state-change) hover:border-primary hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              Add
            </button>
          </span>
          {problem && (
            <p id="explore-add-tld-problem" role="alert" className="text-xs text-warning">
              {problem}
            </p>
          )}
        </form>
      )}
    </section>
  );
}

const STATE_LABEL: Record<Exclude<ExploreCoverageState, ''>, (month: string) => string> = {
  published: (m) => `Published for ${m}`,
  not_published: (m) => `No report published for ${m}`,
  quarantined: (m) => `The report for ${m} failed its checks and is held back`,
  withdrawn: (m) => `The report for ${m} was withdrawn`,
  unknown_tld: () => 'Not a gTLD Explore knows',
};

/** What each selected TLD has published, and what is stored for the month asked for. */
function Coverage({ coverage, requestedMonth }: { coverage: ExploreCoverage[]; requestedMonth?: string }) {
  return (
    <ul aria-label="What each selected TLD has published" className="flex max-w-2xl flex-col border-t border-border">
      {coverage.map((c) => {
        const state = c.state ? STATE_LABEL[c.state]?.(requestedMonth ? monthLabel(requestedMonth) : 'that month') : '';
        return (
          <li key={c.tld} className="flex flex-col gap-0.5 border-b border-border/60 py-2.5 text-sm">
            <span className="font-mono font-semibold text-foreground">{tldLabel(c.tld)}</span>
            {state && <span className="text-foreground/90">{state}</span>}
            <span className="text-xs text-muted-foreground">
              {c.months.length === 0
                ? 'No published report'
                : `Published months: ${listLabel(c.months.slice(-12).map(monthLabel))}`}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

function MonthChange({ answer, onSwitch }: { answer: ExploreComparisonMonthChange; onSwitch: () => void }) {
  const requested = monthLabel(answer.requestedMonth);
  const common = monthLabel(answer.commonMonth);
  return (
    <section role="status" aria-label="A different month is needed" className="flex flex-col gap-4">
      <div className="flex max-w-2xl items-start gap-3">
        <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-warning" />
        <div className="flex flex-col gap-1 text-sm">
          <p className="font-semibold text-foreground">{requested} cannot be compared for this selection.</p>
          <p className="leading-relaxed text-muted-foreground">
            Not every selected TLD has a published report for {requested}, and months are never mixed. The latest month
            all of them have is {common}. Nothing changes until you choose.
          </p>
          <button
            type="button"
            onClick={onSwitch}
            className="mt-2 self-start rounded-md bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground transition-colors duration-(--duration-state-change) hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background"
          >
            Show {common}
          </button>
        </div>
      </div>
      <Coverage coverage={answer.coverage} requestedMonth={answer.requestedMonth} />
    </section>
  );
}

const REASON: Record<ExploreUnavailableReason, string> = {
  unknown_tld: 'At least one selected name is not a gTLD Explore knows. Remove it to compare the others.',
  quarantined:
    'A report for this month was received but failed its checks, so it is held back until it is resolved. No figure is shown in its place.',
  withdrawn: 'A report for this month was withdrawn. No figure is shown in its place.',
  not_yet_published:
    'At least one selected TLD has no published report yet. ICANN publishes a monthly report about three months after the month it covers.',
  no_common_month: 'The selected TLDs have no published month in common, and months are never mixed.',
};

function Unavailable({ answer }: { answer: ExploreComparisonUnavailable }) {
  return (
    <section role="status" aria-label="The comparison is unavailable" className="flex flex-col gap-4">
      <div className="flex max-w-2xl items-start gap-3">
        <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-warning" />
        <div className="flex flex-col gap-1 text-sm">
          <p className="font-semibold text-foreground">
            {answer.requestedMonth
              ? `This selection cannot be compared for ${monthLabel(answer.requestedMonth)}.`
              : 'This selection cannot be compared.'}
          </p>
          <p className="leading-relaxed text-muted-foreground">
            {REASON[answer.reason] ?? 'The figures are not available.'} Change the selection below to see what can be
            compared.
          </p>
        </div>
      </div>
      <Coverage coverage={answer.coverage} requestedMonth={answer.requestedMonth} />
    </section>
  );
}
