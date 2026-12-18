'use client';

import { Search, X } from 'lucide-react';
import { cn } from '@/lib/utils';

interface InlineSearchProps {
  value: string;
  onChange: (value: string) => void;
  /** What is searched, for the placeholder and assistive technology: "TLDs". */
  label: string;
  className?: string;
}

/** A search field with no box: an icon, the text, and a hairline when focused. */
export function InlineSearch({ value, onChange, label, className }: InlineSearchProps) {
  return (
    <div
      className={cn(
        'flex items-center gap-2 border-b border-transparent pb-0.5 text-sm',
        'transition-colors duration-(--duration-state-change) focus-within:border-primary',
        className
      )}
    >
      <Search aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <input
        type="search"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-label={`Search ${label}`}
        placeholder={`Search ${label}`}
        className="w-40 min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted-foreground/70 [&::-webkit-search-cancel-button]:hidden"
      />
      {value && (
        <button
          type="button"
          aria-label="Clear search"
          onClick={() => onChange('')}
          className="rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <X aria-hidden="true" className="size-3.5" />
        </button>
      )}
    </div>
  );
}
