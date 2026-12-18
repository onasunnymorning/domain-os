import type { ReactNode } from 'react';
import Link from 'next/link';
import { cn } from '@/lib/utils';
import { formatCount } from '@/lib/portfolio/format';
import { Delta } from './Delta';

interface MoverRowProps {
  name: string;
  /** Domains under management. */
  count: number;
  /** Share of the list's total, 0 to 1. Sets the bar's length. */
  share: number;
  /** Net adds over the period. */
  net: number;
  /** Net adds as a fraction of where the period started, when known. */
  netFraction?: number | null;
  /** Makes the row a link: a TLD row opens that TLD. */
  href?: string;
  /** The row the view is narrowed to. */
  selected?: boolean;
  /** Replaces the name, e.g. to add a secondary line. */
  children?: ReactNode;
}

/**
 * One line of a movers list: who, how much they hold, what share that is, and
 * how they moved. The bar is the share; its colour says nothing, the delta
 * carries the direction.
 */
export function MoverRow({ name, count, share, net, netFraction, href, selected, children }: MoverRowProps) {
  // A share of nothing (0 / 0) is not a number; it is drawn as no share.
  const percent = Number.isFinite(share) ? Math.round(Math.max(0, Math.min(1, share)) * 100) : 0;

  const body = (
    <>
      <span className="flex items-baseline justify-between gap-4">
        <span className="flex min-w-0 items-baseline gap-3">
          <span
            className={cn(
              'truncate font-headline text-title-md transition-colors duration-(--duration-state-change)',
              href && 'group-hover:text-primary',
              selected ? 'text-primary' : 'text-foreground'
            )}
          >
            {children ?? name}
          </span>
          <span className="shrink-0 font-mono text-mono-sm tabular-nums text-muted-foreground">
            {formatCount(count)} · {percent}%
          </span>
        </span>
        <Delta value={net} fraction={netFraction} className="shrink-0 text-mono-md" />
      </span>
      <span aria-hidden="true" className="block h-0.5 w-full overflow-hidden rounded-full bg-border">
        <span
          className={cn('block h-full rounded-full', selected ? 'bg-primary' : 'bg-primary/50')}
          style={{ width: `${percent}%` }}
        />
      </span>
    </>
  );

  const layout = 'group flex flex-col gap-2 py-3';
  if (href) {
    return (
      <Link
        href={href}
        aria-current={selected ? 'true' : undefined}
        className={cn(layout, 'rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring')}
      >
        {body}
      </Link>
    );
  }
  return <div className={layout}>{body}</div>;
}
