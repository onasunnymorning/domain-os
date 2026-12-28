/**
 * The contacts list: every contact in the registry, a page at a time, drawn
 * as type over the backdrop. A row says whose the contact is and whether
 * anything uses it; the filters are kept in the address, so a filtered list
 * can be linked to (ADR 0033).
 */

"use client";

import { Suspense, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { formatDistanceToNow } from "date-fns";
import { X } from "lucide-react";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import {
  DataRefusal,
  EditorialTable,
  ExportButton,
  FilterBar,
  InlineSearch,
  InlineSelect,
  PageBar,
  PinViewButton,
  Pinned,
  PinnedRegion,
  type EditorialColumn,
  type InlineOption,
} from "@/components/editorial";
import { DotText, ListFooter, Pager, dash, rowLink, textAction } from "@/components/editorial/listParts";
import { CopyButton } from "@/components/ui/copy-button";
import {
  AGE_OPTIONS,
  ALL,
  EMPTY_FILTERS,
  SEARCH_MIN,
  SORT_OPTIONS,
  STATUS_OPTIONS,
  USAGE_OPTIONS,
  contactCountParams,
  contactListParams,
  countLabel,
  filterSummary,
  filtersFromSearch,
  filtersToSearch,
  isFiltered,
  searchTooShort,
  type ContactFilters,
} from "@/lib/contacts/listFilters";
import { countryOptions } from "@/lib/contacts/countries";
import { useContactCount, useContacts } from "@/lib/hooks/useContacts";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useRegistrars } from "@/lib/hooks/useRegistrars";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { formatCount } from "@/lib/portfolio/format";
import type { ContactListItem, ContactListParams } from "@/lib/types/contact";
import { cn } from "@/lib/utils";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const PAGE_SIZE = 50;

function ago(date?: string) {
  return date ? formatDistanceToNow(new Date(date), { addSuffix: true }) : dash;
}

export default function ContactsPage() {
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <ContactsPageInner />
      </Suspense>
    </DashboardLayout>
  );
}

function ContactsPageInner() {
  const router = useRouter();
  const pathname = usePathname();
  const urlSearch = useSearchParams();

  // Every filter in one value, read from the address once.
  const [f, setF] = useState<ContactFilters>(() => filtersFromSearch(new URLSearchParams(urlSearch.toString())));
  const set = (patch: Partial<ContactFilters>) => setF((prev) => ({ ...prev, ...patch }));

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  // The address follows the filters; replaced, so typing stacks no history.
  const query = filtersToSearch(f).toString();
  useEffect(() => {
    router.replace(`${pathname}${query ? `?${query}` : ""}`, { scroll: false });
  }, [query, pathname, router]);

  // What is asked of the API waits for typing to pause.
  const asked = useDebounce(f, 300);
  const countryChoices = useMemo(() => [{ value: ALL, label: "All" }, ...countryOptions(f.country)], [f.country]);
  const listParams = useMemo(() => contactListParams(asked), [asked]);
  const countParams = useMemo(() => contactCountParams(asked), [asked]);

  // Where the reader is in the list. A cursor belongs to the filters and
  // the order that issued it, so the place is kept with them: once they
  // change it is the first page again, and no stale cursor is ever sent.
  const [place, setPlace] = useState<{ of: ContactListParams; cursor?: string; stack: string[] }>({ of: listParams, stack: [] });
  const cursor = place.of === listParams ? place.cursor : undefined;
  const cursorStack = place.of === listParams ? place.stack : [];

  const params: ContactListParams = useMemo(() => ({ pagesize: PAGE_SIZE, cursor, ...listParams }), [cursor, listParams]);

  // The page on screen stays, dimmed, while the next one is fetched.
  const { data, isLoading, isPlaceholderData, error, refetch } = useContacts(params, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);
  // The count reads the same filters as the list; the page works without it.
  const { data: countData } = useContactCount(countParams);
  const { data: registrarData } = useRegistrars({ pagesize: 200 });

  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;
  const filtered = isFiltered(f);
  const tooShort = searchTooShort(f);

  const registrarOptions: InlineOption<string>[] = [
    { value: ALL, label: "All" },
    ...(registrarData?.Data ?? []).map((r) => ({ value: r.ClID, label: r.Name || r.ClID, hint: r.Name ? r.ClID : undefined })),
  ];
  // A registrar named in the address is offered even when it is past the
  // first 200 the selector lists.
  if (f.clid !== ALL && !registrarOptions.some((o) => o.value === f.clid)) {
    registrarOptions.push({ value: f.clid, label: f.clid });
  }
  const registrarName = (clid: string) => registrarData?.Data?.find((r) => r.ClID === clid)?.Name;
  const withAll = (options: InlineOption<string>[]): InlineOption<string>[] => [{ value: ALL, label: "All" }, ...options];

  // The order is a choice, not a filter: Reset leaves it.
  const reset = () => setF((prev) => ({ ...EMPTY_FILTERS, sort: prev.sort }));

  const href = (c: ContactListItem) => `/contacts/${encodeURIComponent(c.ID)}`;

  const columns: EditorialColumn<ContactListItem>[] = [
    {
      id: "contact",
      header: "Contact",
      cell: (c) => (
        <span className="group/name inline-flex items-center gap-1.5">
          <Link
            href={href(c)}
            onClick={(e) => e.stopPropagation()}
            className="whitespace-nowrap rounded-sm font-mono text-[15px] text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {c.ID}
          </Link>
          <CopyButton
            value={c.ID}
            variant="none"
            size="none"
            className="shrink-0 rounded p-0.5 text-muted-foreground/0 transition-colors hover:!text-foreground focus-visible:text-muted-foreground group-hover/name:text-muted-foreground"
            iconClassName="h-3.5 w-3.5"
            tooltip="Copy contact ID"
          />
        </span>
      ),
    },
    {
      id: "name",
      header: "Name",
      cell: (c) =>
        c.Name || c.Org ? (
          <span className="flex flex-col whitespace-nowrap">
            <span>{c.Name || dash}</span>
            {c.Org && <span className="text-xs text-muted-foreground">{c.Org}</span>}
          </span>
        ) : (
          dash
        ),
    },
    {
      id: "email",
      header: "Email",
      from: "lg",
      className: "text-muted-foreground",
      cell: (c) => c.Email || dash,
    },
    {
      id: "country",
      header: "Country",
      from: "lg",
      cell: (c) =>
        c.CC ? (
          <button
            type="button"
            title={`Only contacts in ${c.CC}`}
            onClick={(e) => {
              e.stopPropagation();
              set({ country: c.CC });
            }}
            className={cn(textAction, "font-mono text-mono-md")}
          >
            {c.CC}
          </button>
        ) : (
          dash
        ),
    },
    {
      id: "registrar",
      header: "Registrar",
      cell: (c) => (
        <Link
          href={`/registrars/${encodeURIComponent(c.ClID)}`}
          onClick={(e) => e.stopPropagation()}
          title={registrarName(c.ClID) ? `${registrarName(c.ClID)} (${c.ClID})` : `View registrar ${c.ClID}`}
          className={cn(rowLink, "whitespace-nowrap font-mono text-mono-md")}
        >
          {c.ClID}
        </Link>
      ),
    },
    {
      id: "created",
      header: "Created",
      from: "xl",
      className: "whitespace-nowrap text-muted-foreground",
      cell: (c) => <span title={c.CrDate}>{ago(c.CrDate)}</span>,
    },
    {
      id: "usage",
      header: "Usage",
      className: "whitespace-nowrap",
      cell: (c) => <DotText tone={c.Used ? "ok" : "muted"}>{c.Used ? "In use" : "Unused"}</DotText>,
    },
  ];

  // The cursor says where a page starts, not how many came before it; the
  // pages walked to get here do.
  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;
  const total = countData ? countLabel(countData, formatCount) : undefined;
  // A page past the first keeps its way back even when it turns out empty.
  const paged = !error && !isLoading && (rows.length > 0 || Boolean(cursor));

  return (
    <PinnedRegion className="flex flex-col gap-4">
      <Pinned order={0}>
        <PageBar title="Contacts">
          {total !== undefined && countData && (
            <span
              className="font-mono text-xs tabular-nums text-muted-foreground"
              title={filtered ? `${total} contacts match these filters` : `${total} contacts`}
            >
              {countLabel(countData, formatCompactNumber)}
            </span>
          )}
        </PageBar>
      </Pinned>

      <Pinned order={1}>
        <FilterBar label="Filter contacts">
          <div ref={searchRef}>
            <InlineSearch label="ID, email, name or organisation" value={f.q} onChange={(q) => set({ q })} shortcut="/" inset className="w-80" />
          </div>
          <InlineSelect
            label="Registrar"
            prefix="Registrar:"
            value={f.clid}
            options={registrarOptions}
            onChange={(clid) => set({ clid })}
            searchable
          />
          <InlineSelect label="Usage" prefix="Usage:" value={f.usage} options={withAll(USAGE_OPTIONS)} onChange={(usage) => set({ usage })} />
          <InlineSelect
            label="Status"
            prefix="Status:"
            value={f.status}
            options={withAll(STATUS_OPTIONS)}
            onChange={(status) => set({ status })}
            searchable
          />
          <InlineSelect label="Age" prefix="Age:" value={f.age} options={[{ value: ALL, label: "Any" }, ...AGE_OPTIONS]} onChange={(age) => set({ age })} />
          <InlineSelect
            label="Country"
            prefix="Country:"
            value={f.country || ALL}
            options={countryChoices}
            onChange={(country) => set({ country: country === ALL ? "" : country })}
            searchable
          />
          {filtered && (
            <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
              <X aria-hidden="true" className="size-3.5" />
              Reset
            </button>
          )}
          <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
            <InlineSelect label="Sort" prefix="Sort:" value={f.sort} options={SORT_OPTIONS} onChange={(sort) => set({ sort })} />
            {query && <PinViewButton href={`${pathname}?${query}`} label={`Contacts · ${filterSummary(f)}`} />}
            <ExportButton list="contacts" params={() => ({ ...contactListParams(f) })} disabled={rows.length === 0 || tooShort} />
          </span>
          {tooShort && (
            <p role="status" className="basis-full text-xs text-muted-foreground">
              Type at least {SEARCH_MIN} characters to search. Until then the list is not narrowed by the text.
            </p>
          )}
          {f.usage === "unused" && f.age === ALL && (
            <p className="basis-full text-xs text-muted-foreground">
              Contacts created today are left out: a registrar makes a contact moments before the domain that uses it.
            </p>
          )}
        </FilterBar>
      </Pinned>

      {error ? (
        <DataRefusal what="The contact list" reason={refusal(error)} onRetry={() => void refetch()} />
      ) : (
        <div aria-busy={turning} className={cn("transition-opacity duration-(--duration-state-change)", turning && "opacity-60")}>
          <EditorialTable
            caption="Contacts"
            pinnedHeader
            columns={columns}
            rows={rows}
            rowKey={(c) => c.ID}
            onRowClick={(c) => router.push(href(c))}
            loading={isLoading}
            empty={
              cursor ? (
                "No more contacts: the page before this one was the last."
              ) : filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No contacts match these filters</span>
                  <span>Clear one or more filters to see every contact.</span>
                </span>
              ) : (
                "No contacts found"
              )
            }
          />
        </div>
      )}

      {paged && (
        <ListFooter
          pager={
            <Pager
              busy={turning}
              onPrevious={
                cursor
                  ? () => {
                      const stack = [...cursorStack];
                      setPlace({ of: listParams, cursor: stack.pop(), stack });
                    }
                  : undefined
              }
              onNext={
                nextCursor && rows.length === PAGE_SIZE
                  ? () => setPlace({ of: listParams, cursor: nextCursor, stack: cursor ? [...cursorStack, cursor] : cursorStack })
                  : undefined
              }
            />
          }
        >
          {rows.length > 0 && (
            <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
              {formatCount(first)}–{formatCount(first + rows.length - 1)}
              {total !== undefined && ` of ${total}`}
            </span>
          )}
        </ListFooter>
      )}
    </PinnedRegion>
  );
}

/** Why the list could not be read, in the API's own words where it gave any. */
function refusal(error: unknown): string {
  const said = (error as { response?: { data?: { error?: string } } })?.response?.data?.error;
  return said || (error as Error).message;
}
