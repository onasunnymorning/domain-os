'use client';

import { Search, X } from 'lucide-react';
import { cn } from '@/lib/utils';

interface InlineSearchProps {
  value: string;
  onChange: (value: string) => void;
  /** What is searched, for the placeholder and assistive technology: "TLDs". */
  label: string;
  /**
   * The key that brings the caret here, shown as a hint while the field is
   * empty. The page binds it (useSearchShortcut); this only announces it.
   */
  shortcut?: string;
  /** Drawn as a well, for a field that leads a FilterBar. */
  inset?: boolean;
  className?: string;
}

/**
 * A search field with no box: an icon, the text, and a hairline when focused.
 * Inset, it is a rounded well instead, whose edge lights when focused.
 */
export function InlineSearch({ value, onChange, label, shortcut, inset, className }: InlineSearchProps) {
  return (
    <div
      className={cn(
        'group flex items-center gap-2 text-sm',
        'transition-colors duration-(--duration-state-change) focus-within:border-primary',
        inset
          ? 'h-9 rounded-full border border-(--glass-well-border) bg-(--glass-well) px-3.5'
          : 'border-b border-transparent pb-0.5',
        className
      )}
    >
      <Search aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <input
        type="search"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-label={`Search ${label}`}
        aria-keyshortcuts={shortcut}
        placeholder={`Search ${label}`}
        className="w-40 min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted-foreground/70 [&::-webkit-search-cancel-button]:hidden"
      />
      {shortcut && !value && (
        <kbd
          aria-hidden="true"
          className="rounded-sm border border-border px-1.5 font-mono text-[11px] leading-5 text-muted-foreground group-focus-within:hidden"
        >
          {shortcut}
        </kbd>
      )}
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
