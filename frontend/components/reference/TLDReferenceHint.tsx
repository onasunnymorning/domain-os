'use client';

import { AlertTriangle, BookOpen } from 'lucide-react';
import { useTLDReference } from '@/lib/hooks/useReference';
import { isReferenceLookupName, gtldContractState, sameOperatorName } from '@/lib/utils/reference';
import { GTLDContractFacts, GTLDContractStateBadge, ReferenceSourceLine } from './GTLDContractFacts';

interface TLDReferenceHintProps {
  /** The TLD name as typed, without a dot. */
  name: string;
  /** The name of the operator chosen for the TLD, to compare with ICANN's. */
  operatorName?: string;
}

/**
 * What ICANN knows about the name being set up, shown beside the form. It
 * informs and never blocks: the registry's own data decides, and a name ICANN
 * does not list, or lists under someone else, can still be created.
 *
 * Renders nothing while loading, when the lookup fails, and when the list was
 * never fetched: a missing suggestion is not an error the administrator has to
 * read.
 */
export function TLDReferenceHint({ name, operatorName }: TLDReferenceHintProps) {
  const lookup = name.trim().toLowerCase();
  const { data } = useTLDReference(lookup, isReferenceLookupName(lookup));

  if (!data || !data.icannGtlds || data.name !== lookup) return null;

  const contract = data.gtldContract;
  if (!contract) {
    return (
      <p className="text-[11px] text-muted-foreground animate-in fade-in duration-200">
        Not in ICANN&apos;s list of contracted gTLDs.
      </p>
    );
  }

  const state = gtldContractState(contract);
  const mismatch =
    !!operatorName && !!contract.registryOperator && !sameOperatorName(operatorName, contract.registryOperator);

  return (
    <div className="rounded-lg border border-border/60 bg-muted/30 p-3 space-y-2.5 animate-in fade-in duration-200">
      <div className="flex flex-wrap items-center gap-2">
        <BookOpen className="h-3.5 w-3.5 text-primary" />
        <span className="text-xs font-medium text-foreground">Known to ICANN</span>
        <GTLDContractStateBadge contract={contract} />
      </div>
      <GTLDContractFacts contract={contract} />
      {(state === 'terminated' || state === 'removed') && (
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
      <ReferenceSourceLine status={data.icannGtlds} />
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
