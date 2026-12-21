'use client';

import { formatDistanceToNow } from 'date-fns';
import { BookOpen } from 'lucide-react';
import { useTLDReference } from '@/lib/hooks/useReference';
import type { RootTLDContact } from '@/lib/api/reference';
import { isReferenceLookupName } from '@/lib/utils/reference';

interface RootContactSuggestionsProps {
  /** The TLD whose contacts at IANA are offered: lower-case, without a dot. */
  tld: string;
  /** Called with the email of the contact picked. Nothing is filled in until then. */
  onPickEmail: (email: string) => void;
  disabled?: boolean;
}

function age(value: string): string {
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? 'at an unknown time' : formatDistanceToNow(d, { addSuffix: true });
}

/**
 * The contacts IANA publishes for a TLD, offered under a contact-email field.
 * Each is a labelled suggestion that shows the organisation it belongs to
 * (ADR 0027): picking one fills the email in, ignoring them changes nothing,
 * and the administrator can still edit what was filled in.
 *
 * Renders nothing while loading, when the lookup fails, and when IANA's
 * record of the TLD was never read or names no contact with an email.
 */
export function RootContactSuggestions({ tld, onPickEmail, disabled }: RootContactSuggestionsProps) {
  const name = tld.trim().toLowerCase();
  const { data } = useTLDReference(name, isReferenceLookupName(name));
  const record = data && data.name === name ? data.rootTld?.record ?? null : null;
  if (!record) return null;

  const seen = new Set<string>();
  const contacts: { role: string; contact: RootTLDContact; email: string }[] = [];
  for (const [role, contact] of [
    ['Administrative contact', record.administrative],
    ['Technical contact', record.technical],
  ] as const) {
    const email = contact?.email?.trim();
    if (!contact || !email || seen.has(email.toLowerCase())) continue;
    seen.add(email.toLowerCase());
    contacts.push({ role, contact, email });
  }
  if (contacts.length === 0) return null;

  return (
    <div className="rounded-lg border border-border/60 bg-muted/30 p-2 space-y-1 animate-in fade-in duration-200">
      <p className="flex items-start gap-1.5 px-1 text-[11px] text-muted-foreground">
        <BookOpen className="h-3 w-3 text-primary shrink-0 mt-0.5" />
        <span>
          Suggestions from IANA&apos;s record of <span className="font-mono">.{name}</span>. Pick one to use its email, or
          type your own.
        </span>
      </p>
      <ul className="space-y-0.5">
        {contacts.map(({ role, contact, email }) => (
          <li key={email}>
            <button
              type="button"
              disabled={disabled}
              onClick={() => onPickEmail(email)}
              className="flex w-full flex-col gap-0.5 rounded-md px-2 py-1.5 text-left text-xs hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
            >
              <span className="text-[11px] text-muted-foreground">
                {role}: {contact.organisation?.trim() || 'no organisation given'}
              </span>
              <span className="min-w-0 break-all font-medium text-foreground">{email}</span>
            </button>
          </li>
        ))}
      </ul>
      <p className="px-1 text-[11px] text-muted-foreground">Source: IANA RDAP record, read {age(record.fetchedAt)}</p>
    </div>
  );
}
