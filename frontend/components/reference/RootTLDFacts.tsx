'use client';

import { formatDistanceToNow } from 'date-fns';
import type { RootTLDContact, TLDReference } from '@/lib/api/reference';
import { referenceDate } from '@/lib/utils/reference';
import { ReferenceSourceLine } from './GTLDContractFacts';

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex gap-2 text-xs">
      <dt className="w-36 shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-words text-foreground">{children}</dd>
    </div>
  );
}

function age(value: string): string {
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? 'at an unknown time' : formatDistanceToNow(d, { addSuffix: true });
}

/** Who a contact is, by its organisation: the person's name alone is not shown here. */
function contactOrganisation(c?: RootTLDContact): string {
  return c?.organisation?.trim() ?? '';
}

/**
 * What IANA publishes about one TLD: whether it is in the root zone, where
 * its RDAP service answers, and IANA's own record of it. Read-only, each part
 * with its source and age (ADR 0027).
 *
 * Renders nothing when the answer has no IANA part at all, which is an API
 * older than this page.
 */
export function RootTLDFacts({ reference }: { reference: TLDReference }) {
  if (reference.ianaTlds === undefined) return null;
  const { rootTld: root, ianaTlds: list } = reference;

  if (!list) {
    return <p className="text-sm text-muted-foreground">IANA&apos;s root zone list has not been fetched yet.</p>;
  }
  if (!root) {
    return (
      <div className="space-y-1.5">
        <p className="text-sm text-muted-foreground">Not in IANA&apos;s root zone: .{reference.name} is not delegated.</p>
        <ReferenceSourceLine status={list} className="text-xs text-muted-foreground" />
      </div>
    );
  }

  const record = root.record;
  const nameservers = record?.nameservers ?? [];
  const dsRecords = record?.dsRecords ?? [];
  const admin = contactOrganisation(record?.administrative);
  const tech = contactOrganisation(record?.technical);

  return (
    <div className="space-y-2.5">
      <dl className="space-y-1.5">
        <Fact label="Root zone">In IANA&apos;s root zone</Fact>
        {root.uLabel && <Fact label="Unicode form">.{root.uLabel}</Fact>}
        {record?.manager && <Fact label="Manager">{record.manager}</Fact>}
        {admin && <Fact label="Administrative contact">{admin}</Fact>}
        {tech && <Fact label="Technical contact">{tech}</Fact>}
        {record?.registeredOn && <Fact label="In the root since">{referenceDate(record.registeredOn)}</Fact>}
        {record && (
          <Fact label="Name servers">
            {nameservers.length === 0 ? (
              <span className="text-muted-foreground">None listed</span>
            ) : (
              <span className="font-mono">{nameservers.join(', ')}</span>
            )}
          </Fact>
        )}
        {record && (
          <Fact label="DNSSEC">
            {dsRecords.length === 0
              ? 'No DS record in the root'
              : `Signed: ${dsRecords.length} DS ${dsRecords.length === 1 ? 'record' : 'records'} (key ${dsRecords
                  .map((d) => d.keyTag)
                  .join(', ')})`}
          </Fact>
        )}
        {root.rdapBaseUrl && (
          <Fact label="RDAP service">
            <span className="font-mono">{root.rdapBaseUrl}</span>
          </Fact>
        )}
        {record?.registryUrl && (
          <Fact label="Registry website">
            <a href={record.registryUrl} target="_blank" rel="noopener noreferrer" className="text-primary hover:underline">
              {record.registryUrl}
            </a>
          </Fact>
        )}
      </dl>
      {!record && (
        <p className="text-xs text-muted-foreground">
          IANA&apos;s record of .{root.name} (manager, name servers, DS records) has not been read yet. Records are read
          one TLD a second on the schedule.
        </p>
      )}
      <div className="space-y-0.5">
        <ReferenceSourceLine status={list} className="text-xs text-muted-foreground" />
        {record && (
          <p className="text-xs text-muted-foreground">Source: IANA RDAP record of .{root.name}, read {age(record.fetchedAt)}</p>
        )}
      </div>
    </div>
  );
}
