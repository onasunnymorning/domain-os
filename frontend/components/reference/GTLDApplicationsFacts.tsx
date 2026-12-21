'use client';

import Link from 'next/link';
import { Badge } from '@/components/ui/badge';
import type { GTLDApplication, ReferenceSetStatus, TLDReference } from '@/lib/api/reference';
import { GTLD_APPLICATION_ACTIVE, activeGTLDApplications } from '@/lib/utils/reference';
import { ReferenceSourceLine } from './GTLDContractFacts';

/** How many applicants a sentence names before it counts the rest. */
const NAMED_APPLICANTS = 3;

/** An application's status as ICANN writes it; only Active is still in the round. */
export function GTLDApplicationStatusBadge({ status }: { status: string }) {
  return <Badge variant={status === GTLD_APPLICATION_ACTIVE ? 'secondary' : 'outline'}>{status}</Badge>;
}

/** What kind of string the applicant says it is, from the export's type flags. */
function applicationKinds(a: GTLDApplication): string[] {
  const kinds: string[] = [];
  if (a.brand) kinds.push('Brand');
  if (a.community) kinds.push('Community');
  if (a.geoConfirmed) kinds.push('Geographic (confirmed)');
  else if (a.geoSelfDesignated) kinds.push('Geographic (self-designated)');
  if (a.idn) kinds.push('IDN');
  return kinds;
}

function ApplicationRow({ application: a }: { application: GTLDApplication }) {
  const details = [a.type, ...applicationKinds(a), a.processingStage, a.location].filter(Boolean);
  const variants = a.variants ?? [];
  const labels = a.labels ?? [];
  return (
    <li className="space-y-1 rounded-md border border-border/60 p-2.5">
      <div className="flex flex-wrap items-center gap-2">
        <span className="min-w-0 break-words text-xs font-medium text-foreground">{a.applicant}</span>
        <GTLDApplicationStatusBadge status={a.status} />
      </div>
      {details.length > 0 && <p className="text-[11px] text-muted-foreground">{details.join(' · ')}</p>}
      {variants.length > 0 && (
        <p className="text-[11px] text-muted-foreground">
          With {variants.length === 1 ? 'variant' : 'variants'}{' '}
          {variants.map((v) => (v.uLabel ? `.${v.uLabel} (${v.name})` : `.${v.name}`)).join(', ')}
        </p>
      )}
      {labels.length > 0 && <p className="text-[11px] text-muted-foreground">Flagged: {labels.join(', ')}</p>}
      <p className="font-mono text-[11px] text-muted-foreground">{a.applicationId}</p>
    </li>
  );
}

/**
 * The 2026 round applications for one string, as history: every application
 * with its own status, withdrawn and deactivated ones included, and the
 * upload they came from (ADR 0027). Read-only. An applicant is not the
 * operator of anything yet, and nothing here says who will be.
 *
 * Renders nothing when the answer has no applications part at all, which is
 * an API older than this page.
 */
export function GTLDApplicationsFacts({ reference }: { reference: TLDReference }) {
  if (reference.icannGtldApplications === undefined) return null;
  const source = reference.icannGtldApplications;
  if (!source) {
    return (
      <p className="text-sm text-muted-foreground">
        The 2026 round applications have not been uploaded yet. See{' '}
        <Link href="/reference" className="text-primary hover:underline">
          Reference Data
        </Link>
        .
      </p>
    );
  }
  const applications = reference.gtldApplications ?? [];
  if (applications.length === 0) {
    return (
      <div className="space-y-1.5">
        <p className="text-sm text-muted-foreground">Nobody applied for .{reference.name} in the 2026 round.</p>
        <ReferenceSourceLine status={source} className="text-xs text-muted-foreground" />
      </div>
    );
  }
  const active = activeGTLDApplications(applications);
  // One applicant can hold two applications for a string; contention is between applicants.
  const applicants = new Set(active.map((a) => a.applicant)).size;
  return (
    <div className="space-y-2.5">
      <p className="text-xs text-foreground/80">
        {applications.length} {applications.length === 1 ? 'application' : 'applications'}, {active.length} still active.
        {applicants > 1 && ' Several applicants are active for this string: ICANN has not settled who gets it.'}
      </p>
      <ul className="space-y-2">
        {applications.map((a) => (
          <ApplicationRow key={a.applicationId} application={a} />
        ))}
      </ul>
      <ReferenceSourceLine status={source} className="text-xs text-muted-foreground" />
    </div>
  );
}

/**
 * One line for the TLD wizard about a name nobody holds a contract for: who
 * applied for it in the 2026 round. It is made from the active applications
 * only, and when several applicants are active it says so instead of picking
 * one. A suggestion to read, never a value filled in.
 *
 * Renders nothing when nobody applied for the name.
 */
export function GTLDApplicationsHint({
  applications,
  source,
}: {
  applications: GTLDApplication[];
  source: ReferenceSetStatus;
}) {
  if (applications.length === 0) return null;
  const active = activeGTLDApplications(applications);
  const applicants = [...new Set(active.map((a) => a.applicant))];
  const named = applicants.slice(0, NAMED_APPLICANTS).join('; ');
  const more = applicants.length - NAMED_APPLICANTS;
  // ICANN's own words for where the applications stand, whatever they are.
  const statuses = [...new Set(applications.map((a) => a.status))].join(', ');

  return (
    <div className="space-y-0.5">
      <p className="text-[11px] text-foreground/80">
        {active.length === 0 ? (
          <>
            Applied for in the 2026 round, but no application is still active: {statuses}.
          </>
        ) : applicants.length === 1 ? (
          <>
            Applied for in the 2026 round by <span className="font-medium">{applicants[0]}</span>, status{' '}
            {active[0].status}.
          </>
        ) : (
          <>
            Applied for in the 2026 round by {applicants.length} applicants, all with status {GTLD_APPLICATION_ACTIVE}:{' '}
            <span className="font-medium">{named}</span>
            {more > 0 && ` and ${more} more`}. ICANN has not settled who gets it, so none is proposed as the operator.
          </>
        )}
      </p>
      <ReferenceSourceLine status={source} />
    </div>
  );
}
