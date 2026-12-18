import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

interface PageBarProps {
  title: string;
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
 */
export function PageBar({ title, children, actions, className }: PageBarProps) {
  return (
    <header className={cn('flex flex-wrap items-baseline justify-between gap-x-8 gap-y-3', className)}>
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-2">
        <h1 className="text-headline-md font-bold text-foreground">{title}</h1>
        {children}
      </div>
      {actions && <div className="flex items-center gap-5">{actions}</div>}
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
