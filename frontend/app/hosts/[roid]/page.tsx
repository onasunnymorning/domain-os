/**
 * One host: whose it is, how much uses it, and what the registry holds for
 * it (ADR 0034). A host object is one registrar's, so the page also says
 * what is known of its name across registrars. The domains that use it are
 * the domain list narrowed to its name; the first few are shown here.
 */

"use client";

import { Suspense, use, type ReactNode } from "react";
import Link from "next/link";
import { format, formatDistanceToNow } from "date-fns";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { DataRefusal, EditorialTable, PageBar, type EditorialColumn } from "@/components/editorial";
import { DotText, dash, rowLink } from "@/components/editorial/listParts";
import { CopyButton } from "@/components/ui/copy-button";
import { Skeleton } from "@/components/ui/skeleton";
import { domainsOfNameHref, hostsOfNameHref } from "@/lib/hosts/listFilters";
import { useDomains } from "@/lib/hooks/useDomains";
import { useRegistrarFamilyOf } from "@/lib/hooks/useEPP";
import { useHost, useHostName, useHostUsage } from "@/lib/hooks/useHosts";
import { isNotFound, useRegistrar } from "@/lib/hooks/useRegistrars";
import { formatCount } from "@/lib/portfolio/format";
import type { DomainListItem } from "@/lib/types/domain";
import type { HostDetail, HostUsage } from "@/lib/types/host";
import { cn } from "@/lib/utils";

const PARENT = { href: "/hosts", label: "Hosts" };
/** How many of the domains that use the name are shown here. */
const DOMAINS_SHOWN = 10;

const STATUS_LABELS: Record<string, string> = {
  OK: "OK",
  PendingCreate: "Pending create",
  PendingUpdate: "Pending update",
  PendingTransfer: "Pending transfer",
  PendingDelete: "Pending delete",
  ClientDeleteProhibited: "Client delete prohibited",
  ClientUpdateProhibited: "Client update prohibited",
  ServerDeleteProhibited: "Server delete prohibited",
  ServerUpdateProhibited: "Server update prohibited",
};

/** The small uppercase label over a value, as over a table's column. */
const factLabel = "text-[11px] font-semibold uppercase tracking-wider text-muted-foreground";

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <dt className={factLabel}>{label}</dt>
      <dd className="text-sm text-foreground">{children}</dd>
    </div>
  );
}

function Section({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-5">
      <h2 id={id} className="text-title-md text-foreground">
        {title}
      </h2>
      {children}
    </section>
  );
}

function when(date?: string) {
  return date ? <time dateTime={date}>{format(new Date(date), "PPpp")}</time> : dash;
}

function RegistrarInline({ clid }: { clid: string }) {
  return (
    <Link href={`/registrars/${encodeURIComponent(clid)}`} className={cn(rowLink, "font-mono")}>
      {clid}
    </Link>
  );
}

export default function HostDetailPage({ params }: { params: Promise<{ roid: string }> }) {
  const { roid } = use(params);
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <HostDetailInner roid={decodeURIComponent(roid)} />
      </Suspense>
    </DashboardLayout>
  );
}

function HostDetailInner({ roid }: { roid: string }) {
  const { data: host, isLoading, error } = useHost(roid);

  if (error) {
    return (
      <div className="flex flex-col gap-4">
        <PageBar title={roid} parent={PARENT} />
        <DataRefusal what={`The host ${roid}`} reason={isNotFound(error) ? "No host has this RoID." : error.message} />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-10">
      <PageBar title={host?.Name ?? roid} parent={PARENT}>
        {host && (
          <CopyButton
            value={host.Name}
            variant="none"
            size="none"
            className="rounded p-0.5 text-muted-foreground transition-colors hover:text-foreground"
            iconClassName="h-3.5 w-3.5"
            tooltip="Copy host name"
          />
        )}
      </PageBar>

      {isLoading || !host ? (
        <div className="flex flex-wrap gap-x-16 gap-y-6" aria-busy="true">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="flex flex-col gap-2">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-5 w-40" />
            </div>
          ))}
        </div>
      ) : (
        <>
          <BelongsTo host={host} />
          <UsedBy host={host} />
          <AcrossRegistrars host={host} />
          <Details host={host} />
        </>
      )}
    </div>
  );
}

/** Whose the host is: its sponsor, that registrar's family, and who made and last changed it. */
function BelongsTo({ host }: { host: HostDetail }) {
  const { data: sponsor } = useRegistrar(host.ClID, !!host.ClID);
  // null is "in no family"; undefined is "not known".
  const { data: family } = useRegistrarFamilyOf(host.ClID);

  return (
    <Section id="host-belongs-to" title="Belongs to">
      <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-4">
        <Fact label="Sponsoring registrar">
          <span className="flex flex-col gap-0.5">
            {sponsor?.Name && <span>{sponsor.Name}</span>}
            <span className="self-start text-mono-md">
              <RegistrarInline clid={host.ClID} />
            </span>
          </span>
        </Fact>
        <Fact label="Registrar family">
          {family ? (
            <Link href={`/registrar-families/${encodeURIComponent(family.name)}`} className={rowLink} title={family.name}>
              {family.display_name || family.name}
            </Link>
          ) : family === null ? (
            <span className="text-muted-foreground">None</span>
          ) : (
            dash
          )}
        </Fact>
        <Fact label="Created">
          <span className="flex flex-col gap-0.5">
            {when(host.CrDate)}
            {host.CrRr && host.CrRr !== host.ClID && (
              <span className="text-xs text-muted-foreground">
                by <RegistrarInline clid={host.CrRr} />
              </span>
            )}
          </span>
        </Fact>
        <Fact label="Last updated">
          <span className="flex flex-col gap-0.5">
            {when(host.UpDate)}
            {host.UpRr && host.UpRr !== host.ClID && (
              <span className="text-xs text-muted-foreground">
                by <RegistrarInline clid={host.UpRr} />
              </span>
            )}
          </span>
        </Fact>
      </dl>
    </Section>
  );
}

function figure(n: number, usage: HostUsage) {
  return `${formatCount(n)}${usage.Capped ? "+" : ""}`;
}

/** How much uses this host object: its domains, and the open launch applications that name it. */
function UsedBy({ host }: { host: HostDetail }) {
  const { data: usage, isLoading, error, refetch } = useHostUsage(host.RoID);
  const hasDomains = (usage?.Domains ?? 0) > 0;
  // The domain list knows a nameserver by its name and a domain's hosts are
  // its own registrar's, so name and registrar together are this host.
  const { data: domains, isLoading: domainsLoading } = useDomains(
    { nameserver: host.Name, clid_equals: host.ClID, pagesize: DOMAINS_SHOWN },
    { enabled: hasDomains },
  );
  const rows = (domains?.Data ?? []) as DomainListItem[];

  const columns: EditorialColumn<DomainListItem>[] = [
    {
      id: "domain",
      header: "Domain",
      cell: (d) => (
        <Link
          href={`/domains/${encodeURIComponent(d.Name)}`}
          className="whitespace-nowrap rounded-sm font-mono text-[15px] text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {d.Name}
        </Link>
      ),
    },
    {
      id: "registrar",
      header: "Registrar",
      cell: (d) => <RegistrarInline clid={d.ClID} />,
    },
    {
      id: "expires",
      header: "Expires",
      from: "md",
      className: "whitespace-nowrap text-muted-foreground",
      cell: (d) => (d.ExpiryDate ? format(new Date(d.ExpiryDate), "PP") : dash),
    },
  ];

  return (
    <Section id="host-used-by" title="Used by">
      {error ? (
        <DataRefusal what="Where this host is used" reason={error.message} onRetry={() => void refetch()} />
      ) : isLoading || !usage ? (
        <Skeleton className="h-12 w-full max-w-xl" />
      ) : (
        <>
          <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-4">
            <Fact label="Domains">
              <span className="font-mono tabular-nums">{figure(usage.Domains, usage)}</span>
            </Fact>
            <Fact label="Open launch applications">
              <span className="font-mono tabular-nums">{formatCount(usage.OpenApplications)}</span>
            </Fact>
          </dl>

          {usage.Domains === 0 && usage.OpenApplications === 0 && (
            <p className="text-sm">
              <DotText tone="muted">Unused: no domain and no open launch application names this host.</DotText>
            </p>
          )}
          {usage.Domains === 0 && usage.OpenApplications > 0 && (
            <p className="text-sm text-muted-foreground">
              No domain uses this host yet. It is in use by {usage.OpenApplications === 1 ? "a launch application" : "launch applications"} not yet decided.
            </p>
          )}
          {usage.OtherRegistrarDomains > 0 && (
            <p className="text-sm">
              <DotText tone="warning">
                {figure(usage.OtherRegistrarDomains, usage)} of these domains {usage.OtherRegistrarDomains === 1 && !usage.Capped ? "is" : "are"} sponsored by a registrar
                other than {host.ClID}.
              </DotText>
            </p>
          )}
          {usage.Capped && (
            <p className="text-xs text-muted-foreground">
              More than {formatCount(usage.Domains)} domains use this host. The figures describe the first {formatCount(usage.Domains)} read.
            </p>
          )}

          {hasDomains && (
            <div className="flex flex-col gap-3">
              <EditorialTable
                caption={`Domains that use ${host.Name}`}
                columns={columns}
                rows={rows}
                rowKey={(d) => d.Name}
                loading={domainsLoading}
                empty="No domains found"
              />
              <p className="text-sm">
                <Link href={`${domainsOfNameHref(host.Name)}&clid=${encodeURIComponent(host.ClID)}`} className={rowLink}>
                  {usage.OtherRegistrarDomains > 0
                    ? `See the domains ${host.ClID} sponsors in the domain list`
                    : usage.Domains > rows.length
                      ? `See all ${figure(usage.Domains, usage)} domains`
                      : "Open in the domain list"}
                </Link>
              </p>
            </div>
          )}
        </>
      )}
    </Section>
  );
}

/**
 * The host's name taken across registrars: how many hold a host of it, and
 * how many domains use them together. The first figure is read now; the
 * second is the daily count's.
 */
function AcrossRegistrars({ host }: { host: HostDetail }) {
  const { data: usage } = useHostUsage(host.RoID);
  const { data: name, isLoading, error } = useHostName(host.Name);
  const others = usage ? usage.SameName - 1 : undefined;

  return (
    <Section id="host-name" title="This name across registrars">
      <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-4">
        <Fact label="Registrars with a host of this name">
          {usage ? (
            <span className="flex flex-col gap-0.5">
              <span className="font-mono tabular-nums">{formatCount(usage.SameName)}</span>
              {others !== undefined && others > 0 && (
                <Link href={hostsOfNameHref(host.Name)} className={cn(rowLink, "self-start text-xs")}>
                  See {others === 1 ? "the other host" : `all ${formatCount(usage.SameName)} hosts`}
                </Link>
              )}
            </span>
          ) : (
            dash
          )}
        </Fact>
        <Fact label="Domains that use the name">
          {isLoading ? (
            <Skeleton className="h-5 w-24" />
          ) : name ? (
            <span className="flex flex-col gap-0.5">
              {name.Domains > 0 ? (
                <Link href={domainsOfNameHref(host.Name)} className={cn(rowLink, "self-start font-mono tabular-nums")}>
                  {formatCount(name.Domains)}
                </Link>
              ) : (
                <span className="font-mono tabular-nums">0</span>
              )}
              <span className="text-xs text-muted-foreground" title={name.CountedAt}>
                counted {formatDistanceToNow(new Date(name.CountedAt), { addSuffix: true })}
              </span>
            </span>
          ) : (
            <span className="text-muted-foreground">{error && !isNotFound(error) ? "Could not be read" : "Not counted yet"}</span>
          )}
        </Fact>
      </dl>
      {others === 0 && <p className="text-sm text-muted-foreground">No other registrar has a host of this name.</p>}
    </Section>
  );
}

/** What the registry holds for the host. */
function Details({ host }: { host: HostDetail }) {
  const statuses = Object.entries(host.Status ?? {})
    .filter(([key, on]) => on && key !== "Linked")
    .map(([key]) => key);
  const addresses = host.Addresses ?? [];

  return (
    <Section id="host-details" title="Details">
      <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-4">
        <Fact label="Addresses">
          {addresses.length === 0 ? (
            <span className="text-muted-foreground">None</span>
          ) : (
            <span className="flex flex-col gap-0.5">
              {addresses.map((address) => (
                <Link
                  key={address}
                  href={`/hosts?q=${encodeURIComponent(address)}`}
                  title={`Hosts at ${address}`}
                  className={cn(rowLink, "self-start font-mono text-mono-md")}
                >
                  {address}
                </Link>
              ))}
            </span>
          )}
        </Fact>
        <Fact label="RoID">
          <span className="font-mono text-mono-md">{host.RoID}</span>
        </Fact>
        <Fact label="Status">
          {statuses.length === 0 ? (
            dash
          ) : (
            <span className="flex flex-col gap-1">
              {statuses.map((key) => (
                <DotText key={key} tone={key === "OK" ? "ok" : key.startsWith("Pending") ? "warning" : "muted"}>
                  {STATUS_LABELS[key] ?? key}
                </DotText>
              ))}
            </span>
          )}
        </Fact>
      </dl>
    </Section>
  );
}
