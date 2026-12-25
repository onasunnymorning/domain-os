import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

interface FilterBarProps {
  /** What the controls filter, for assistive technology: "Filter registrars". */
  label: string;
  children: ReactNode;
  className?: string;
}

/**
 * The line of search and facets above a list, on a pane of glass so it stands
 * out of the page. The controls inside stay text (InlineSelect, text buttons);
 * the search field leads, as a well (InlineSearch's `inset`).
 */
export function FilterBar({ label, children, className }: FilterBarProps) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn(
        'glass flex flex-wrap items-center gap-x-6 gap-y-2 rounded-3xl py-2 pl-2 pr-5 text-sm',
        className
      )}
    >
      {children}
    </div>
  );
}
