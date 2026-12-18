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
  /** When given, the label is a button; pressed, the caller shows the definition. */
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
  const labelText = (
    <span
      className={cn(
        labelClass[size],
        'text-foreground/90 transition-colors duration-(--duration-state-change)',
        onSelect && 'group-hover/label:text-primary',
        selected && 'text-primary'
      )}
    >
      {label}
    </span>
  );

  const delta_ = !loading && delta && (
    <span className="flex flex-wrap items-baseline gap-x-1.5 text-mono-sm">
      {delta}
      {compareLabel && <span className="font-mono text-muted-foreground">{compareLabel}</span>}
    </span>
  );

  return (
    <div className={cn('flex flex-col text-left', size === 'vital' ? 'gap-1' : 'gap-2', className)}>
      {/* Only the label is the button. The figure may hold a control of its
          own (a placeholder's explanation), and a button cannot hold another. */}
      {onSelect ? (
        <button
          type="button"
          onClick={onSelect}
          aria-pressed={selected ?? false}
          aria-label={`${label}: what this counts`}
          className="group/label flex items-center gap-1.5 self-start rounded-sm text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {labelText}
          <Info
            aria-hidden="true"
            className={cn(
              'size-3.5 shrink-0 text-muted-foreground/80 group-hover/label:text-primary',
              selected && 'text-primary'
            )}
          />
        </button>
      ) : (
        labelText
      )}
      {/* The hero sets its change beside the figure; the smaller sizes set it beneath. */}
      <span className={cn('flex', size === 'hero' ? 'flex-wrap items-baseline gap-4' : 'flex-col gap-1')}>
        {loading ? (
          <Skeleton className={cn(size === 'hero' ? 'h-11 w-56' : size === 'co-hero' ? 'h-7 w-28' : 'h-7 w-20')} />
        ) : (
          <span className={cn('font-headline tabular-nums text-foreground', valueClass[size])}>
            {value}
          </span>
        )}
        {delta_}
      </span>
      {children}
    </div>
  );
}
