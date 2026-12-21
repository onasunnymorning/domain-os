'use client';

import { AlertTriangle, ExternalLink, Plus } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import type { PublicSuffixRule, TLDReference } from '@/lib/api/reference';
import {
  PUBLIC_SUFFIX_LIST_GUIDELINES,
  PUBLIC_SUFFIX_LIST_LABEL,
  publicSuffixRuleMeaning,
  splitZonesByRegistry,
} from '@/lib/utils/reference';
import { ReferenceSourceLine } from './GTLDContractFacts';

/** How many zones the wizard names before it says "and N more". */
const WIZARD_ZONES = 12;

function zoneLabel(z: PublicSuffixRule): string {
  return z.uLabel ? `.${z.uLabel}` : `.${z.suffix}`;
}

function plural(n: number, one: string, many: string): string {
  return `${n.toLocaleString()} ${n === 1 ? one : many}`;
}

/** A zone as a chip; one the registry already runs says so. */
function ZoneChip({ zone, here }: { zone: PublicSuffixRule; here: boolean }) {
  return (
    <li
      className="inline-flex items-center gap-1 rounded border border-border/60 bg-background px-1.5 py-0.5 font-mono text-[11px]"
      title={zone.uLabel ? `.${zone.suffix}` : undefined}
    >
      {zoneLabel(zone)}
      {here && <span className="font-sans text-[10px] text-muted-foreground">already here</span>}
    </li>
  );
}

/**
 * The lines of a block's heading in the list: usually the registry's name and
 * where its policy is. A line that is a web address is a link.
 */
function ListHeading({ comment }: { comment?: string }) {
  const lines = (comment ?? '').split('\n').filter(Boolean);
  if (lines.length === 0) return null;
  return (
    <div className="space-y-0.5 text-xs text-muted-foreground">
      <p>The list&apos;s own note on it:</p>
      <ul className="space-y-0.5 border-l pl-2">
        {lines.map((line) => (
          <li key={line} className="break-words">
            {/^https?:\/\/\S+$/.test(line) ? (
              <a href={line} target="_blank" rel="noopener noreferrer" className="text-primary hover:underline">
                {line}
              </a>
            ) : (
              line
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

interface PublicSuffixFactsProps {
  reference: TLDReference;
  /** The registry's own TLD names, to mark the zones it already runs. */
  registryTlds?: readonly string[];
  /**
   * True when the registry runs the name itself. Only then is a zone that is
   * missing from the list the registry's to do something about.
   */
  operated?: boolean;
}

/**
 * What the Public Suffix List says about a name: listed or not, by which
 * rule, and for a top-level domain the second-level zones listed under it.
 * The list is a community list and is always named as one (ADR 0027): it is
 * never the word of ICANN, IANA or a registry.
 *
 * Renders nothing when the answer has no such part at all, which is an API
 * older than this page.
 */
export function PublicSuffixFacts({ reference, registryTlds, operated = false }: PublicSuffixFactsProps) {
  if (reference.publicSuffixList === undefined) return null;
  const list = reference.publicSuffixList;
  const facts = reference.publicSuffix ?? null;
  const name = reference.name;

  if (!list || !facts) {
    return <p className="text-sm text-muted-foreground">The Public Suffix List has not been fetched yet.</p>;
  }

  const rules = facts.rules ?? [];
  const zones = facts.zones ?? [];
  const below = name.includes('.');
  const { here } = splitZonesByRegistry(zones, registryTlds);
  const hereSet = new Set(here.map((z) => z.suffix));
  const heading = rules.find((r) => r.comment)?.comment;

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        {facts.listed ? <Badge variant="secondary">Listed</Badge> : <Badge variant="outline">Not listed</Badge>}
        <span className="text-xs text-muted-foreground">
          {facts.listed ? `The list has .${name} as a public suffix.` : `The list does not have .${name} as a public suffix.`}
        </span>
      </div>

      {rules.length > 0 && (
        <ul className="space-y-0.5 text-xs">
          {rules.map((r) => (
            <li key={r.rule} className="font-mono text-foreground">
              {publicSuffixRuleMeaning(r, name)}
            </li>
          ))}
        </ul>
      )}

      {!facts.listed && below && operated && (
        <div className="flex gap-2 rounded-md border border-warning/30 bg-warning/5 px-3 py-2">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" />
          <div className="space-y-1 text-xs text-foreground/80">
            <p>
              Browsers use this list to tell one site from the next. While .{name} is not on it, they treat every name
              registered under it as part of one site and will not isolate cookies between its registrants.
            </p>
            <p>
              The registry that runs a zone can ask for it to be added. This registry does not do that for you:{' '}
              <a
                href={PUBLIC_SUFFIX_LIST_GUIDELINES}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-primary hover:underline"
              >
                the list&apos;s submission guidelines
                <ExternalLink className="h-3 w-3" />
              </a>
            </p>
          </div>
        </div>
      )}

      <ListHeading comment={heading} />

      {zones.length > 0 && (
        <div className="space-y-1.5">
          <p className="text-xs text-muted-foreground">
            {plural(zones.length, 'second-level zone', 'second-level zones')} listed under .{name}
            {here.length > 0 && `, ${here.length.toLocaleString()} of them in this registry`}:
          </p>
          <ul className="flex max-h-40 flex-wrap gap-1 overflow-y-auto" aria-label={`Second-level zones under .${name}`}>
            {zones.map((z) => (
              <ZoneChip key={z.rule} zone={z} here={hereSet.has(z.suffix)} />
            ))}
          </ul>
        </div>
      )}

      <ReferenceSourceLine status={list} className="text-xs text-muted-foreground" />
    </div>
  );
}

interface PublicSuffixHintProps {
  /** The lookup's answer for the name being set up. */
  reference: TLDReference;
  /** The registry's own TLD names, to mark the zones it already runs. */
  registryTlds?: readonly string[];
}

/**
 * What the Public Suffix List adds to the TLD wizard, as information only.
 * For a top-level name: the second-level zones the list knows under it. For
 * a second-level zone: whether the list has it. Nothing here changes what the
 * wizard creates.
 *
 * Renders nothing when the list was never fetched, and for a top-level name
 * with no zones listed: there is nothing to tell.
 */
export function PublicSuffixHint({ reference, registryTlds }: PublicSuffixHintProps) {
  const list = reference.publicSuffixList;
  const facts = reference.publicSuffix;
  if (!list || !facts) return null;
  const name = reference.name;
  const zones = facts.zones ?? [];

  if (name.includes('.')) {
    return (
      <div className="space-y-1.5 rounded-lg border border-border/60 bg-muted/30 p-3 animate-in fade-in duration-200">
        <p className="text-xs text-foreground/80">
          {facts.listed ? (
            <>
              <span className="font-mono">.{name}</span> is on the {PUBLIC_SUFFIX_LIST_LABEL}.
            </>
          ) : (
            <>
              <span className="font-mono">.{name}</span> is not on the {PUBLIC_SUFFIX_LIST_LABEL}. You can still create it;
              browsers will treat the names under it as one site until the list has it.
            </>
          )}
        </p>
        <ReferenceSourceLine status={list} />
      </div>
    );
  }

  if (zones.length === 0) return null;
  const { here } = splitZonesByRegistry(zones, registryTlds);
  const hereSet = new Set(here.map((z) => z.suffix));
  const shown = zones.slice(0, WIZARD_ZONES);

  return (
    <div className="space-y-2 rounded-lg border border-border/60 bg-muted/30 p-3 animate-in fade-in duration-200">
      <p className="text-xs text-foreground/80">
        The {PUBLIC_SUFFIX_LIST_LABEL} knows {plural(zones.length, 'second-level zone', 'second-level zones')} under{' '}
        <span className="font-mono">.{name}</span>. For information: creating .{name} creates none of them.
      </p>
      <ul className="flex flex-wrap gap-1" aria-label={`Second-level zones under .${name}`}>
        {shown.map((z) => (
          <ZoneChip key={z.rule} zone={z} here={hereSet.has(z.suffix)} />
        ))}
      </ul>
      {zones.length > shown.length && (
        <p className="text-[11px] text-muted-foreground">and {(zones.length - shown.length).toLocaleString()} more.</p>
      )}
      <ReferenceSourceLine status={list} />
    </div>
  );
}

interface PublicSuffixZoneOffersProps {
  /** The lookup's answer for the TLD that was just created. */
  reference: TLDReference;
  /**
   * The registry's own TLD names: a zone among them is marked, not offered.
   * Undefined while they are not known (still loading, or not readable):
   * nothing is offered then, since any zone might be one the registry has.
   */
  registryTlds?: readonly string[];
  /** True when the registry's TLD names could not be read. */
  registryTldsFailed?: boolean;
  /** Starts the wizard again for one zone. Nothing is created until it is submitted there. */
  onCreate: (zone: string) => void;
}

/**
 * After a TLD is created: the second-level zones the Public Suffix List knows
 * under it, each offered one at a time through the same wizard. A zone the
 * registry already runs is marked and not offered again. Nothing is created
 * from here: a button only opens the wizard with the name filled in.
 */
export function PublicSuffixZoneOffers({ reference, registryTlds, registryTldsFailed = false, onCreate }: PublicSuffixZoneOffersProps) {
  const list = reference.publicSuffixList;
  const zones = reference.publicSuffix?.zones ?? [];
  if (!list || reference.name.includes('.') || zones.length === 0) return null;
  if (!registryTlds) {
    // Which zones the registry has is not known: offering one it has would
    // only end in a refusal, so none is offered.
    return (
      <div className="space-y-2 rounded-lg border border-border/60 bg-muted/30 p-3">
        <p className="text-xs text-foreground/80">
          The {PUBLIC_SUFFIX_LIST_LABEL} knows {plural(zones.length, 'second-level zone', 'second-level zones')} under{' '}
          <span className="font-mono">.{reference.name}</span>.{' '}
          {registryTldsFailed
            ? 'Which of them this registry already has could not be read, so none is offered here. They are listed on the TLD\'s page.'
            : 'Checking which of them this registry already has.'}
        </p>
        <ReferenceSourceLine status={list} />
      </div>
    );
  }
  const { here, missing } = splitZonesByRegistry(zones, registryTlds);
  const offered = missing.slice(0, WIZARD_ZONES);

  return (
    <div className="space-y-2 rounded-lg border border-border/60 bg-muted/30 p-3">
      <p className="text-xs text-foreground/80">
        The {PUBLIC_SUFFIX_LIST_LABEL} knows {plural(zones.length, 'second-level zone', 'second-level zones')} under{' '}
        <span className="font-mono">.{reference.name}</span>.{' '}
        {missing.length > 0
          ? 'If this registry runs any of them, create them one at a time:'
          : 'This registry already has all of them.'}
      </p>
      {offered.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {offered.map((z) => (
            <Button
              key={z.rule}
              type="button"
              size="sm"
              variant="outline"
              onClick={() => onCreate(z.suffix)}
              className="h-7 gap-1 px-2 font-mono text-[11px]"
              aria-label={`Create .${z.suffix}`}
            >
              <Plus className="h-3 w-3" />
              {zoneLabel(z)}
            </Button>
          ))}
        </div>
      )}
      {missing.length > offered.length && (
        <p className="text-[11px] text-muted-foreground">
          and {(missing.length - offered.length).toLocaleString()} more, listed on the TLD&apos;s page.
        </p>
      )}
      {here.length > 0 && (
        <ul className="flex flex-wrap gap-1" aria-label="Zones already in this registry">
          {here.slice(0, WIZARD_ZONES).map((z) => (
            <ZoneChip key={z.rule} zone={z} here />
          ))}
        </ul>
      )}
      <ReferenceSourceLine status={list} />
    </div>
  );
}
