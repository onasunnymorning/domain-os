'use client';

import { useState } from 'react';
import { Check, ChevronDown } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { cn } from '@/lib/utils';

export interface InlineOption<T extends string> {
  value: T;
  label: string;
  /** Shown to the right of the label: a count, a type. */
  hint?: string;
}

interface InlineSelectProps<T extends string> {
  /** What is being chosen, for assistive technology: "Reporting period". */
  label: string;
  value: T;
  options: InlineOption<T>[];
  onChange: (value: T) => void;
  /** Text before the value in the trigger, as in "Type: All". */
  prefix?: string;
  /**
   * Puts a field above the options that narrows them as it is typed in, for
   * a list too long to read through: every registrar, every TLD.
   */
  searchable?: boolean;
  className?: string;
}

/**
 * A choice written into the line of text it belongs to: no box around the
 * trigger, only the current value and a chevron. Opens a short list.
 *
 * Used for the TLD, the period and the comparison in a page bar, and for the
 * facets above a directory.
 */
export function InlineSelect<T extends string>({
  label,
  value,
  options,
  onChange,
  prefix,
  searchable,
  className,
}: InlineSelectProps<T>) {
  const [open, setOpen] = useState(false);
  const [term, setTerm] = useState('');
  const current = options.find((o) => o.value === value);
  const needle = term.trim().toLowerCase();
  const shown =
    searchable && needle
      ? options.filter(
          (o) => o.label.toLowerCase().includes(needle) || o.value.toLowerCase().includes(needle)
        )
      : options;
  // Each opening starts from the whole list.
  const onOpenChange = (next: boolean) => {
    setOpen(next);
    if (!next) setTerm('');
  };

  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label={`${label}: ${current?.label ?? value}`}
          className={cn(
            'group inline-flex items-center gap-1 rounded-sm text-left text-muted-foreground',
            'transition-colors duration-(--duration-state-change) hover:text-primary',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            'data-[state=open]:text-primary',
            className
          )}
        >
          {prefix && <span className="text-muted-foreground/70">{prefix}</span>}
          <span className="text-foreground group-hover:text-primary group-data-[state=open]:text-primary">
            {current?.label ?? value}
          </span>
          <ChevronDown aria-hidden="true" className="size-3.5 shrink-0" />
        </button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-auto min-w-52 p-1">
        {searchable && (
          <input
            type="search"
            value={term}
            onChange={(e) => setTerm(e.target.value)}
            aria-label={`Search ${label}`}
            placeholder="Search"
            className="mb-1 w-full border-b border-border bg-transparent px-2.5 py-1.5 text-sm outline-none placeholder:text-muted-foreground/70 focus:border-primary [&::-webkit-search-cancel-button]:hidden"
          />
        )}
        {/* A long list (every TLD of a large portfolio) scrolls inside the
            popover instead of running off the screen. */}
        <div
          role="listbox"
          aria-label={label}
          className="flex max-h-[min(22rem,var(--radix-popover-content-available-height))] flex-col overflow-y-auto"
        >
          {shown.map((option) => {
            const selected = option.value === value;
            return (
              <button
                key={option.value}
                type="button"
                role="option"
                aria-selected={selected}
                onClick={() => {
                  onChange(option.value);
                  onOpenChange(false);
                }}
                className={cn(
                  'flex items-center justify-between gap-6 rounded-sm px-2.5 py-1.5 text-left text-sm',
                  'hover:bg-accent focus-visible:bg-accent focus-visible:outline-none',
                  selected && 'text-primary'
                )}
              >
                <span className="flex items-center gap-2">
                  <Check
                    aria-hidden="true"
                    className={cn('size-3.5', selected ? 'opacity-100' : 'opacity-0')}
                  />
                  {option.label}
                </span>
                {option.hint && (
                  <span className="font-mono text-xs tabular-nums text-muted-foreground">
                    {option.hint}
                  </span>
                )}
              </button>
            );
          })}
          {shown.length === 0 && (
            <span className="px-2.5 py-1.5 text-sm text-muted-foreground">Nothing matches</span>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
