'use client';

import type { ReactNode } from 'react';
import Link from 'next/link';
import { ArrowRight, Search, X } from 'lucide-react';
import { Skeleton } from '@/components/ui/skeleton';
import { ExploreFailure } from '@/components/explore/ExploreFailure';
import type {
  ExploreApplication,
  ExploreOrganisationHit,
  ExploreRegistrar,
  ExploreSearchGroup,
  ExploreSearchResponse,
  ExploreTLD,
} from '@/lib/api/explore';
import { applicationHref, comparisonHref } from '@/lib/explore/address';
import { applicationStatus, dateLabel, tldLabel } from '@/lib/explore/format';
import { SEARCH_EXAMPLES, SEARCH_MAX_LENGTH, isSearchable, searchText } from '@/lib/explore/search';
import { useDebounce } from '@/lib/hooks/useDebounce';
import { useExploreSearch } from '@/lib/hooks/useExplore';
import { useExploreSearchStore } from '@/lib/stores/useExploreSearchStore';

const linkClass =
  'rounded-sm font-headline text-title-md text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring';

const GROUP_TITLE: Record<ExploreSearchGroup, string> = {
  applications: 'Applications',
  tlds: 'Delegated TLDs',
  applicants: 'Applicants',
  operators: 'Registry operators',
  registrars: 'Registrars',
};

/**
 * Explore's front door: one box, and what it finds in the groups the API
 * returns, in the API's order. Each result says what kind of record it is and
 * carries the identifier that tells it from its neighbours; two applications
 * for the same string are two results.
 *
 * What is typed goes to the Explore API and nowhere else. It is not written
 * to the address, a page title or any log, and the form carries
 * `ph-no-capture` so that product analytics, when it is on, leaves the field
 * and the results alone.
 */
export function ExploreSearch() {
  const typed = useExploreSearchStore((s) => s.text);
  const setTyped = useExploreSearchStore((s) => s.setText);
  // An emptied box clears the results at once; typing waits for a pause.
  const paused = useDebounce(typed, 300);
  const asked = typed.trim() === '' ? '' : paused;
  const search = useExploreSearch(asked);

  const waiting = typed.trim() !== '' && (searchText(typed) !== searchText(asked) || search.isFetching);
  const tooShort = typed.trim() !== '' && !isSearchable(typed);

  return (
    <div className="flex flex-col gap-8">
      <div className="flex max-w-3xl flex-col gap-3">
        <h1 className="text-headline-lg font-bold text-foreground max-md:text-2xl">
          Which registrars sponsor domains in TLDs like yours?
        </h1>
        <p className="text-sm leading-relaxed text-muted-foreground">
          Find a 2026 round application, a delegated gTLD, an organisation or a registrar. From an application, compare
          the registrars active in comparable TLDs, month by month, with every figure traced to its source report.
        </p>
      </div>

      <form
        role="search"
        aria-label="Explore"
        onSubmit={(e) => e.preventDefault()}
        className="ph-no-capture flex max-w-2xl flex-col gap-2"
      >
        <label htmlFor="explore-search" className="text-label-md text-muted-foreground">
          A string, an application ID, an organisation or an IANA registrar ID
        </label>
        <div className="flex items-center gap-3 border-b border-border pb-2 transition-colors duration-(--duration-state-change) focus-within:border-primary">
          <Search aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
          <input
            id="explore-search"
            type="search"
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            maxLength={SEARCH_MAX_LENGTH}
            autoComplete="off"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            enterKeyHint="search"
            aria-describedby="explore-search-hint"
            className="min-w-0 flex-1 bg-transparent font-headline text-xl outline-none placeholder:text-muted-foreground/60 [&::-webkit-search-cancel-button]:hidden"
            placeholder="accounting"
          />
          {typed && (
            <button
              type="button"
              aria-label="Clear the search"
              onClick={() => setTyped('')}
              className="rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <X aria-hidden="true" className="size-4" />
            </button>
          )}
        </div>
        <p id="explore-search-hint" className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
          <span>Try</span>
          {SEARCH_EXAMPLES.map((example) => (
            <button
              key={example}
              type="button"
              onClick={() => setTyped(example)}
              className="rounded-full border border-border px-2.5 py-0.5 font-mono text-xs text-foreground transition-colors duration-(--duration-state-change) hover:border-primary hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {example}
            </button>
          ))}
        </p>
      </form>

      <section aria-label="Search results" aria-busy={waiting} className="ph-no-capture flex min-h-40 flex-col gap-8">
        {tooShort ? (
          <p role="status" className="text-sm text-muted-foreground">
            Type at least two characters, or a single digit for an IANA registrar ID.
          </p>
        ) : typed.trim() === '' ? null : search.isError && !waiting ? (
          <ExploreFailure what="The search results" error={search.error} onRetry={() => void search.refetch()} />
        ) : waiting || !search.data ? (
          <div role="status" aria-label="Searching" className="flex max-w-2xl flex-col gap-3">
            <Skeleton className="h-4 w-32" />
            <Skeleton className="h-6 w-72" />
            <Skeleton className="h-6 w-56" />
          </div>
        ) : (
          <Results results={search.data} />
        )}
      </section>
    </div>
  );
}

function Results({ results }: { results: ExploreSearchResponse }) {
  const empty =
    results.applications.length === 0 &&
    results.tlds.length === 0 &&
    results.applicants.length === 0 &&
    results.operators.length === 0 &&
    results.registrars.length === 0;

  if (empty) {
    return (
      <div role="status" className="flex max-w-xl flex-col gap-1 text-sm">
        <p className="font-semibold text-foreground">Nothing matches that search.</p>
        <p className="text-muted-foreground">
          Explore looked for a 2026 round application, a delegated gTLD, an applicant, a registry operator and a
          registrar. Check the spelling, or search for an application ID or an IANA registrar ID exactly.
        </p>
      </div>
    );
  }

  const cut = (group: ExploreSearchGroup) => results.more.includes(group);

  return (
    <>
      <p role="status" className="sr-only">
        Results are listed below, by kind.
      </p>
      <Group group="applications" cut={cut('applications')} count={results.applications.length}>
        {results.applications.map(({ application }) => (
          <ApplicationResult key={application.applicationId} application={application} />
        ))}
      </Group>
      <Group group="tlds" cut={cut('tlds')} count={results.tlds.length}>
        {results.tlds.map(({ tld }) => (
          <TLDResult key={tld.name} tld={tld} />
        ))}
      </Group>
      <Group group="applicants" cut={cut('applicants')} count={results.applicants.length}>
        {results.applicants.map((hit) => (
          <OrganisationResult key={hit.slug} hit={hit} kind="Applicant" />
        ))}
      </Group>
      <Group group="operators" cut={cut('operators')} count={results.operators.length}>
        {results.operators.map((hit) => (
          <OrganisationResult key={hit.slug} hit={hit} kind="Registry operator" />
        ))}
      </Group>
      <Group group="registrars" cut={cut('registrars')} count={results.registrars.length}>
        {results.registrars.map(({ registrar }) => (
          <RegistrarResult key={registrar.ianaId} registrar={registrar} />
        ))}
      </Group>
    </>
  );
}

function Group({
  group,
  cut,
  count,
  children,
}: {
  group: ExploreSearchGroup;
  cut: boolean;
  count: number;
  children: ReactNode;
}) {
  if (count === 0) return null;
  const id = `explore-results-${group}`;
  return (
    <section aria-labelledby={id} className="flex max-w-3xl flex-col">
      <h2 id={id} className="pb-2 font-sans text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
        {GROUP_TITLE[group]}
      </h2>
      <ul className="flex flex-col border-t border-border">{children}</ul>
      {cut && (
        <p className="pt-2 text-xs text-muted-foreground">
          More {GROUP_TITLE[group].toLowerCase()} match than are shown. Type more to narrow the search.
        </p>
      )}
    </section>
  );
}

function Row({ children }: { children: ReactNode }) {
  return <li className="flex flex-col gap-1 border-b border-border/60 py-3">{children}</li>;
}

function Facts({ children }: { children: ReactNode }) {
  return <span className="flex flex-wrap gap-x-2 gap-y-0.5 text-xs text-muted-foreground">{children}</span>;
}

function Dot() {
  return <span aria-hidden="true">·</span>;
}

function ApplicationResult({ application }: { application: ExploreApplication }) {
  return (
    <Row>
      <Link href={applicationHref(application.applicationId)} className={`${linkClass} self-start`}>
        {tldLabel(application.string, application.uLabel)}
        {application.uLabel && <span className="ml-2 font-mono text-xs text-muted-foreground">{application.string}</span>}
      </Link>
      <Facts>
        <span>Application</span>
        <Dot />
        <span className="font-mono">{application.applicationId}</span>
        <Dot />
        <span>{application.applicant}</span>
        <Dot />
        <span>{applicationStatus(application)}</span>
      </Facts>
    </Row>
  );
}

function TLDResult({ tld }: { tld: ExploreTLD }) {
  const delegated = dateLabel(tld.delegatedOn);
  return (
    <Row>
      <span className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
        <span className="font-headline text-title-md text-foreground">
          {tldLabel(tld.name, tld.uLabel)}
          {tld.uLabel && <span className="ml-2 font-mono text-xs text-muted-foreground">{tld.name}</span>}
        </span>
        <Link
          href={comparisonHref({ tlds: [tld.name] })}
          aria-label={`Registrars in ${tldLabel(tld.name, tld.uLabel)}`}
          className="inline-flex items-center gap-1 rounded-sm text-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          Registrars in this TLD
          <ArrowRight aria-hidden="true" className="size-3.5" />
        </Link>
      </span>
      <Facts>
        <span>Delegated TLD</span>
        {tld.registryOperator && (
          <>
            <Dot />
            <span>{tld.registryOperator}</span>
          </>
        )}
        {delegated && (
          <>
            <Dot />
            <span>Delegated {delegated}</span>
          </>
        )}
        {tld.contractTerminated && (
          <>
            <Dot />
            <span>Contract terminated</span>
          </>
        )}
      </Facts>
    </Row>
  );
}

// Organisations and registrars have no page yet (they come with the TLD,
// organisation and registrar pages), so their results are text, not links.
function OrganisationResult({ hit, kind }: { hit: ExploreOrganisationHit; kind: string }) {
  return (
    <Row>
      <span className="font-headline text-title-md text-foreground">{hit.name}</span>
      <Facts>
        <span>{kind}</span>
      </Facts>
    </Row>
  );
}

function RegistrarResult({ registrar }: { registrar: ExploreRegistrar }) {
  return (
    <Row>
      <span className="font-headline text-title-md text-foreground">{registrar.name}</span>
      <Facts>
        <span>Registrar</span>
        <Dot />
        <span className="font-mono">IANA {registrar.ianaId}</span>
        <Dot />
        <span>{registrar.status}</span>
      </Facts>
    </Row>
  );
}
