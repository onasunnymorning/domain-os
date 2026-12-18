'use client';

import Link from 'next/link';
import { ArrowUpRight } from 'lucide-react';
import { Skeleton } from '@/components/ui/skeleton';
import { useTLD } from '@/lib/hooks/useTLDs';
import { useActivePhases } from '@/lib/hooks/usePhases';
import type { Phase } from '@/lib/types/phase';

const TYPE_LABEL: Record<string, string> = {
  generic: 'gTLD',
  'country-code': 'ccTLD',
  'second-level': 'Second level',
};

/** A price kept in minor units, shown in whole units when it has no cents. */
function formatPrice(minor: number, currency: string): string {
  const amount = minor / 100;
  try {
    return new Intl.NumberFormat('en-US', {
      style: 'currency',
      currency,
      minimumFractionDigits: Number.isInteger(amount) ? 0 : 2,
    }).format(amount);
  } catch {
    return `${currency} ${amount.toFixed(2)}`;
  }
}

/** The phase that governs registrations now: a running launch phase, else GA. */
function currentPhase(phases: Phase[]): Phase | undefined {
  return phases.find((p) => p.type === 'Launch') ?? phases.find((p) => p.type === 'GA');
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
        {label}
      </dt>
      <dd className="text-sm text-foreground">{children}</dd>
    </div>
  );
}

/**
 * How one TLD is set up, shown under the figures when the overview is
 * narrowed to it: type, current phase, prices, premium list, registrars, DNS.
 * Read-only; the link leads to where it is changed.
 */
export function TLDConfigBlock({ tld }: { tld: string }) {
  const tldQuery = useTLD(tld);
  const phasesQuery = useActivePhases(tld);

  if (tldQuery.isLoading || phasesQuery.isLoading) {
    return <Skeleton className="h-14 w-full max-w-3xl" />;
  }
  if (!tldQuery.data) {
    return (
      <p className="text-sm text-muted-foreground">
        There is no TLD named .{tld}. Choose another from the list above.
      </p>
    );
  }

  const phase = currentPhase(phasesQuery.data ?? []);
  const price = phase?.prices?.[0];
  const none = <span className="text-muted-foreground">None</span>;

  return (
    <section aria-label={`.${tld} configuration`} className="flex flex-col gap-4">
      <div className="flex items-baseline justify-between gap-4">
        <h2 className="text-title-md text-foreground">.{tld} configuration</h2>
        <Link
          href={`/tlds/${encodeURIComponent(tld)}`}
          className="inline-flex items-center gap-1 rounded-sm text-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          Manage in Admin
          <ArrowUpRight aria-hidden="true" className="size-3.5" />
        </Link>
      </div>
      <dl className="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3 lg:grid-cols-6">
        <Fact label="Type">{TYPE_LABEL[tldQuery.data.Type] ?? tldQuery.data.Type}</Fact>
        <Fact label="Current phase">{phase ? phase.name : none}</Fact>
        <Fact label="Create / Renew">
          {price ? (
            <span className="font-mono tabular-nums">
              {formatPrice(price.registrationAmount, price.currency)} /{' '}
              {formatPrice(price.renewalAmount, price.currency)}
            </span>
          ) : (
            <span className="text-muted-foreground">Not priced</span>
          )}
        </Fact>
        <Fact label="Premium list">{phase?.premiumListName || none}</Fact>
        <Fact label="Accredited registrars">
          <span className="font-mono tabular-nums">{tldQuery.data.RegistrarCount ?? 0}</span>
        </Fact>
        <Fact label="DNS">{tldQuery.data.EnableDNS ? 'Enabled' : 'Disabled'}</Fact>
      </dl>
    </section>
  );
}
