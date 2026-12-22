'use client';

import type { ReactNode } from 'react';
import Link from 'next/link';
import { ArrowLeft, ArrowRight } from 'lucide-react';
import { DataRefusal } from '@/components/editorial';
import { Skeleton } from '@/components/ui/skeleton';
import { ExploreFailure } from '@/components/explore/ExploreFailure';
import { LeadingAnswer } from '@/components/explore/LeadingAnswer';
import { isExploreApiError, type ExploreApplicationResponse, type ExplorePeer } from '@/lib/api/explore';
import { EXPLORE_HOME, applicationHref, comparisonHref } from '@/lib/explore/address';
import { applicationStatus, dateLabel, monthLabel, tldLabel } from '@/lib/explore/format';
import { useExploreApplication, useExploreComparison } from '@/lib/hooks/useExplore';

const microLabel = 'font-sans text-[11px] font-semibold uppercase tracking-wider text-muted-foreground';
const linkClass =
  'rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring';

/**
 * One application of the 2026 round: who applied, what ICANN publishes about
 * it and when that was last seen, then the delegated TLDs suggested as
 * comparable, each with why it was chosen and how it differs. From there the
 * visitor opens the comparison of those TLDs.
 *
 * The peers' figures are about the peers. Nothing on this page attributes a
 * volume to the applied-for string, and nothing here says which of several
 * applications for one string will proceed.
 */
export function ExploreApplication({ id }: { id: string }) {
  const application = useExploreApplication(id);

  if (application.isLoading) {
    return (
      <div role="status" aria-label="Loading the application" className="flex flex-col gap-4">
        <Skeleton className="h-9 w-64" />
        <Skeleton className="h-4 w-80" />
        <Skeleton className="h-24 w-full max-w-2xl" />
      </div>
    );
  }

  if (application.isError || !application.data) {
    const missing = isExploreApiError(application.error) && application.error.code === 'not_found';
    return (
      <div className="flex flex-col gap-6">
        <BackToSearch />
        {missing ? (
          <DataRefusal
            what="This application"
            reason={`Explore has no application with the ID ${id}. An ID is written in capitals, as ICANN publishes it; a search finds it in any case.`}
          />
        ) : (
          <ExploreFailure what="The application" error={application.error} onRetry={() => void application.refetch()} />
        )}
      </div>
    );
  }

  return <Profile profile={application.data} />;
}

function BackToSearch() {
  return (
    <Link href={EXPLORE_HOME} className={`${linkClass} inline-flex items-center gap-1 self-start text-sm`}>
      <ArrowLeft aria-hidden="true" className="size-3.5" />
      Search
    </Link>
  );
}

function Profile({ profile }: { profile: ExploreApplicationResponse }) {
  const { application, peers } = profile;
  const label = tldLabel(application.string, application.uLabel);
  // Observations come oldest first: the last is the state shown above, and
  // the list's own date stands in when none is recorded.
  const latest = profile.observations[profile.observations.length - 1];
  const lastSeen = dateLabel(latest?.lastObservedAt) || dateLabel(profile.listAsOf);
  const earlier = profile.observations.slice(0, -1).reverse();

  return (
    <div className="flex flex-col gap-10">
      <BackToSearch />

      <header className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <p className={microLabel}>2026 round application</p>
          <h1 className="text-headline-lg font-bold text-foreground max-md:text-2xl">
            {label}
            {application.uLabel && (
              <span className="ml-3 font-mono text-sm font-medium text-muted-foreground">{application.string}</span>
            )}
          </h1>
        </div>
        <dl className="grid max-w-3xl grid-cols-1 gap-x-10 gap-y-3 text-sm sm:grid-cols-2">
          <Fact term="Applicant">{application.applicant}</Fact>
          <Fact term="Application ID">
            <span className="font-mono">{application.applicationId}</span>
          </Fact>
          <Fact term="Status published by ICANN">{applicationStatus(application)}</Fact>
          {application.type && <Fact term="Type">{application.type}</Fact>}
          <Fact term={profile.listed ? 'Observed' : 'Last observed'}>
            {lastSeen || 'Not recorded'}
          </Fact>
        </dl>
        {!profile.listed && (
          <p role="note" className="max-w-2xl text-sm text-warning">
            This application is no longer in ICANN&apos;s published list. What is shown is what was last observed.
          </p>
        )}
      </header>

      {profile.sameString.length > 0 && (
        <section aria-labelledby="explore-same-string" className="flex max-w-3xl flex-col gap-2">
          <h2 id="explore-same-string" className={microLabel}>
            Other applications for {label}
          </h2>
          <p className="text-sm text-muted-foreground">
            More than one organisation applied for this string. Each application is its own record; nothing here says
            which will proceed.
          </p>
          <ul className="flex flex-col border-t border-border">
            {profile.sameString.map((other) => (
              <li key={other.applicationId} className="flex flex-col gap-0.5 border-b border-border/60 py-2.5 text-sm">
                <Link href={applicationHref(other.applicationId)} className={`${linkClass} self-start font-mono`}>
                  {other.applicationId}
                </Link>
                <span className="text-xs text-muted-foreground">
                  {other.applicant} · {applicationStatus(other)}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-labelledby="explore-activity" className="flex flex-col gap-6">
        <div className="flex max-w-3xl flex-col gap-2">
          <h2 id="explore-activity" className="text-headline-md font-bold text-foreground">
            Activity in comparable TLDs
          </h2>
          <p className="text-sm leading-relaxed text-muted-foreground">
            {label} is an application and has no registrations. The TLDs below are delegated and were chosen as
            comparable to it; their figures are theirs, not a forecast for {label}.
          </p>
        </div>

        {peers.length === 0 ? (
          <div role="status" className="flex max-w-xl flex-col gap-2 text-sm">
            <p className="font-semibold text-foreground">No comparable TLDs have been suggested for this application yet.</p>
            <p className="text-muted-foreground">
              You can still choose delegated gTLDs yourself and compare the registrars active in them.
            </p>
            <Link
              href={comparisonHref({ tlds: [], from: application.applicationId })}
              className={`${linkClass} inline-flex items-center gap-1 self-start`}
            >
              Choose TLDs to compare
              <ArrowRight aria-hidden="true" className="size-3.5" />
            </Link>
          </div>
        ) : (
          <>
            <Answer profile={profile} />
            <ul className="grid grid-cols-1 gap-x-12 gap-y-8 lg:grid-cols-2">
              {peers.map((peer) => (
                <Peer key={peer.tld.name} peer={peer} />
              ))}
            </ul>
          </>
        )}
      </section>

      {earlier.length > 0 && (
        <section aria-labelledby="explore-earlier" className="flex max-w-3xl flex-col gap-2">
          <h2 id="explore-earlier" className={microLabel}>
            Earlier published states
          </h2>
          <ul className="flex flex-col border-t border-border">
            {earlier.map((o) => (
              <li key={`${o.observedAt}-${o.status}-${o.processingStage ?? ''}`} className="border-b border-border/60 py-2.5 text-sm">
                <span className="text-foreground">{applicationStatus(o)}</span>
                <span className="ml-2 text-xs text-muted-foreground">
                  {o.applicant} · observed {dateLabel(o.observedAt)} to {dateLabel(o.lastObservedAt)}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

function Fact({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className={microLabel}>{term}</dt>
      <dd className="text-foreground">{children}</dd>
    </div>
  );
}

/**
 * The first answer, before any table: which registrar leads across the
 * suggested peers in the month the API proposes, and the way into the full
 * comparison. Every figure in the sentence is one the comparison returned.
 */
function Answer({ profile }: { profile: ExploreApplicationResponse }) {
  const suggested = profile.comparison;
  const comparison = useExploreComparison(suggested?.tlds ?? [], suggested?.month, !!suggested);
  const from = profile.application.applicationId;

  if (!suggested) {
    return (
      <div role="status" className="flex max-w-2xl flex-col gap-2 text-sm">
        <p className="font-semibold text-foreground">No month can be compared across these TLDs yet.</p>
        <p className="text-muted-foreground">
          A comparison needs a month for which every one of them has a published report.
        </p>
        <Link
          href={comparisonHref({ tlds: profile.peers.map((p) => p.tld.name), from })}
          className={`${linkClass} inline-flex items-center gap-1 self-start`}
        >
          See what each TLD has published
          <ArrowRight aria-hidden="true" className="size-3.5" />
        </Link>
      </div>
    );
  }

  const href = comparisonHref({ tlds: suggested.tlds, month: suggested.month, from });

  return (
    <div className="flex max-w-3xl flex-col gap-3">
      <h3 className="font-headline text-xl font-semibold text-foreground">Which registrars should we research first?</h3>
      {comparison.isLoading ? (
        <Skeleton className="h-12 w-full max-w-xl" />
      ) : comparison.data?.status === 'complete' ? (
        <LeadingAnswer comparison={comparison.data} />
      ) : (
        // The comparison page shows why, and what can be done about it.
        <p className="text-sm text-muted-foreground">
          The figures for {monthLabel(suggested.month)} could not be shown here. The comparison explains what is
          available.
        </p>
      )}
      <Link
        href={href}
        className="inline-flex items-center gap-1.5 self-start rounded-md bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground transition-colors duration-(--duration-state-change) hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background"
      >
        Compare registrars across these TLDs
        <ArrowRight aria-hidden="true" className="size-4" />
      </Link>
    </div>
  );
}

function Peer({ peer }: { peer: ExplorePeer }) {
  const { tld } = peer;
  const label = tldLabel(tld.name, tld.uLabel);
  const delegated = dateLabel(tld.delegatedOn);
  return (
    <li className="flex flex-col gap-3 border-t border-border pt-4">
      <div className="flex flex-col gap-1">
        <h3 className="font-headline text-xl font-semibold text-foreground">{label}</h3>
        <p className="text-xs leading-relaxed text-muted-foreground">
          {tld.registryOperator && `Operated by ${tld.registryOperator}. `}
          {delegated && `Delegated ${delegated}. `}
          {peer.latestMonth ? `Latest report: ${monthLabel(peer.latestMonth)}.` : 'No report published yet.'}
        </p>
        <p className="text-xs text-muted-foreground">
          {peer.reviewed ? 'Reviewed by a person' : 'Suggested by a rule, not reviewed by a person'}
          {peer.basis === 'application' ? ', chosen for this application.' : ', chosen for this string.'}
        </p>
      </div>
      <Reasons title={`Why ${label} is comparable`} items={peer.matching} none="No matching attribute is recorded." />
      <Reasons title="How it differs" items={peer.differences} none="No difference is recorded." />
    </li>
  );
}

function Reasons({ title, items, none }: { title: string; items: string[]; none: string }) {
  return (
    <div className="flex flex-col gap-1">
      <h4 className={microLabel}>{title}</h4>
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">{none}</p>
      ) : (
        <ul className="flex list-disc flex-col gap-1 pl-4 text-sm leading-relaxed text-foreground/90 marker:text-muted-foreground/60">
          {items.map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
