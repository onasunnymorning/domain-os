'use client';

import { BookOpen } from 'lucide-react';
import { useDebounce } from '@/lib/hooks/useDebounce';
import { useReferenceOperators } from '@/lib/hooks/useReference';
import type { ReferenceOperator } from '@/lib/api/reference';

/** A search shorter than this matches too much to be a suggestion. */
const MIN_SEARCH = 2;
const PAGE_SIZE = 5;

interface ReferenceOperatorSuggestionsProps {
  /** What the administrator has typed as the company name so far. */
  search: string;
  /** Called when a suggestion is picked. Nothing is filled in until then. */
  onPick: (operator: ReferenceOperator) => void;
}

/**
 * Operators ICANN lists whose name matches what is being typed, offered under
 * the company-name field. Picking one fills the name in exactly as ICANN
 * writes it and remembers its gTLDs; ignoring the list changes nothing.
 *
 * Renders nothing when there is no match or the lookup fails.
 */
export function ReferenceOperatorSuggestions({ search, onPick }: ReferenceOperatorSuggestionsProps) {
  const term = useDebounce(search.trim(), 300);
  const enabled = term.length >= MIN_SEARCH;
  const { data } = useReferenceOperators(term, PAGE_SIZE, enabled);

  const operators = enabled ? (data?.Data ?? []) : [];
  if (operators.length === 0) return null;
  const more = !!data?.Meta?.PageCursor;

  return (
    <div className="rounded-lg border border-border/60 bg-muted/30 p-2 space-y-1 animate-in fade-in duration-200">
      <p className="flex items-center gap-1.5 px-1 text-[11px] text-muted-foreground">
        <BookOpen className="h-3 w-3 text-primary" />
        Known to ICANN. Pick one to use its name as ICANN writes it.
      </p>
      <ul className="space-y-0.5">
        {operators.map((op) => (
          <li key={op.name}>
            <button
              type="button"
              onClick={() => onPick(op)}
              className="flex w-full items-baseline justify-between gap-3 rounded-md px-2 py-1.5 text-left text-xs hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <span className="min-w-0 truncate font-medium text-foreground">{op.name}</span>
              <span className="shrink-0 text-muted-foreground">
                {op.tlds.length} {op.tlds.length === 1 ? 'gTLD' : 'gTLDs'}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {more && <p className="px-1 text-[11px] text-muted-foreground">More match. Keep typing to narrow the list.</p>}
    </div>
  );
}
