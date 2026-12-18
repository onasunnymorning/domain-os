'use client';

import type { ReactNode } from 'react';
import { Info } from 'lucide-react';
import { Skeleton } from '@/components/ui/skeleton';
import { cn } from '@/lib/utils';

export type MetricSize = 'hero' | 'co-hero' | 'vital';

const valueClass: Record<MetricSize, string> = {
  hero: 'text-[44px] font-extrabold leading-none tracking-tight',
  'co-hero': 'text-[28px] font-bold leading-none tracking-tight',
  vital: 'text-headline-md font-bold',
};

const labelClass: Record<MetricSize, string> = {
  hero: 'font-headline text-xl font-semibold',
  'co-hero': 'font-headline text-title-md',
  vital: 'text-label-lg',
};

interface MetricStatProps {
  label: string;
  /** The figure, already formatted, or a placeholder such as <NotBuiltYet />. */
  value: ReactNode;
  /** The change against the comparison, usually a <Delta />. */
  delta?: ReactNode;
  /** What the change is measured against: "vs prev. period". */
  compareLabel?: string;
  size?: MetricSize;
  loading?: boolean;
  /** When given, the metric is a button; pressed shows its definition. */
  onSelect?: () => void;
  selected?: boolean;
  /** Drawn under the figure: the hero's chart. */
  children?: ReactNode;
  className?: string;
}

/**
 * One figure, set as type and not as a card: a label, the number in the
 * headline face, and how it changed. Three sizes for the three tiers of the
 * overview.
 */
export function MetricStat({
  label,
  value,
  delta,
  compareLabel,
  size = 'vital',
  loading,
  onSelect,
  selected,
  children,
  className,
}: MetricStatProps) {
  const body = (
    <>
      <span className="flex items-center gap-1.5">
        <span
          className={cn(
            labelClass[size],
            'text-foreground/90 transition-colors duration-(--duration-state-change)',
            onSelect && 'group-hover:text-primary',
            selected && 'text-primary'
          )}
        >
          {label}
        </span>
        {onSelect && (
          <Info
            aria-hidden="true"
            className={cn(
              'size-3.5 text-muted-foreground/80 group-hover:text-primary',
              selected && 'text-primary'
            )}
          />
        )}
      </span>
      <span className={cn('flex flex-wrap items-baseline', size === 'hero' ? 'gap-4' : 'gap-x-3 gap-y-1')}>
        {loading ? (
          <Skeleton className={cn(size === 'hero' ? 'h-11 w-56' : size === 'co-hero' ? 'h-7 w-28' : 'h-7 w-20')} />
        ) : (
          <span className={cn('font-headline tabular-nums text-foreground', valueClass[size])}>
            {value}
          </span>
        )}
        {!loading && delta && (
          <span className="flex items-baseline gap-1.5 text-mono-sm">
            {delta}
            {compareLabel && (
              <span className="font-mono text-muted-foreground">{compareLabel}</span>
            )}
          </span>
        )}
      </span>
      {children}
    </>
  );

  const layout = cn('group flex flex-col text-left', size === 'vital' ? 'gap-1' : 'gap-2', className);

  if (!onSelect) {
    return <div className={layout}>{body}</div>;
  }
  return (
    <button
      type="button"
      onClick={onSelect}
      aria-pressed={selected ?? false}
      className={cn(
        layout,
        'rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
      )}
    >
      {body}
    </button>
  );
}
