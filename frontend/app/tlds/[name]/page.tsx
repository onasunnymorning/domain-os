'use client';

import { Suspense, use, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { Pencil } from 'lucide-react';
import {
  DataRefusal,
  PageBar,
  Pinned,
  PinnedRegion,
  SegmentedTabsList,
  SegmentedTabsTrigger,
} from '@/components/editorial';
import { EffectiveArrangementCard } from '@/components/escrow/keys/EffectiveArrangementCard';
import { DashboardLayout } from '@/components/layout/DashboardLayout';
import { PhaseTimeline } from '@/components/phases/PhaseTimeline';
import { TLDEcosystemCard } from '@/components/reference/TLDEcosystemCard';
import { TLDDetails } from '@/components/tlds/TLDDetails';
import { TLDFigures } from '@/components/tlds/TLDFigures';
import { TLDRegistrarsTab } from '@/components/tlds/TLDRegistrarsTab';
import { Skeleton } from '@/components/ui/skeleton';
import { Tabs, TabsContent } from '@/components/ui/tabs';
import { isNotFound, useRegistrars } from '@/lib/hooks/useRegistrars';
import { useRegistryOperator } from '@/lib/hooks/useRegistryOperators';
import { useTLD } from '@/lib/hooks/useTLDs';
import { formatCompactNumber } from '@/lib/utils/numberUtils';

interface Props {
  params: Promise<{ name: string }>;
}

const TABS = ['phases', 'registrars', 'details', 'escrow'] as const;
type Tab = (typeof TABS)[number];

const PARENT = { href: '/tlds', label: 'TLDs' };

function TLDDetailPageInner({ name }: { name: string }) {
  const tldName = decodeURIComponent(name);
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();

  // The tab is kept here and written to the address, so a reload or a link
  // opens the same one. A link to a phase opens the Phases tab.
  const phaseName = searchParams?.get('phase');
  const tabParam = searchParams?.get('tab');
  const [tab, setTab] = useState<Tab>(
    !phaseName && TABS.includes(tabParam as Tab) ? (tabParam as Tab) : 'phases'
  );

  const showTab = (value: string) => {
    setTab(value as Tab);
    const next = new URLSearchParams(searchParams?.toString() ?? '');
    next.set('tab', value);
    if (value !== 'phases') next.delete('phase');
    router.replace(`${pathname}?${next.toString()}`, { scroll: false });
  };

  const { data: tld, isLoading, error } = useTLD(tldName);
  // The operator's name, to set beside its ID and beside the one ICANN publishes.
  const { data: operator } = useRegistryOperator(tld?.RyID ?? '');

  // The share of domains summarises the whole TLD, so it reads every
  // accredited registrar and not the page the Registrars tab is showing.
  const shareParams = useMemo(
    () => ({ pagesize: 1000, tld: tldName, sort_by: 'domain_count', sort_order: 'desc' }),
    [tldName]
  );
  const { data: shareData } = useRegistrars(shareParams);
  const shares = useMemo(
    () => (shareData?.Data ?? []).map((r) => ({ name: r.Name, clid: r.ClID, value: r.DomainCount ?? 0 })),
    [shareData]
  );

  useEffect(() => {
    window.scrollTo(0, 0);
  }, [name]);

  if (error) {
    return (
      <div className="flex flex-col gap-4">
        <PageBar title={`.${tldName}`} parent={PARENT} />
        <DataRefusal what={`The TLD .${tldName}`} reason={isNotFound(error) ? 'No TLD by this name exists.' : error.message} />
      </div>
    );
  }

  return (
    <PinnedRegion className="flex flex-col">
      <Tabs value={tab} onValueChange={showTab} className="w-full gap-8">
        <Pinned order={0}>
          <PageBar
            title={`.${tld?.Name ?? tldName}`}
            parent={PARENT}
            tabs={
              <SegmentedTabsList aria-label={`.${tldName}`}>
                <SegmentedTabsTrigger value="phases">Phases</SegmentedTabsTrigger>
                <SegmentedTabsTrigger value="registrars">
                  Registrars
                  {tld?.RegistrarCount !== undefined && (
                    <span className="font-mono text-xs font-normal tabular-nums text-muted-foreground">
                      {formatCompactNumber(tld.RegistrarCount)}
                    </span>
                  )}
                </SegmentedTabsTrigger>
                <SegmentedTabsTrigger value="details">Details</SegmentedTabsTrigger>
                <SegmentedTabsTrigger value="escrow">Escrow</SegmentedTabsTrigger>
              </SegmentedTabsList>
            }
            actions={
              tld && (
                <>
                  {tld.RyID && (
                    <Link
                      href={`/registry-operators/${encodeURIComponent(tld.RyID)}`}
                      title={operator?.Name ? `Operated by ${operator.Name}` : 'The registry operator'}
                      className="hidden rounded-sm font-mono text-mono-md text-muted-foreground transition-colors xl:inline duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      {tld.RyID}
                    </Link>
                  )}
                  <Link
                    href={`/tlds/${encodeURIComponent(tld.Name)}/edit`}
                    className="inline-flex items-center gap-1.5 rounded-sm text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <Pencil aria-hidden="true" className="size-3.5" />
                    Edit
                  </Link>
                </>
              )
            }
          />
        </Pinned>

        {isLoading || !tld ? (
          <div className="flex flex-wrap gap-x-16 gap-y-6" aria-busy="true">
            {[0, 1, 2].map((i) => (
              <div key={i} className="flex flex-col gap-2">
                <Skeleton className="h-5 w-28" />
                <Skeleton className="h-7 w-20" />
              </div>
            ))}
          </div>
        ) : (
          <>
            <TLDFigures
              tldName={tld.Name}
              registrarCount={tld.RegistrarCount ?? 0}
              shares={shares}
              onShowRegistrars={() => showTab('registrars')}
            />

            <TabsContent value="phases">
              <PhaseTimeline tldName={tld.Name} initialPhaseName={phaseName || undefined} />
            </TabsContent>

            <TabsContent value="registrars">
              <TLDRegistrarsTab tldName={tld.Name} />
            </TabsContent>

            <TabsContent value="details" className="flex flex-col gap-10">
              <TLDDetails tld={tld} operatorName={operator?.Name} />
              <TLDEcosystemCard tld={tld.Name} operatorName={operator?.Name} />
            </TabsContent>

            <TabsContent value="escrow">
              {tld.RyID ? (
                <EffectiveArrangementCard tenantId={tld.RyID} tld={tld.Name} />
              ) : (
                <p className="text-sm text-muted-foreground">
                  .{tld.Name} has no registry operator, so it has no escrow arrangement.
                </p>
              )}
            </TabsContent>
          </>
        )}
      </Tabs>
    </PinnedRegion>
  );
}

export default function TLDDetailPage({ params }: Props) {
  const { name } = use(params);
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <TLDDetailPageInner name={name} />
      </Suspense>
    </DashboardLayout>
  );
}
