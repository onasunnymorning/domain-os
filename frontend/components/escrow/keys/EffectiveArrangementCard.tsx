'use client';

import Link from 'next/link';
import { useQuery } from '@tanstack/react-query';
import { ArrowRight, Loader2 } from 'lucide-react';
import { rowLink } from '@/components/editorial/listParts';
import {
  getEffectiveEscrowArrangement,
  inheritedFromLabel,
  listEscrowParties,
  type EscrowArrangementSide,
  type EscrowParty,
} from '@/lib/api/escrow-keys';

/**
 * Where this top-level domain's deposits come from and who receives them,
 * after inheritance, with the level each side was settled at. Most set nothing
 * and inherit both. Drawn as a section of the TLD's page, without a box.
 */
export function EffectiveArrangementCard({ tenantId, tld }: { tenantId: string; tld: string }) {
  const effective = useQuery({
    queryKey: ['escrow-effective', tenantId, tld],
    queryFn: () => getEffectiveEscrowArrangement(tenantId, tld),
    enabled: Boolean(tenantId && tld),
    retry: false,
  });
  const parties = useQuery({
    queryKey: ['escrow-parties', tenantId],
    queryFn: () => listEscrowParties({ tenantId }, { pagesize: 200 }),
    enabled: Boolean(tenantId),
    retry: false,
  });
  const byId = new Map((parties.data?.items ?? []).map((p) => [p.id, p]));

  return (
    <section aria-labelledby="tld-escrow-title" className="flex flex-col gap-5">
      <div className="flex flex-col gap-2">
        <h2 id="tld-escrow-title" className="text-title-md text-foreground">
          Escrow
        </h2>
        <p className="max-w-prose text-sm text-muted-foreground">
          Who sends this top-level domain&apos;s deposits, and which of our identities receives them.
        </p>
      </div>
      {effective.isLoading ? (
        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
      ) : effective.isError ? (
        <p className="text-sm text-muted-foreground">The escrow arrangement could not be loaded.</p>
      ) : (
        <dl className="grid gap-x-10 gap-y-6 sm:grid-cols-2 lg:grid-cols-3">
          <Side
            label="Deposits come from"
            hint="The source that signs the deposits. We check the signature with its public key."
            side={effective.data?.depositor}
            byId={byId}
            tenantId={tenantId}
          />
          <Side
            label="Received by"
            hint="Our identity the deposits are encrypted to, and whose private key opens them."
            side={effective.data?.receiver}
            byId={byId}
            tenantId={tenantId}
          />
        </dl>
      )}
      <Link
        href={`/escrow/arrangements?tenantId=${encodeURIComponent(tenantId)}`}
        className={`${rowLink} inline-flex items-center gap-1 self-start text-sm`}
      >
        Change this, or the defaults it follows <ArrowRight aria-hidden="true" className="size-3.5" />
      </Link>
    </section>
  );
}

function Side({
  label,
  hint,
  side,
  byId,
  tenantId,
}: {
  label: string;
  hint: string;
  side?: EscrowArrangementSide;
  byId: Map<string, EscrowParty>;
  tenantId: string;
}) {
  const party = side ? byId.get(side.partyId) : undefined;
  return (
    <div className="flex flex-col gap-1.5">
      <dt className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground" title={hint}>
        {label}
      </dt>
      <dd className="text-sm">
        {side ? (
          <>
            <Link href={`/escrow/keys/${side.partyId}?tenantId=${encodeURIComponent(tenantId)}`} className="rounded-sm font-headline text-title-md text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
              {party?.name ?? side.partyId}
            </Link>
            <span className="mt-0.5 block text-xs text-muted-foreground">{inheritedFromLabel(side.from)}</span>
          </>
        ) : (
          <span className="text-muted-foreground">Not set — deposits for this top-level domain cannot be processed</span>
        )}
      </dd>
    </div>
  );
}
