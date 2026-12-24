'use client';

import { formatDistanceToNow } from 'date-fns';
import { BookOpen } from 'lucide-react';
import { useTLDReference } from '@/lib/hooks/useReference';
import { isReferenceLookupName, referencePhoneToE164 } from '@/lib/utils/reference';

interface RootDetailSuggestionsProps {
  /** The TLD whose record at IANA is read: lower-case, without a dot. */
  tld: string;
  /** Which field the suggestions are for. */
  field: 'url' | 'phone';
  /** Called with the value picked. Nothing is filled in until then. */
  onPick: (value: string) => void;
  disabled?: boolean;
}

function age(value: string): string {
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? 'at an unknown time' : formatDistanceToNow(d, { addSuffix: true });
}

/**
 * What IANA publishes for a TLD that fits an operator's website or phone
 * field, offered under that field as labelled suggestions (ADR 0027):
 * picking one fills it in, ignoring them changes nothing, and the
 * administrator can still edit what was filled in.
 *
 * The record belongs to the TLD, not to the operator: the website is the
 * TLD's registration site, and a phone number is shown with the contact's
 * organisation, which may be a back-end provider. A number is offered in
 * the registry's own form, and left out when it cannot be put in it.
 *
 * Renders nothing while loading, when the lookup fails, and when IANA's
 * record of the TLD was never read or has nothing for the field.
 */
export function RootDetailSuggestions({ tld, field, onPick, disabled }: RootDetailSuggestionsProps) {
  const name = tld.trim().toLowerCase();
  const { data } = useTLDReference(name, isReferenceLookupName(name));
  const record = data && data.name === name ? data.rootTld?.record ?? null : null;
  if (!record) return null;

  const options: { label: string; value: string }[] = [];
  if (field === 'url') {
    const url = record.registryUrl?.trim();
    if (url && /^https?:\/\//i.test(url)) options.push({ label: 'Registration site', value: url });
  } else {
    const seen = new Set<string>();
    for (const [role, contact] of [
      ['Administrative contact', record.administrative],
      ['Technical contact', record.technical],
    ] as const) {
      const phone = referencePhoneToE164(contact?.phone);
      if (!contact || !phone || seen.has(phone)) continue;
      seen.add(phone);
      options.push({ label: `${role}: ${contact.organisation?.trim() || 'no organisation given'}`, value: phone });
    }
  }
  if (options.length === 0) return null;

  return (
    <div className="rounded-lg border border-border/60 bg-muted/30 p-2 space-y-1 animate-in fade-in duration-200">
      <p className="flex items-start gap-1.5 px-1 text-[11px] text-muted-foreground">
        <BookOpen className="h-3 w-3 text-primary shrink-0 mt-0.5" />
        <span>
          {options.length === 1 ? 'Suggestion' : 'Suggestions'} from IANA&apos;s record of{' '}
          <span className="font-mono">.{name}</span>. Pick to use it, or type your own.
        </span>
      </p>
      <ul className="space-y-0.5">
        {options.map(({ label, value }) => (
          <li key={value}>
            <button
              type="button"
              disabled={disabled}
              onClick={() => onPick(value)}
              className="flex w-full flex-col gap-0.5 rounded-md px-2 py-1.5 text-left text-xs hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
            >
              <span className="text-[11px] text-muted-foreground">{label}</span>
              <span className="min-w-0 break-all font-medium text-foreground">{value}</span>
            </button>
          </li>
        ))}
      </ul>
      <p className="px-1 text-[11px] text-muted-foreground">Source: IANA RDAP record, read {age(record.fetchedAt)}</p>
    </div>
  );
}
