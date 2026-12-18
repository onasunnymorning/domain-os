'use client';

import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { NOT_BUILT_YET, type NotBuiltYetId } from '@/lib/constants/notBuiltYet';
import { cn } from '@/lib/utils';

/**
 * Stands where a figure will be once the backend can supply it: a dash with a
 * sand dot, and on hover or focus what is missing. It is a reminder to us as
 * much as an explanation to the user, so every use names an entry in
 * lib/constants/notBuiltYet.ts.
 */
export function NotBuiltYet({ id, className }: { id: NotBuiltYetId; className?: string }) {
  const entry = NOT_BUILT_YET[id];
  return (
    <TooltipProvider delayDuration={150}>
      <Tooltip>
        <TooltipTrigger asChild>
          <button
            type="button"
            aria-label={`${entry.label}: not built yet`}
            data-not-built-yet={id}
            // A placeholder often sits in a row that opens on click. Reading
            // what is missing must not also open the row.
            onClick={(e) => e.stopPropagation()}
            className={cn(
              'inline-flex cursor-help items-center gap-1.5 rounded-sm text-muted-foreground/70',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
              className
            )}
          >
            <span aria-hidden="true">—</span>
            <span aria-hidden="true" className="size-1.5 rounded-full bg-warning" />
          </button>
        </TooltipTrigger>
        <TooltipContent className="max-w-64">
          <p className="font-semibold">Not built yet</p>
          <p>{entry.needs}</p>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
