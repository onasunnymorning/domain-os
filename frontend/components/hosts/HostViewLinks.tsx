import Link from "next/link";
import { cn } from "@/lib/utils";

const VIEWS = [
  { id: "hosts", href: "/hosts", label: "Hosts", title: "Every host object: one for each registrar that made a name" },
  { id: "names", href: "/hosts/names", label: "Names", title: "Host names across registrars, by how many domains use them" },
] as const;

/**
 * The two ways to read hosts, beside the page's title: the host objects, and
 * the names they carry taken across registrars (ADR 0034).
 */
export function HostViewLinks({ current }: { current: (typeof VIEWS)[number]["id"] }) {
  return (
    <nav aria-label="Host views" className="flex items-baseline gap-4 text-sm">
      {VIEWS.map((view) => (
        <Link
          key={view.id}
          href={view.href}
          title={view.title}
          aria-current={view.id === current ? "page" : undefined}
          className={cn(
            "rounded-sm transition-colors duration-(--duration-state-change) focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
            view.id === current ? "font-semibold text-foreground" : "text-muted-foreground hover:text-primary",
          )}
        >
          {view.label}
        </Link>
      ))}
    </nav>
  );
}
