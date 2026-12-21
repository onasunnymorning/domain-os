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
import { Plus, UserCheck } from "lucide-react";
import { WorkflowShortcuts } from "@/components/shared/WorkflowShortcuts";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const TABS = ["system", "iana", "families", "terminations"] as const;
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
      <div className="space-y-6">
        {/* Header */}
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <h1 className="text-3xl font-bold tracking-tight flex items-center gap-2">
              <UserCheck className="h-8 w-8" />
              Registrars
            </h1>
            <WorkflowShortcuts workflowKeys={['reconcile-registrars']} />
          </div>
          <div>
            <Button asChild>
              <Link href="/registrars/create">
                <Plus className="mr-2 h-4 w-4" />
                Create Registrar
              </Link>
            </Button>
          </div>
        </div>

        {/* Tabs */}
        <Tabs value={tab} onValueChange={onTabChange} className="w-full">
          <TabsList className="grid w-full max-w-3xl grid-cols-4">
            <TooltipProvider delayDuration={100}>
              <Tooltip>
                <TooltipTrigger asChild>
                  <TabsTrigger value="system">
                    System Registrars {systemCount?.Count !== undefined ? `(${formatCompactNumber(systemCount.Count)})` : ''}
                  </TabsTrigger>
                </TooltipTrigger>
                <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                  <p>System registrars are the registrar accounts to transact on the system.</p>
                  {systemCount?.Count !== undefined && <p className="mt-2 text-xs font-medium border-t pt-2 border-border/50 text-muted-foreground mr-1">{systemCount.Count.toLocaleString()}</p>}
                </TooltipContent>
              </Tooltip>

              <Tooltip>
                <TooltipTrigger asChild>
                  <TabsTrigger value="iana">
                    IANA Registrars {ianaCount?.Count !== undefined ? `(${formatCompactNumber(ianaCount.Count)})` : ''}
                  </TabsTrigger>
                </TooltipTrigger>
                <TooltipContent className="max-w-[350px]" side="bottom" sideOffset={8}>
                  <p>Data taken from ICANN accredited registrars as they appear in the <a href="https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml" target="_blank" rel="noopener noreferrer" className="text-info hover:underline">IANA Registrar ID repository</a>. Their only purpose is to keep the accreditation status synced with the ICANN/IANA repo.</p>
                  {ianaCount?.Count !== undefined && <p className="mt-2 text-xs font-medium border-t pt-2 border-border/50 text-muted-foreground mr-1">{ianaCount.Count.toLocaleString()}</p>}
                </TooltipContent>
              </Tooltip>

              <Tooltip>
                <TooltipTrigger asChild>
                  <TabsTrigger value="families">
                    Families {families ? `(${formatCompactNumber(families.length)})` : ''}
                  </TabsTrigger>
                </TooltipTrigger>
                <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                  <p>A family groups the registrars one company holds, so they can be seen and reported on together.</p>
                </TooltipContent>
              </Tooltip>

              <Tooltip>
                <TooltipTrigger asChild>
                  <TabsTrigger value="terminations">
                    Terminations {openTerminations ? `(${formatCompactNumber(openTerminations.length)})` : ''}
                  </TabsTrigger>
                </TooltipTrigger>
                <TooltipContent className="max-w-[300px]" side="bottom" sideOffset={8}>
                  <p>Registrars whose accreditation IANA lists as terminated, and where their gTLD domains are to land. The count is the open cases.</p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          </TabsList>

          <TabsContent value="system" className="mt-6">
            <SystemRegistrarsTab />
          </TabsContent>

          <TabsContent value="iana" className="mt-6">
            <IANARegistrarsTab />
          </TabsContent>

          <TabsContent value="families" className="mt-6">
            <FamiliesTab />
          </TabsContent>

          <TabsContent value="terminations" className="mt-6">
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
