'use client';

import { forwardRef } from 'react';
import { Search, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import type { WorkflowFilter, WorkflowKind } from '@/lib/workflows/catalog';

interface WorkflowFiltersProps {
  filter: WorkflowFilter;
  onChange: (filter: WorkflowFilter) => void;
  areas: { area: string; count: number }[];
  /** Enter in the search box: launch the first workflow listed. */
  onSubmit: () => void;
}

const KINDS: { kind: WorkflowKind; label: string }[] = [
  { kind: 'all', label: 'All' },
  { kind: 'on-demand', label: 'On demand' },
  { kind: 'scheduled', label: 'Scheduled' },
];

export const WorkflowFilters = forwardRef<HTMLInputElement, WorkflowFiltersProps>(
  function WorkflowFilters({ filter, onChange, areas, onSubmit }, searchRef) {
    return (
      <div className="space-y-3">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <div className="relative flex-1">
            <Search
              aria-hidden="true"
              className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              ref={searchRef}
              type="search"
              value={filter.query}
              onChange={(e) => onChange({ ...filter, query: e.target.value })}
              onKeyDown={(e) => {
                // A held key or an IME confirming its text is not a request to launch.
                if (e.repeat || e.nativeEvent.isComposing) return;
                if (e.key === 'Enter') {
                  e.preventDefault();
                  onSubmit();
                } else if (e.key === 'Escape' && filter.query !== '') {
                  e.preventDefault();
                  onChange({ ...filter, query: '' });
                }
              }}
              placeholder="escrow, fx rates, tmch"
              aria-label="Search workflows"
              aria-keyshortcuts="/"
              className="pl-9 pr-9 [&::-webkit-search-cancel-button]:hidden"
            />
            {filter.query === '' ? (
              <kbd
                aria-hidden="true"
                className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 rounded border px-1.5 font-mono text-[11px] text-muted-foreground"
              >
                /
              </kbd>
            ) : (
              <button
                type="button"
                onClick={() => onChange({ ...filter, query: '' })}
                aria-label="Clear search"
                className="absolute right-2 top-1/2 -translate-y-1/2 rounded-sm p-1 text-muted-foreground hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            )}
          </div>

          <div role="group" aria-label="Kind of workflow" className="flex shrink-0">
            {KINDS.map(({ kind, label }, i) => (
              <Button
                key={kind}
                type="button"
                size="sm"
                variant={filter.kind === kind ? 'secondary' : 'outline'}
                aria-pressed={filter.kind === kind}
                onClick={() => onChange({ ...filter, kind })}
                className={cn(
                  'h-9 rounded-none',
                  i === 0 && 'rounded-l-md',
                  i === KINDS.length - 1 && 'rounded-r-md',
                  i > 0 && '-ml-px'
                )}
              >
                {label}
              </Button>
            ))}
          </div>
        </div>

        {areas.length > 1 && (
          <div role="group" aria-label="Area" className="flex flex-wrap gap-1.5">
            {areas.map(({ area, count }) => {
              const selected = filter.area === area;
              return (
                <Button
                  key={area}
                  type="button"
                  size="sm"
                  variant={selected ? 'secondary' : 'outline'}
                  aria-pressed={selected}
                  onClick={() => onChange({ ...filter, area: selected ? null : area })}
                  className="h-7 gap-1.5 px-2.5 text-xs font-normal"
                >
                  {area}
                  <span className="tabular-nums text-muted-foreground">{count}</span>
                </Button>
              );
            })}
          </div>
        )}
      </div>
    );
  }
);
