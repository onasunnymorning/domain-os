'use client';

import { useMemo, useState } from 'react';
import {
  DataRefusal,
  Delta,
  InlineSelect,
  MetricStat,
  MoverRow,
  NotBuiltYet,
  PageBar,
  PageBarDivider,
  PinViewButton,
} from '@/components/editorial';
import { Skeleton } from '@/components/ui/skeleton';
import { usePortfolioAnalytics } from '@/lib/hooks/usePortfolioAnalytics';
import { usePortfolioView } from '@/lib/hooks/usePortfolioView';
import { useRegistrars } from '@/lib/hooks/useRegistrars';
import { useAllTLDNames } from '@/lib/hooks/useTLDs';
import { dotted, formatCount, formatSigned, relativeChange } from '@/lib/portfolio/format';
import { headline, registrarMovers, tldMovers } from '@/lib/portfolio/movers';
import {
  COMPARISONS,
  PERIODS,
  compareShortLabel,
  periodLabel,
  periodPhrase,
  type CompareId,
  type PeriodId,
} from '@/lib/portfolio/periods';
import { HorizonChart } from './HorizonChart';
import { METRIC_DEFINITIONS, type MetricId } from './metricDefinitions';
import { TLDConfigBlock } from './TLDConfigBlock';

const ALL_TLDS = '';
/** How many registrars the movers list shows before it stops. */
const REGISTRAR_MOVERS = 8;

/**
 * The operator's first view: how the portfolio moved over a period, which
 * TLDs moved it, and which registrars are behind that.
 *
 * Three tiers, largest first: the figures that say how big the portfolio is
 * and which way it is going; the vitals that explain it; and the movers, TLDs
 * beside registrars. Choosing a TLD narrows every tier to it and adds how that
 * TLD is set up. The TLD list stays whole when one is chosen, so the way back
 * to the comparison is always on the page.
 */
export function PortfolioOverview() {
  const { view, setView, hrefFor, href } = usePortfolioView();
  const analytics = usePortfolioAnalytics(view.tld, view.period, view.compare);
  // The TLD movers always cover the whole portfolio, also when one TLD is
  // chosen: they are the comparison the user came from and returns to.
  const portfolio = usePortfolioAnalytics(null, view.period, view.compare);
  const tldNames = useAllTLDNames();
  const registrars = useRegistrars({ pagesize: 1000 });
  const [openMetric, setOpenMetric] = useState<MetricId | null>(null);

  const registrarNames = useMemo(() => {
    const names: Record<string, string> = {};
    for (const r of registrars.data?.Data ?? []) names[r.ClID] = r.Name;
    return names;
  }, [registrars.data]);

  const tldOptions = useMemo(
    () => [
      { value: ALL_TLDS, label: 'All TLDs', hint: tldNames.data ? String(tldNames.data.length) : undefined },
      ...(tldNames.data ?? []).map((name) => ({ value: name, label: dotted(name) })),
      // A TLD named in the address that the list does not hold is still shown
      // as the choice, so the selector never contradicts the page.
      ...(view.tld && tldNames.data && !tldNames.data.includes(view.tld)
        ? [{ value: view.tld, label: dotted(view.tld) }]
        : []),
    ],
    [tldNames.data, view.tld]
  );

  const { data, previous } = analytics;
  const loading = analytics.isLoading;
  const compareLabel = previous ? compareShortLabel(view.compare) : undefined;
  const subject = view.tld ? dotted(view.tld) : 'Your portfolio';
  const scopeLabel = view.tld ? dotted(view.tld) : 'All TLDs';

  const toggleMetric = (id: MetricId) => setOpenMetric((open) => (open === id ? null : id));
  const metric = (id: MetricId) => ({
    label: METRIC_DEFINITIONS[id].label,
    onSelect: () => toggleMetric(id),
    selected: openMetric === id,
    compareLabel,
  });

  const tldList = portfolio.data ? tldMovers(portfolio.data) : [];
  const registrarList = data ? registrarMovers(data, registrarNames) : [];

  return (
    <div className="flex flex-col gap-10 md:gap-12">
      <PageBar
        title="Portfolio Overview"
        actions={<PinViewButton href={href} label={`${scopeLabel} · ${periodLabel(view.period)}`} />}
      >
        <PageBarDivider />
        <InlineSelect
          label="TLD"
          value={view.tld ?? ALL_TLDS}
          options={tldOptions}
          onChange={(tld) => setView({ tld: tld || null })}
        />
        <InlineSelect<PeriodId>
          label="Reporting period"
          value={view.period}
          options={PERIODS.map((p) => ({ value: p.id, label: p.label }))}
          onChange={(period) => setView({ period })}
        />
        <InlineSelect<CompareId>
          label="Comparison"
          value={view.compare}
          options={COMPARISONS.map((c) => ({ value: c.id, label: c.label }))}
          onChange={(compare) => setView({ compare })}
        />
      </PageBar>

      {analytics.isError ? (
        <DataRefusal
          what="The portfolio figures"
          reason={analytics.errorMessage ?? ''}
          onRetry={() => void analytics.refetch()}
        />
      ) : (
        <>
          {/* The overview in a sentence. On a small screen it leads; on a
              large one the figures do, and it is left to screen readers. */}
          <p className="text-title-md text-foreground md:sr-only" aria-live="polite">
            {data ? headline(data.totals.net_adds, subject, periodPhrase(view.period)) : ' '}
          </p>

          <section aria-label="Portfolio size and direction" className="grid grid-cols-1 items-start gap-y-8 lg:grid-cols-12 lg:gap-x-10">
            <MetricStat
              {...metric('dum')}
              size="hero"
              className="min-w-0 lg:col-span-6"
              loading={loading}
              value={data && formatCount(data.totals.domains_under_management)}
              delta={
                data && previous && (
                  <Delta
                    fraction={relativeChange(
                      data.totals.domains_under_management,
                      previous.totals.domains_under_management
                    )}
                    className="text-mono-md font-semibold"
                  />
                )
              }
            >
              {data && (
                <HorizonChart
                  series={data.series}
                  bucket={data.bucket}
                  label={`Domains under management, ${periodLabel(view.period).toLowerCase()}: from ${formatCount(
                    data.totals.domains_under_management - data.totals.net_adds
                  )} to ${formatCount(data.totals.domains_under_management)}`}
                />
              )}
            </MetricStat>

            <div className="grid min-w-0 grid-cols-2 gap-x-8 gap-y-8 lg:col-span-6">
              <MetricStat
                {...metric('net-adds')}
                size="co-hero"
                loading={loading}
                value={data && formatSigned(data.totals.net_adds)}
                delta={
                  data && previous && (
                    <Delta value={data.totals.net_adds - previous.totals.net_adds} className="text-mono-md" />
                  )
                }
              />
              <MetricStat
                {...metric('net-revenue')}
                compareLabel={undefined}
                size="co-hero"
                value={<NotBuiltYet id="net-transaction-revenue" />}
              />
            </div>
          </section>

          <section aria-label="Vitals" className="flex flex-col gap-5">
            <div className="grid grid-cols-2 gap-x-8 gap-y-7 sm:grid-cols-3 lg:grid-cols-5">
              <MetricStat
                {...metric('registrations')}
                loading={loading}
                value={data && formatCount(data.totals.registrations)}
                delta={
                  data && previous && (
                    <Delta
                      fraction={relativeChange(data.totals.registrations, previous.totals.registrations)}
                      className="font-semibold"
                    />
                  )
                }
              />
              <MetricStat
                {...metric('deletions')}
                loading={loading}
                value={data && formatCount(data.totals.deletions)}
                delta={
                  data && previous && (
                    <Delta
                      fraction={relativeChange(data.totals.deletions, previous.totals.deletions)}
                      moreIs="bad"
                      className="font-semibold"
                    />
                  )
                }
              />
              <MetricStat
                {...metric('active-registrars')}
                loading={loading}
                value={data && formatCount(data.active_registrars)}
                delta={
                  data && previous && (
                    <Delta value={data.active_registrars - previous.active_registrars} className="font-semibold" />
                  )
                }
              />
              <MetricStat
                {...metric('renewal-rate')}
                compareLabel={undefined}
                value={<NotBuiltYet id="renewal-rate" />}
              />
              <MetricStat
                {...metric('premium-revenue')}
                compareLabel={undefined}
                value={<NotBuiltYet id="premium-revenue" />}
              />
            </div>
            {openMetric && (
              <p role="note" className="max-w-2xl border-l-2 border-primary pl-3 text-sm text-muted-foreground">
                <span className="font-semibold text-foreground">{METRIC_DEFINITIONS[openMetric].label}.</span>{' '}
                {METRIC_DEFINITIONS[openMetric].definition}
              </p>
            )}
          </section>

          {view.tld && <TLDConfigBlock tld={view.tld} />}

          <section aria-label="Movers" className="grid grid-cols-1 gap-y-10 lg:grid-cols-12 lg:gap-x-12">
            <div className="min-w-0 lg:col-span-5">
              <MoversHeading
                title="TLD Top Movers"
                total={portfolio.data?.totals.domains_under_management}
                action={
                  view.tld ? (
                    <button
                      type="button"
                      onClick={() => setView({ tld: null })}
                      className="rounded-sm text-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      All TLDs
                    </button>
                  ) : undefined
                }
              />
              {portfolio.isLoading ? (
                <MoversSkeleton />
              ) : tldList.length === 0 ? (
                <EmptyMovers>No TLD holds a domain yet.</EmptyMovers>
              ) : (
                <ul className="flex flex-col divide-y divide-border/60">
                  {tldList.map((m) => (
                    <li key={m.id}>
                      <MoverRow
                        name={m.name}
                        count={m.count}
                        share={m.share}
                        net={m.net}
                        netFraction={m.netFraction}
                        selected={view.tld === m.id}
                        href={hrefFor('/portfolio', { tld: view.tld === m.id ? null : m.id })}
                      />
                    </li>
                  ))}
                </ul>
              )}
            </div>

            <div className="min-w-0 lg:col-span-7">
              <MoversHeading
                title={view.tld ? `Registrars in ${dotted(view.tld)}` : 'Registrars Top Movers'}
                total={data?.totals.domains_under_management}
              />
              {loading ? (
                <MoversSkeleton />
              ) : registrarList.length === 0 ? (
                <EmptyMovers>No registrar holds a domain here yet.</EmptyMovers>
              ) : (
                <>
                  <ul className="flex flex-col divide-y divide-border/60">
                    {registrarList.slice(0, REGISTRAR_MOVERS).map((m) => (
                      <li key={m.id}>
                        <MoverRow name={m.name} count={m.count} share={m.share} net={m.net} netFraction={m.netFraction} />
                      </li>
                    ))}
                  </ul>
                  {registrarList.length > REGISTRAR_MOVERS && (
                    <p className="pt-3 text-sm text-muted-foreground">
                      and {registrarList.length - REGISTRAR_MOVERS} more with smaller movement
                    </p>
                  )}
                </>
              )}
            </div>
          </section>
        </>
      )}
    </div>
  );
}

function MoversHeading({ title, total, action }: { title: string; total?: number; action?: React.ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 pb-1">
      <div className="flex items-baseline gap-3">
        <h2 className="text-title-md text-foreground">{title}</h2>
        {total !== undefined && (
          <span className="font-mono text-mono-sm tabular-nums text-muted-foreground">
            {formatCount(total)} domains
          </span>
        )}
      </div>
      {action}
    </div>
  );
}

function MoversSkeleton() {
  return (
    <div className="flex flex-col gap-5 pt-3">
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className="h-8 w-full" />
      ))}
    </div>
  );
}

function EmptyMovers({ children }: { children: React.ReactNode }) {
  return <p className="py-6 text-sm text-muted-foreground">{children}</p>;
}
