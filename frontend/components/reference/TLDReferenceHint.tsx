'use client';

import { useEffect, useRef } from 'react';
import { AlertTriangle, BookOpen } from 'lucide-react';
import { useTLDReference } from '@/lib/hooks/useReference';
import { isReferenceLookupName, gtldContractState, sameOperatorName } from '@/lib/utils/reference';
import { GTLDApplicationsHint } from './GTLDApplicationsFacts';
import { GTLDContractFacts, GTLDContractStateBadge, ReferenceSourceLine } from './GTLDContractFacts';

interface TLDReferenceHintProps {
  /** The TLD name as typed, without a dot. */
  name: string;
  /** The name of the operator chosen for the TLD, to compare with ICANN's. */
  operatorName?: string;
  /**
   * Called when a warning appears, in place of the card scrolling itself into
   * view: for a caller that has more to keep in view than the card, such as
   * the button under it.
   */
  onWarning?: () => void;
}

/**
 * What ICANN knows about the name being set up, shown beside the form. It
 * informs and never blocks: the registry's own data decides, and a name ICANN
 * does not list, or lists under someone else, can still be created.
 *
 * For a name with no Registry Agreement it also says who applied for it in
 * the 2026 round, from the applications that are still active; with several
 * active applicants it names them and proposes none.
 *
 * Renders nothing while loading, when the lookup fails, and when no source
 * was ever stored: a missing suggestion is not an error the administrator has
 * to read.
 *
 * A warning is only worth having if it is seen, and the wizards show this in a
 * short scrolling area, so the card brings itself into view whenever it has
 * one to give, or tells the caller that asked to do the scrolling itself.
 */
export function TLDReferenceHint({ name, operatorName, onWarning }: TLDReferenceHintProps) {
  const lookup = name.trim().toLowerCase();
  const { data } = useTLDReference(lookup, isReferenceLookupName(lookup));

  const answered = data && data.name === lookup ? data : null;
  const source = answered?.icannGtlds ?? null;
  const applied = answered?.icannGtldApplications ?? null;
  const applications = applied ? answered?.gtldApplications ?? [] : [];
  const contract = source ? data?.gtldContract ?? null : null;
  const state = contract ? gtldContractState(contract) : null;
  const ended = state === 'terminated' || state === 'removed';
  const mismatch =
    !!contract && !!operatorName && !!contract.registryOperator &&
    !sameOperatorName(operatorName, contract.registryOperator);

  const cardRef = useRef<HTMLDivElement>(null);
  const warning = ended || mismatch ? `${lookup}:${state}:${mismatch ? operatorName : ''}` : '';
  useEffect(() => {
    if (!warning) return;
    if (onWarning) onWarning();
    else cardRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [warning, onWarning]);

  if (!source && !applied) return null;

  if (!contract) {
    return (
      <div className="space-y-1.5 animate-in fade-in duration-200">
        {source && <p className="text-[11px] text-muted-foreground">Not in ICANN&apos;s list of contracted gTLDs.</p>}
        {applied && <GTLDApplicationsHint applications={applications} source={applied} />}
      </div>
    );
  }

  return (
    <div
      ref={cardRef}
      className="rounded-lg border border-border/60 bg-muted/30 p-3 space-y-2.5 animate-in fade-in duration-200"
    >
      <div className="flex flex-wrap items-center gap-2">
        <BookOpen className="h-3.5 w-3.5 text-primary" />
        <span className="text-xs font-medium text-foreground">Known to ICANN</span>
        <GTLDContractStateBadge contract={contract} />
      </div>
      <GTLDContractFacts contract={contract} />
      {ended && (
        <Warning>
          ICANN lists .{contract.name} as {state === 'terminated' ? 'having no agreement in force' : 'removed from the root'}.
          You can still create it here.
        </Warning>
      )}
      {mismatch && (
        <Warning>
          ICANN names <span className="font-medium">{contract.registryOperator}</span> as the operator, not{' '}
          <span className="font-medium">{operatorName}</span>. Check the operator before you continue.
        </Warning>
      )}
      {source && <ReferenceSourceLine status={source} />}
    </div>
  );
}

function Warning({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex gap-2 items-start rounded-md border border-warning/30 bg-warning/5 px-2.5 py-1.5">
      <AlertTriangle className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
      <p className="text-[11px] text-foreground/80">{children}</p>
    </div>
  );
}
