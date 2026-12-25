/**
 * Registrars Management Page
 * Provides tabs for managing System Registrars, IANA Registrars, registrar families and termination cases
 */

"use client";

import { Suspense } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import { IANARegistrarsTab } from "@/components/registrars/iana-registrars-tab";
import { SystemRegistrarsTab } from "@/components/registrars/system-registrars-tab";
import { FamiliesTab } from "@/components/registrars/families/FamiliesTab";
import { TerminationCasesTab } from "@/components/registrars/termination-cases-tab";
import { useRegistrarFamilies } from "@/lib/hooks/useEPP";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { useRegistrarCount, useIANARegistrarCount, useTerminationCases } from "@/lib/hooks/useRegistrars";
import { Plus } from "lucide-react";
import { WorkflowShortcuts } from "@/components/shared/WorkflowShortcuts";
import Link from "next/link";
import { PageBar, Pinned, PinnedRegion, SegmentedTabsList, SegmentedTabsTrigger } from "@/components/editorial";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const TABS = ["system", "iana", "families", "terminations"] as const;

/** How many a list holds, beside its name; nothing until it is known. */
function TabCount({ n }: { n?: number }) {
  if (n === undefined) return null;
  return <span className="font-mono text-xs font-normal tabular-nums text-muted-foreground">{formatCompactNumber(n)}</span>;
}
type Tab = (typeof TABS)[number];

function RegistrarsPageInner() {
  const { data: systemCount } = useRegistrarCount();
  const { data: ianaCount } = useIANARegistrarCount();
  const { data: families } = useRegistrarFamilies();
  const { data: openTerminations } = useTerminationCases();
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  // The URL is the state, so a family's page can link back to its tab.
  const param = searchParams?.get("tab");
  const tab: Tab = TABS.includes(param as Tab) ? (param as Tab) : "system";

  const onTabChange = (value: string) => {
    const next = new URLSearchParams(searchParams?.toString() ?? "");
    next.set("tab", value);
    router.replace(`${pathname}?${next.toString()}`, { scroll: false });
  };

  return (
    <div className="flex flex-col">
      {/* The title line with the lists and, in a tab that has them, its
          filters and column headers stay in view while the list scrolls. */}
      <PinnedRegion>
      <Tabs value={tab} onValueChange={onTabChange} className="w-full gap-4">
        <Pinned order={0}>
        <PageBar
          title="Registrars"
          tabs={
            <SegmentedTabsList aria-label="Registrar lists">
              <TooltipProvider delayDuration={400}>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <SegmentedTabsTrigger value="system">
                      System <TabCount n={systemCount?.Count} />
                    </SegmentedTabsTrigger>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                    <p>System registrars are the registrar accounts to transact on the system.</p>
                    {systemCount?.Count !== undefined && <p className="mt-2 text-xs font-medium border-t pt-2 border-border/50 text-muted-foreground mr-1">{systemCount.Count.toLocaleString()}</p>}
                  </TooltipContent>
                </Tooltip>

                <Tooltip>
                  <TooltipTrigger asChild>
                    <SegmentedTabsTrigger value="iana">
                      IANA directory <TabCount n={ianaCount?.Count} />
                    </SegmentedTabsTrigger>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-[350px]" side="bottom" sideOffset={8}>
                    <p>Data taken from ICANN accredited registrars as they appear in the <a href="https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml" target="_blank" rel="noopener noreferrer" className="text-info hover:underline">IANA Registrar ID repository</a>. Their only purpose is to keep the accreditation status synced with the ICANN/IANA repo.</p>
                    {ianaCount?.Count !== undefined && <p className="mt-2 text-xs font-medium border-t pt-2 border-border/50 text-muted-foreground mr-1">{ianaCount.Count.toLocaleString()}</p>}
                  </TooltipContent>
                </Tooltip>

                <Tooltip>
                  <TooltipTrigger asChild>
                    <SegmentedTabsTrigger value="families">
                      Families <TabCount n={families?.length} />
                    </SegmentedTabsTrigger>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                    <p>A family groups the registrars one company holds, so they can be seen and reported on together.</p>
                  </TooltipContent>
                </Tooltip>

                <Tooltip>
                  <TooltipTrigger asChild>
                    <SegmentedTabsTrigger value="terminations">
                      Terminations <TabCount n={openTerminations?.length} />
                    </SegmentedTabsTrigger>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                    <p>Registrars whose accreditation IANA lists as terminated, and where their gTLD domains are to land. The count is the open cases.</p>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </SegmentedTabsList>
          }
          actions={
            <>
              <WorkflowShortcuts workflowKeys={['reconcile-registrars']} variant="inline" />
              <Link
                href="/registrars/create"
                className="inline-flex items-center gap-1.5 rounded-sm text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Plus aria-hidden="true" className="size-4" />
                Create registrar
              </Link>
            </>
          }
        />
        </Pinned>

        <TabsContent value="system">
          <SystemRegistrarsTab />
        </TabsContent>

        <TabsContent value="iana">
          <IANARegistrarsTab />
        </TabsContent>

        <TabsContent value="families">
          <FamiliesTab />
        </TabsContent>

        <TabsContent value="terminations">
          <TerminationCasesTab />
        </TabsContent>
      </Tabs>
      </PinnedRegion>
    </div>
  );
}

export default function RegistrarsPage() {
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <RegistrarsPageInner />
      </Suspense>
    </DashboardLayout>
  );
}
