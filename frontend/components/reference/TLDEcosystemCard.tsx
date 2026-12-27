'use client';

import Link from 'next/link';
import { ExternalLink } from 'lucide-react';
import { Skeleton } from '@/components/ui/skeleton';
import { useTLDReference } from '@/lib/hooks/useReference';
import { useAllTLDNames } from '@/lib/hooks/useTLDs';
import {
  GTLD_APPLICATIONS_PAGE,
  PUBLIC_SUFFIX_LIST_LABEL,
  PUBLIC_SUFFIX_LIST_SITE,
  ianaRootUrl,
  icannAgreementUrl,
  isReferenceLookupName,
  isReferenceZoneName,
  sameOperatorName,
} from '@/lib/utils/reference';
import { GTLDApplicationsFacts } from './GTLDApplicationsFacts';
import { GTLDContractFacts, GTLDContractStateBadge, ReferenceSourceLine } from './GTLDContractFacts';
import { PublicSuffixFacts } from './PublicSuffixFacts';
import { RootTLDFacts } from './RootTLDFacts';

interface TLDEcosystemCardProps {
  /** The TLD's name as the registry stores it. */
  tld: string;
  /** The name of the operator the registry has for the TLD, to compare with ICANN's. */
  operatorName?: string;
}

function External({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 text-xs text-primary hover:underline"
    >
      {children}
      <ExternalLink className="h-3 w-3" />
    </a>
  );
}

/**
 * What the outside world publishes about a TLD the registry runs, beside the
 * registry's own record (ADR 0027). Each fact is labelled with its source and
 * age. It is a copy for reference: nothing here changes the TLD. Drawn as a
 * section of the page it is on, without a box of its own.
 *
 * ICANN and IANA speak only of top-level domains. For a zone below one
 * (co.uk) the card has one part, the Public Suffix List's: a community list,
 * named as such, that says whether browsers know the zone as a suffix.
 */
export function TLDEcosystemCard({ tld, operatorName }: TLDEcosystemCardProps) {
  const name = tld.trim().toLowerCase();
  const lookable = isReferenceLookupName(name);
  const below = isReferenceZoneName(name);
  const { data, isLoading, error } = useTLDReference(name, lookable || below);
  const contract = data?.gtldContract ?? null;
  const zones = data?.publicSuffix?.zones ?? [];
  const { data: registryTlds } = useAllTLDNames(zones.length > 0);
  const suffixes = data && data.publicSuffixList !== undefined && (
    <div className="space-y-2.5 border-t border-border/60 pt-4">
      <h3 className="text-xs font-medium text-foreground">{PUBLIC_SUFFIX_LIST_LABEL}</h3>
      <PublicSuffixFacts reference={data} registryTlds={registryTlds} operated />
    </div>
  );
  const differs =
    !!contract?.registryOperator && !!operatorName && !sameOperatorName(operatorName, contract.registryOperator);

  return (
    <section aria-labelledby="tld-ecosystem-title" className="flex flex-col gap-5">
      <div className="flex flex-col gap-2">
        <h2 id="tld-ecosystem-title" className="flex flex-wrap items-center gap-2 text-title-md text-foreground">
          Ecosystem
          {contract && <GTLDContractStateBadge contract={contract} />}
        </h2>
        <p className="max-w-prose text-sm text-muted-foreground">
          What ICANN and IANA publish about .{tld}, and what the Public Suffix List, a community list, says of it, as
          this registry last fetched them. For reference only: the registry&apos;s own record above is what it acts on.
        </p>
      </div>
      <div className="space-y-4">
        {!lookable && (
          <p className="text-sm text-muted-foreground">
            .{tld} is a zone below a top-level domain. ICANN&apos;s and IANA&apos;s lists cover top-level domains only.
          </p>
        )}
        {!lookable && !below ? null : isLoading ? (
          <div className="space-y-2">
            <Skeleton className="h-4 w-64" />
            <Skeleton className="h-4 w-48" />
          </div>
        ) : error || !data ? (
          <p className="text-sm text-muted-foreground">The reference data could not be read.</p>
        ) : !lookable ? (
          suffixes
        ) : (
          <>
            {!data.icannGtlds ? (
              <p className="text-sm text-muted-foreground">
                ICANN&apos;s list of contracted gTLDs has not been fetched yet. See{' '}
                <Link href="/reference" className="text-primary hover:underline">
                  Reference Data
                </Link>
                .
              </p>
            ) : contract ? (
              <>
                <GTLDContractFacts contract={contract} />
                {differs && (
                  <p className="text-xs text-warning">
                    ICANN names {contract.registryOperator} as the operator; this registry has {operatorName}.
                  </p>
                )}
              </>
            ) : (
              <p className="text-sm text-muted-foreground">
                Not in ICANN&apos;s list of contracted gTLDs. Country-code TLDs have no agreement with ICANN and are not
                listed.
              </p>
            )}
            {data.icannGtlds && <ReferenceSourceLine status={data.icannGtlds} className="text-xs text-muted-foreground" />}
            {data.ianaTlds !== undefined && (
              <div className="space-y-2.5 border-t border-border/60 pt-4">
                <h3 className="text-xs font-medium text-foreground">At IANA</h3>
                <RootTLDFacts reference={data} />
              </div>
            )}
            {data.icannGtldApplications !== undefined && (
              <div className="space-y-2.5 border-t border-border/60 pt-4">
                <h3 className="text-xs font-medium text-foreground">2026 round applications</h3>
                <GTLDApplicationsFacts reference={data} />
              </div>
            )}
            {suffixes}
          </>
        )}
        {lookable && (
          <div className="flex flex-wrap gap-x-5 gap-y-1 border-t border-border/60 pt-4">
            {contract && <External href={icannAgreementUrl(name)}>Registry Agreement at ICANN</External>}
            <External href={ianaRootUrl(name)}>Root zone record at IANA</External>
            {(data?.gtldApplications?.length ?? 0) > 0 && (
              <External href={GTLD_APPLICATIONS_PAGE}>2026 round applications at ICANN</External>
            )}
            {data?.publicSuffixList && <External href={PUBLIC_SUFFIX_LIST_SITE}>Public Suffix List</External>}
          </div>
        )}
        {!lookable && data?.publicSuffixList && (
          <div className="flex flex-wrap gap-x-5 gap-y-1 border-t border-border/60 pt-4">
            <External href={PUBLIC_SUFFIX_LIST_SITE}>Public Suffix List</External>
          </div>
        )}
      </div>
    </section>
  );
}
