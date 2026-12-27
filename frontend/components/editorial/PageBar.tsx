import type { ReactNode } from 'react';
import Link from 'next/link';
import { cn } from '@/lib/utils';

interface PageBarProps {
  title: string;
  /**
   * The list this page is one entry of, as a link before the title
   * ("TLDs / .example"): the way back from a single record.
   */
  parent?: { href: string; label: string };
  /**
   * The page's lists, as a SegmentedTabsList, beside the title. The Tabs they
   * belong to has to wrap the PageBar and the lists' content.
   */
  tabs?: ReactNode;
  /** What follows the title on its line: the selectors, a match count. */
  children?: ReactNode;
  /** Right-hand side: Export, Pin view. */
  actions?: ReactNode;
  className?: string;
}

/**
 * The line a view opens with: its title, then the choices that shape it,
 * written as part of the same sentence ("Portfolio Overview / All TLDs /
 * Month to date"), and the view's actions on the right.
 *
 * A page made of several lists names them on the same line (`tabs`), so the
 * title, the list shown and the actions read as one bar.
 */
export function PageBar({ title, parent, tabs, children, actions, className }: PageBarProps) {
  // Text sits on the title's baseline; a capsule of tabs is centred on it.
  // With tabs the bar may be pinned, so from md up it stays one row: the
  // capsule gives way and scrolls sideways, the title and actions do not.
  const align = tabs ? 'items-center md:flex-nowrap' : 'items-baseline';
  return (
    <header className={cn('flex flex-wrap justify-between gap-x-8 gap-y-3', align, className)}>
      <div className={cn('flex min-w-0 flex-wrap gap-x-3 gap-y-2', align)}>
        {parent && (
          <span className="flex shrink-0 items-baseline gap-x-3 text-sm">
            <Link
              href={parent.href}
              className="rounded-sm text-muted-foreground transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {parent.label}
            </Link>
            <PageBarDivider />
          </span>
        )}
        <h1 className="shrink-0 text-headline-md font-bold text-foreground">{title}</h1>
        {tabs && <div className="min-w-0 max-w-full md:ml-5">{tabs}</div>}
        {children}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-5">{actions}</div>}
    </header>
  );
}

/** The slash between the title and a selector. */
export function PageBarDivider() {
  return (
    <span aria-hidden="true" className="text-muted-foreground/50">
      /
    </span>
  );
}
