'use client';

import type { ReactNode } from 'react';
import Link from 'next/link';
import { Cell, Pie, PieChart, Tooltip } from 'recharts';
import { MetricStat } from '@/components/editorial';
import { useDomainCount } from '@/lib/hooks/useDomains';
import { useNNDNCount } from '@/lib/hooks/useNNDNs';
import { formatCompactNumber } from '@/lib/utils/numberUtils';

/** One registrar's domains under the TLD. */
export interface RegistrarShare {
  name: string;
  clid: string;
  value: number;
}

interface TLDFiguresProps {
  tldName: string;
  registrarCount: number;
  /** Every accredited registrar's domains under the TLD, largest first. */
  shares: RegistrarShare[];
  /** Shows the accredited registrars: the registrar figure and the share lead there. */
  onShowRegistrars: () => void;
}

/** How many registrars the share is drawn for before the rest become "Other". */
const SLICES = 10;

// Slices take the five chart tokens in turn, then the same five again at
// reduced strength, so up to ten slices keep neighbours apart without leaving
// the palette.
const CHART_TOKENS = ['--chart-1', '--chart-2', '--chart-3', '--chart-4', '--chart-5'];
const COLORS = [
  ...CHART_TOKENS.map((t) => `var(${t})`),
  ...CHART_TOKENS.map((t) => `color-mix(in srgb, var(${t}) 55%, transparent)`),
];

const figureLink =
  'rounded-sm transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring';

/** A count as its figure: compact, with the exact number on hover. */
function count(n: number | undefined, failed: boolean): ReactNode {
  if (failed) return <span className="font-sans text-sm font-normal text-destructive">Could not be read</span>;
  return <span title={(n ?? 0).toLocaleString('en-US')}>{formatCompactNumber(n ?? 0)}</span>;
}

function ShareTooltip({ active, payload }: { active?: boolean; payload?: { payload: RegistrarShare }[] }) {
  if (!active || !payload?.length) return null;
  const slice = payload[0].payload;
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm font-medium text-popover-foreground shadow-md">
      {slice.clid === 'other' ? 'Other' : slice.clid} ({slice.value.toLocaleString('en-US')})
    </div>
  );
}

/** Who holds the TLD's domains, as a small pie beside what it shows. */
function Share({ shares, onSelect }: { shares: RegistrarShare[]; onSelect: () => void }) {
  const held = shares.filter((s) => s.value > 0);
  const slices = held.slice(0, SLICES);
  const rest = held.slice(SLICES).reduce((sum, s) => sum + s.value, 0);
  if (rest > 0) slices.push({ name: 'Other', clid: 'other', value: rest });

  return (
    <div className="flex items-center gap-3">
      <div className="size-12 shrink-0">
        {slices.length === 0 ? (
          <div aria-hidden="true" className="size-full rounded-full border border-dashed border-border" />
        ) : (
          <PieChart width={48} height={48}>
            <Pie data={slices} cx="50%" cy="50%" innerRadius={0} outerRadius={24} dataKey="value" nameKey="name" stroke="none">
              {slices.map((s, i) => (
                <Cell key={s.clid} fill={COLORS[i % COLORS.length]} />
              ))}
            </Pie>
            <Tooltip content={<ShareTooltip />} />
          </PieChart>
        )}
      </div>
      <div className="flex flex-col gap-1 text-left">
        <button type="button" onClick={onSelect} className={`${figureLink} self-start font-headline text-title-md text-foreground/90`}>
          DUMs share
        </button>
        <span className="text-sm text-muted-foreground">
          {slices.length === 0 ? 'No domains yet' : `Top ${Math.min(held.length, SLICES)} registrars`}
        </span>
      </div>
    </div>
  );
}

/**
 * A TLD's figures, set as type under its title: the domains it holds, the
 * names it keeps back, the registrars accredited for it and how its domains
 * are shared among them. Each leads to the list it counts.
 */
export function TLDFigures({ tldName, registrarCount, shares, onShowRegistrars }: TLDFiguresProps) {
  const domains = useDomainCount({ tld_equals: tldName });
  const reserved = useNNDNCount({ tld_equals: tldName });
  const tld = encodeURIComponent(tldName);

  return (
    <div className="grid grid-cols-2 gap-x-10 gap-y-6 md:flex md:flex-wrap md:items-start md:gap-x-16">
      <MetricStat
        size="co-hero"
        label="Domains"
        loading={domains.isLoading}
        value={
          <Link href={`/domains?tld=${tld}`} className={figureLink}>
            {count(domains.data?.Count, Boolean(domains.error))}
          </Link>
        }
      />
      <MetricStat
        size="co-hero"
        label="Reserved inventory"
        loading={reserved.isLoading}
        value={
          <Link href={`/nndns?tld=${tld}`} className={figureLink}>
            {count(reserved.data?.Count, Boolean(reserved.error))}
          </Link>
        }
      />
      <MetricStat
        size="co-hero"
        label="Accredited registrars"
        value={
          <button type="button" onClick={onShowRegistrars} className={figureLink}>
            {count(registrarCount, false)}
          </button>
        }
      />
      <div className="col-span-2 md:col-span-1">
        <Share shares={shares} onSelect={onShowRegistrars} />
      </div>
    </div>
  );
}
