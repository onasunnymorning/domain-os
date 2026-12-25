'use client';

import type { ComponentProps } from 'react';
import { TabsList, TabsTrigger } from '@/components/ui/tabs';
import { cn } from '@/lib/utils';

/**
 * The lists of a page as one segmented control on glass: every list is a
 * segment in the same capsule, and the one shown is raised. Used with the
 * Tabs and TabsContent of components/ui/tabs.
 */
export function SegmentedTabsList({ className, ...props }: ComponentProps<typeof TabsList>) {
  return (
    <TabsList
      className={cn(
        'glass h-auto w-fit max-w-full justify-start gap-1 overflow-x-auto rounded-full p-1',
        className
      )}
      {...props}
    />
  );
}

/**
 * One segment. The selected one is read from aria-selected, not data-state:
 * a segment can also be a tooltip's trigger, and the tooltip writes its own
 * open/closed over data-state.
 */
export function SegmentedTabsTrigger({ className, ...props }: ComponentProps<typeof TabsTrigger>) {
  return (
    <TabsTrigger
      className={cn(
        'h-9 flex-none items-center gap-2 rounded-full border-0 px-4 text-[15px] font-normal',
        'text-muted-foreground hover:text-primary dark:text-muted-foreground',
        // Important, to win over the fill and shadow the base trigger sets
        // from data-state when no tooltip has taken that attribute over.
        'aria-selected:bg-(--glass-selected)! aria-selected:font-semibold aria-selected:text-foreground',
        'aria-selected:shadow-[inset_0_1px_0_var(--glass-highlight),0_1px_3px_var(--glass-shadow)]!',
        'dark:aria-selected:text-foreground',
        className
      )}
      {...props}
    />
  );
}
