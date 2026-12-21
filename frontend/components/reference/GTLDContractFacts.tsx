'use client';

import { formatDistanceToNow } from 'date-fns';
import { Badge } from '@/components/ui/badge';
import type { GTLDContract, ReferenceSetStatus } from '@/lib/api/reference';
import { GTLD_APPLICATIONS_SOURCE, gtldContractState, referenceDate, referenceSourceLabel } from '@/lib/utils/reference';

function age(value: string): string {
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? 'at an unknown time' : formatDistanceToNow(d, { addSuffix: true });
}

/**
 * Where a fact came from and how old it is. Every reference fact on screen
 * carries one (ADR 0027): the data is a copy, and a copy has an age.
 */
export function ReferenceSourceLine({ status, className }: { status: ReferenceSetStatus; className?: string }) {
  // An uploaded source has one time, the upload: its publisher gives none.
  if (status.source === GTLD_APPLICATIONS_SOURCE) {
    return (
      <p className={className ?? 'text-[11px] text-muted-foreground'}>
        Source: {referenceSourceLabel(status.source)}, uploaded {age(status.fetchedAt)}
      </p>
    );
  }
  return (
    <p className={className ?? 'text-[11px] text-muted-foreground'}>
      Source: {referenceSourceLabel(status.source)}, published {age(status.generatedAt)}, checked {age(status.fetchedAt)}
    </p>
  );
}

/** The state of a contracted gTLD as one badge. */
export function GTLDContractStateBadge({ contract }: { contract: GTLDContract }) {
  switch (gtldContractState(contract)) {
    case 'terminated':
      return <Badge variant="destructive">Agreement terminated</Badge>;
    case 'removed':
      return <Badge variant="destructive">Removed from the root</Badge>;
    case 'delegated':
      return <Badge variant="secondary">Delegated</Badge>;
    default:
      return <Badge variant="outline">Contracted, not yet delegated</Badge>;
  }
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex gap-2 text-xs">
      <dt className="w-36 shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-words text-foreground">{children}</dd>
    </div>
  );
}

/**
 * What ICANN's gtlds.json says about one gTLD: operator, dates and flags.
 * Read-only; the caller decides what, if anything, to do with it.
 */
export function GTLDContractFacts({ contract }: { contract: GTLDContract }) {
  return (
    <dl className="space-y-1.5">
      <Fact label="Operator">
        {contract.registryOperator || <span className="text-muted-foreground">None (no agreement in force)</span>}
      </Fact>
      {contract.uLabel && <Fact label="Unicode form">.{contract.uLabel}</Fact>}
      {contract.contractSignedOn && <Fact label="Agreement signed on">{referenceDate(contract.contractSignedOn)}</Fact>}
      {contract.delegatedOn && <Fact label="Delegated on">{referenceDate(contract.delegatedOn)}</Fact>}
      {contract.removedOn && <Fact label="Removed on">{referenceDate(contract.removedOn)}</Fact>}
      {contract.specification13 !== undefined && (
        <Fact label="Brand TLD">{contract.specification13 ? 'Yes (Specification 13)' : 'No'}</Fact>
      )}
      {contract.thirdOrLowerLevelRegistration && <Fact label="Third level">Registers names below the second level</Fact>}
      {contract.applicationId && <Fact label="2012 application">{contract.applicationId}</Fact>}
    </dl>
  );
}
