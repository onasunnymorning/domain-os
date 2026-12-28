/**
 * One contact: whose it is, where it is used, and what the registry holds
 * for it (ADR 0033). The domains that name it are the domain list narrowed to
 * this contact; the first few are shown here.
 */

"use client";

import { Suspense, use, type ReactNode } from "react";
import Link from "next/link";
import { format } from "date-fns";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { DataRefusal, EditorialTable, PageBar, type EditorialColumn } from "@/components/editorial";
import { DotText, dash, rowLink } from "@/components/editorial/listParts";
import { CopyButton } from "@/components/ui/copy-button";
import { Skeleton } from "@/components/ui/skeleton";
import { useContact, useContactUsage } from "@/lib/hooks/useContacts";
import { useDomains } from "@/lib/hooks/useDomains";
import { useRegistrarFamilyOf } from "@/lib/hooks/useEPP";
import { isNotFound, useRegistrar } from "@/lib/hooks/useRegistrars";
import { formatCount } from "@/lib/portfolio/format";
import type { ContactDetail, ContactPostalInfo, ContactUsage } from "@/lib/types/contact";
import type { DomainListItem } from "@/lib/types/domain";
import { cn } from "@/lib/utils";

const PARENT = { href: "/contacts", label: "Contacts" };
/** How many of the domains that use the contact are shown here. */
const DOMAINS_SHOWN = 10;

/** A domain as the list returns it, with the contacts it names. */
type DomainWithContacts = DomainListItem & {
  RegistrantID?: string;
  AdminID?: string;
  TechID?: string;
  BillingID?: string;
};

const ROLES: { key: "RegistrantID" | "AdminID" | "TechID" | "BillingID"; label: string }[] = [
  { key: "RegistrantID", label: "Registrant" },
  { key: "AdminID", label: "Admin" },
  { key: "TechID", label: "Tech" },
  { key: "BillingID", label: "Billing" },
];

const STATUS_LABELS: Record<string, string> = {
  OK: "OK",
  PendingCreate: "Pending create",
  PendingUpdate: "Pending update",
  PendingTransfer: "Pending transfer",
  PendingDelete: "Pending delete",
  ClientDeleteProhibited: "Client delete prohibited",
  // The API spells this key without the "e".
  ClientUpdatProhibited: "Client update prohibited",
  ClientTransferProhibited: "Client transfer prohibited",
  ServerDeleteProhibited: "Server delete prohibited",
  ServerUpdateProhibited: "Server update prohibited",
  ServerTransferProhibited: "Server transfer prohibited",
};

const DISCLOSE_LABELS: Record<string, string> = {
  NameInt: "Name (int)",
  NameLoc: "Name (loc)",
  OrgInt: "Organisation (int)",
  OrgLoc: "Organisation (loc)",
  AddrInt: "Address (int)",
  AddrLoc: "Address (loc)",
  Voice: "Voice",
  Fax: "Fax",
  Email: "Email",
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

function RegistrarLink({ clid, name }: { clid?: string; name?: string }) {
  if (!clid) return dash;
  return (
    <span className="flex flex-col gap-0.5">
      {name && <span>{name}</span>}
      <Link href={`/registrars/${encodeURIComponent(clid)}`} className={cn(rowLink, "self-start font-mono text-mono-md")}>
        {clid}
      </Link>
    </span>
  );
}

export default function ContactDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <ContactDetailInner id={decodeURIComponent(id)} />
      </Suspense>
    </DashboardLayout>
  );
}

function ContactDetailInner({ id }: { id: string }) {
  const { data: contact, isLoading, error } = useContact(id);

  if (error) {
    return (
      <div className="flex flex-col gap-4">
        <PageBar title={id} parent={PARENT} />
        <DataRefusal what={`The contact ${id}`} reason={isNotFound(error) ? "No contact has this ID." : error.message} />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-10">
      <PageBar title={contact?.ID ?? id} parent={PARENT}>
        <CopyButton
          value={id}
          variant="none"
          size="none"
          className="rounded p-0.5 text-muted-foreground transition-colors hover:text-foreground"
          iconClassName="h-3.5 w-3.5"
          tooltip="Copy contact ID"
        />
      </PageBar>

      {isLoading || !contact ? (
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
          <BelongsTo contact={contact} />
          <UsedBy contact={contact} />
          <Details contact={contact} />
        </>
      )}
    </div>
  );
}

/** Whose the contact is: its sponsor, that registrar's family, and who made and last changed it. */
function BelongsTo({ contact }: { contact: ContactDetail }) {
  const { data: sponsor } = useRegistrar(contact.ClID, !!contact.ClID);
  // null is "in no family"; undefined is "not known".
  const { data: family } = useRegistrarFamilyOf(contact.ClID);

  return (
    <Section id="contact-belongs-to" title="Belongs to">
      <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-4">
        <Fact label="Sponsoring registrar">
          <RegistrarLink clid={contact.ClID} name={sponsor?.Name} />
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
            {when(contact.CrDate)}
            {contact.CrRr && contact.CrRr !== contact.ClID && (
              <span className="text-xs text-muted-foreground">
                by <RegistrarInline clid={contact.CrRr} />
              </span>
            )}
          </span>
        </Fact>
        <Fact label="Last updated">
          <span className="flex flex-col gap-0.5">
            {when(contact.UpDate)}
            {contact.UpRr && contact.UpRr !== contact.ClID && (
              <span className="text-xs text-muted-foreground">
                by <RegistrarInline clid={contact.UpRr} />
              </span>
            )}
          </span>
        </Fact>
      </dl>
    </Section>
  );
}

function RegistrarInline({ clid }: { clid: string }) {
  return (
    <Link href={`/registrars/${encodeURIComponent(clid)}`} className={cn(rowLink, "font-mono")}>
      {clid}
    </Link>
  );
}

/** A figure of the usage: how many domains name the contact in a role. */
function figure(n: number, usage: ContactUsage) {
  return `${formatCount(n)}${usage.Capped ? "+" : ""}`;
}

/** Where the contact is used: figures by role, what to look at, and the first domains. */
function UsedBy({ contact }: { contact: ContactDetail }) {
  const { data: usage, isLoading, error, refetch } = useContactUsage(contact.ID);
  const hasDomains = (usage?.Domains ?? 0) > 0;
  const { data: domains, isLoading: domainsLoading } = useDomains(
    { contact_id: contact.ID, pagesize: DOMAINS_SHOWN },
    { enabled: hasDomains },
  );
  const rows = (domains?.Data ?? []) as DomainWithContacts[];
  const allHref = `/domains?contact=${encodeURIComponent(contact.ID)}`;

  const columns: EditorialColumn<DomainWithContacts>[] = [
    {
      id: "domain",
      header: "Domain",
      cell: (d) => (
        <Link href={`/domains/${encodeURIComponent(d.Name)}`} className="whitespace-nowrap rounded-sm font-mono text-[15px] text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
          {d.Name}
        </Link>
      ),
    },
    {
      id: "roles",
      header: "As",
      cell: (d) =>
        ROLES.filter((r) => d[r.key] === contact.ID)
          .map((r) => r.label)
          .join(", ") || dash,
    },
    {
      id: "registrar",
      header: "Registrar",
      cell: (d) => (
        <span className="inline-flex items-center gap-3">
          <RegistrarInline clid={d.ClID} />
          {d.ClID !== contact.ClID && <DotText tone="warning">Not the contact&apos;s registrar</DotText>}
        </span>
      ),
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
    <Section id="contact-used-by" title="Used by">
      {error ? (
        <DataRefusal what="Where this contact is used" reason={error.message} onRetry={() => void refetch()} />
      ) : isLoading || !usage ? (
        <Skeleton className="h-12 w-full max-w-xl" />
      ) : (
        <>
          <dl className="grid grid-cols-3 gap-x-10 gap-y-6 lg:grid-cols-6">
            <Fact label="Domains">
              <span className="font-mono tabular-nums">{figure(usage.Domains, usage)}</span>
            </Fact>
            <Fact label="As registrant">
              <span className="font-mono tabular-nums">{figure(usage.Registrant, usage)}</span>
            </Fact>
            <Fact label="As admin">
              <span className="font-mono tabular-nums">{figure(usage.Admin, usage)}</span>
            </Fact>
            <Fact label="As tech">
              <span className="font-mono tabular-nums">{figure(usage.Tech, usage)}</span>
            </Fact>
            <Fact label="As billing">
              <span className="font-mono tabular-nums">{figure(usage.Billing, usage)}</span>
            </Fact>
            <Fact label="Open launch applications">
              <span className="font-mono tabular-nums">{formatCount(usage.OpenApplications)}</span>
            </Fact>
          </dl>

          {usage.Domains === 0 && usage.OpenApplications === 0 && (
            <p className="text-sm">
              <DotText tone="muted">Unused: no domain and no open launch application names this contact.</DotText>
            </p>
          )}
          {usage.Domains === 0 && usage.OpenApplications > 0 && (
            <p className="text-sm text-muted-foreground">
              No domain names this contact yet. It is in use by {usage.OpenApplications === 1 ? "a launch application" : "launch applications"} not yet decided.
            </p>
          )}
          {usage.OtherRegistrarDomains > 0 && (
            <p className="text-sm">
              <DotText tone="warning">
                {figure(usage.OtherRegistrarDomains, usage)} of these domains {usage.OtherRegistrarDomains === 1 && !usage.Capped ? "is" : "are"} sponsored by a registrar
                other than {contact.ClID}.
              </DotText>
            </p>
          )}
          {usage.Capped && (
            <p className="text-xs text-muted-foreground">
              More than {formatCount(usage.Domains)} domains name this contact. The figures describe the first {formatCount(usage.Domains)} read.
            </p>
          )}

          {hasDomains && (
            <div className="flex flex-col gap-3">
              <EditorialTable
                caption={`Domains that use ${contact.ID}`}
                columns={columns}
                rows={rows}
                rowKey={(d) => d.Name}
                loading={domainsLoading}
                empty="No domains found"
              />
              <p className="text-sm">
                <Link href={allHref} className={rowLink}>
                  {usage.Domains > rows.length ? `See all ${figure(usage.Domains, usage)} domains` : "Open in the domain list"}
                </Link>
              </p>
            </div>
          )}
        </>
      )}
    </Section>
  );
}

function PostalBlock({ info, incomplete }: { info: ContactPostalInfo; incomplete?: boolean }) {
  const a = info.Address ?? {};
  const lines = [a.Street1, a.Street2, a.Street3, [a.PC, a.City].filter(Boolean).join(" "), a.SP, a.CC].filter(Boolean);
  return (
    <Fact label={info.Type === "loc" ? "Localised form" : "Internationalised form"}>
      <span className="flex flex-col gap-0.5">
        <span>{info.Name || dash}</span>
        {info.Org && <span>{info.Org}</span>}
        {lines.map((line, i) => (
          <span key={i} className="text-muted-foreground">
            {line}
          </span>
        ))}
        {incomplete && (
          <span className="mt-1">
            <DotText tone="warning">Incomplete{info.Missing?.length ? `: no ${info.Missing.join(", ")}` : ""}</DotText>
          </span>
        )}
      </span>
    </Fact>
  );
}

/** What the registry holds for the contact. */
function Details({ contact }: { contact: ContactDetail }) {
  const statuses = Object.entries(contact.Status ?? {})
    .filter(([key, on]) => on && key !== "Linked")
    .map(([key]) => key);
  const disclosed = Object.entries(contact.Disclose ?? {})
    .filter(([, on]) => on)
    .map(([key]) => DISCLOSE_LABELS[key] ?? key);
  const postal = (contact.PostalInfo ?? []).filter((p): p is ContactPostalInfo => Boolean(p));
  const incomplete = (contact.IncompletePostalInfo ?? []).filter((p): p is ContactPostalInfo => Boolean(p));

  return (
    <Section id="contact-details" title="Details">
      <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-4">
        {postal.map((info) => (
          <PostalBlock key={info.Type} info={info} />
        ))}
        {incomplete.map((info) => (
          <PostalBlock key={`incomplete-${info.Type}`} info={info} incomplete />
        ))}
        <Fact label="Email">{contact.Email || dash}</Fact>
        <Fact label="Voice">{contact.Voice ? <span className="font-mono text-mono-md">{contact.Voice}</span> : dash}</Fact>
        <Fact label="Fax">{contact.Fax ? <span className="font-mono text-mono-md">{contact.Fax}</span> : dash}</Fact>
        <Fact label="RoID">
          <span className="font-mono text-mono-md">{contact.RoID}</span>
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
        <Fact label="Disclosed">{disclosed.length ? disclosed.join(", ") : <span className="text-muted-foreground">Nothing</span>}</Fact>
      </dl>
    </Section>
  );
}
