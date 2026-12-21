"use client";

import { Settings } from "lucide-react";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { RelatedSettingsCard } from "@/components/settings/RelatedSettingsCard";
import { UnconnectedRegistrarRulesCard } from "@/components/settings/UnconnectedRegistrarRulesCard";
import { UnconnectedRegistrarStandingCard } from "@/components/settings/UnconnectedRegistrarStandingCard";
import { usePermission } from "@/lib/hooks/usePermission";
import { useUnconnectedRegistrarStanding } from "@/lib/hooks/usePlatformSettings";

/**
 * Platform settings: what is set once for the whole installation. Each
 * setting is a <section> with a heading; a new one is another section here,
 * or a link in RelatedSettingsCard when it has a page of its own.
 */
export default function PlatformSettingsPage() {
  const policyAdmin = usePermission("registry:policy:admin");
  const standing = useUnconnectedRegistrarStanding();

  return (
    <DashboardLayout>
      <div className="space-y-10">
        <div className="space-y-2">
          <div className="flex items-baseline gap-3">
            <Settings className="h-10 w-10 text-muted-foreground" />
            <h1 className="text-5xl font-bold tracking-tight">Platform Settings</h1>
          </div>
          <p className="ml-[52px] max-w-prose text-sm text-muted-foreground">
            What is set once for the whole platform, whichever operator or TLD is concerned. A change here takes effect for everyone.
          </p>
        </div>

        <section aria-labelledby="unconnected-registrars" className="space-y-4">
          <div className="space-y-1">
            <h2 id="unconnected-registrars" className="text-2xl font-semibold tracking-tight">
              Registrars that are not connected
            </h2>
            <p className="max-w-prose text-sm text-muted-foreground">
              A registrar that is provisioned or onboarding cannot log in over EPP, so it cannot renew or delete its domains or read its poll
              messages. These rules say how long the registry goes on acting in the registrant&apos;s favour before somebody has to decide.
            </p>
          </div>
          <UnconnectedRegistrarRulesCard permission={policyAdmin} heldCount={standing.data?.held.length} />
          <UnconnectedRegistrarStandingCard />
        </section>

        <section aria-labelledby="set-elsewhere" className="space-y-4">
          <h2 id="set-elsewhere" className="text-2xl font-semibold tracking-tight">
            Other platform-wide settings
          </h2>
          <RelatedSettingsCard />
        </section>
      </div>
    </DashboardLayout>
  );
}
