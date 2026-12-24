/**
 * Registrars Management Page
 * Provides tabs for managing System Registrars, IANA Registrars, registrar families and termination cases
 */

"use client";

import { Suspense } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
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
import { PageBar } from "@/components/editorial";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const TABS = ["system", "iana", "families", "terminations"] as const;

// The lists as a line of text with a rule under the one shown, in place of
// the boxed tab bar: each class below undoes one piece of that box.
const TAB_LIST =
  "h-auto w-full justify-start gap-x-8 overflow-x-auto rounded-none border-b border-border/60 bg-transparent p-0";
// The selected tab is read from aria-selected: each trigger is also a tooltip's
// trigger, and the tooltip writes its own open/closed over data-state.
const TAB =
  "-mb-px h-auto flex-none items-baseline gap-2 rounded-none border-x-0 border-t-0 border-b-2 px-0 py-3 text-[15px] font-normal " +
  "text-muted-foreground hover:text-primary dark:text-muted-foreground " +
  "aria-selected:border-primary aria-selected:font-semibold aria-selected:text-foreground dark:aria-selected:text-foreground";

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
    <div className="flex flex-col gap-8">
      <PageBar
        title="Registrars"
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

      <Tabs value={tab} onValueChange={onTabChange} className="w-full gap-8">
        <TabsList className={TAB_LIST}>
          <TooltipProvider delayDuration={400}>
            <Tooltip>
              <TooltipTrigger asChild>
                <TabsTrigger value="system" className={TAB}>
                  System <TabCount n={systemCount?.Count} />
                </TabsTrigger>
              </TooltipTrigger>
              <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                <p>System registrars are the registrar accounts to transact on the system.</p>
                {systemCount?.Count !== undefined && <p className="mt-2 text-xs font-medium border-t pt-2 border-border/50 text-muted-foreground mr-1">{systemCount.Count.toLocaleString()}</p>}
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <TabsTrigger value="iana" className={TAB}>
                  IANA directory <TabCount n={ianaCount?.Count} />
                </TabsTrigger>
              </TooltipTrigger>
              <TooltipContent className="max-w-[350px]" side="bottom" sideOffset={8}>
                <p>Data taken from ICANN accredited registrars as they appear in the <a href="https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml" target="_blank" rel="noopener noreferrer" className="text-info hover:underline">IANA Registrar ID repository</a>. Their only purpose is to keep the accreditation status synced with the ICANN/IANA repo.</p>
                {ianaCount?.Count !== undefined && <p className="mt-2 text-xs font-medium border-t pt-2 border-border/50 text-muted-foreground mr-1">{ianaCount.Count.toLocaleString()}</p>}
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <TabsTrigger value="families" className={TAB}>
                  Families <TabCount n={families?.length} />
                </TabsTrigger>
              </TooltipTrigger>
              <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                <p>A family groups the registrars one company holds, so they can be seen and reported on together.</p>
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <TabsTrigger value="terminations" className={TAB}>
                  Terminations <TabCount n={openTerminations?.length} />
                </TabsTrigger>
              </TooltipTrigger>
              <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                <p>Registrars whose accreditation IANA lists as terminated, and where their gTLD domains are to land. The count is the open cases.</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </TabsList>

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
