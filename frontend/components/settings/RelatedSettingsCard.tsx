import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Card, CardContent } from "@/components/ui/card";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";

/** Platform-wide settings that have a page of their own. */
export const RELATED_SETTINGS: { name: string; href: string; what: string; permission: string }[] = [
  {
    name: "EPP policies",
    href: "/epp?tab=policies",
    what: "Named limits on EPP connections and commands, assigned to registrars and registrar families.",
    permission: "epp:policy:admin",
  },
  {
    name: "Lifecycle policies",
    href: "/lifecycle-policies",
    what: "How long each period of a domain's life lasts. Each TLD phase names one.",
    permission: "registry:policy:admin",
  },
  {
    name: "Reference data",
    href: "/reference",
    what: "What ICANN, IANA and the Public Suffix List publish, how fresh the copy is, and fetching or uploading it.",
    permission: "registry:policy:admin",
  },
  {
    name: "Registrar families",
    href: "/registrars?tab=families",
    what: "The registrars one company holds, grouped so they can be limited together on EPP.",
    permission: "registrar:families:admin",
  },
];

/**
 * Links to the platform-wide settings kept on their own pages, so this page
 * is where to start looking without holding a second copy of any of them.
 */
export function RelatedSettingsCard() {
  return (
    <Card>
      <EPPSectionHeader
        title="Set elsewhere"
        description="These apply to the whole platform too and have pages of their own. The permission is what changing them needs; reading is open to more."
      />
      <CardContent>
        <ul className="grid gap-3 md:grid-cols-2">
          {RELATED_SETTINGS.map((s) => (
            <li key={s.href}>
              <Link
                href={s.href}
                className="group flex h-full items-start justify-between gap-3 rounded-md border px-4 py-3 transition-colors hover:border-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span className="space-y-1">
                  <span className="block font-medium group-hover:text-primary">{s.name}</span>
                  <span className="block text-sm text-muted-foreground">{s.what}</span>
                  <span className="block font-mono text-xs text-muted-foreground">{s.permission}</span>
                </span>
                <ArrowRight className="mt-1 h-4 w-4 shrink-0 text-muted-foreground group-hover:text-primary" aria-hidden="true" />
              </Link>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
