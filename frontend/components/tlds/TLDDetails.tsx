import type { ReactNode } from 'react';
import Link from 'next/link';
import { format } from 'date-fns';
import { DotText, rowLink } from '@/components/editorial/listParts';
import type { TLD } from '@/lib/api/tlds';

const TYPE_LABEL: Record<string, string> = {
  generic: 'Generic TLD (gTLD)',
  'country-code': 'Country-code TLD (ccTLD)',
  'second-level': 'Second-level domain (SLD)',
};

/** The small uppercase label over a value, as over a table's column. */
const factLabel = 'text-[11px] font-semibold uppercase tracking-wider text-muted-foreground';

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <dt className={factLabel}>{label}</dt>
      <dd className="text-sm text-foreground">{children}</dd>
    </div>
  );
}

function OnOff({ on }: { on: boolean }) {
  return <DotText tone={on ? 'ok' : 'muted'}>{on ? 'Enabled' : 'Disabled'}</DotText>;
}

/**
 * The registry's own record of a TLD, as labelled values over the backdrop:
 * what kind it is, who operates it, what is switched on and when it changed.
 */
export function TLDDetails({ tld, operatorName }: { tld: TLD; operatorName?: string }) {
  return (
    <section aria-labelledby="tld-details-title" className="flex flex-col gap-5">
      <h2 id="tld-details-title" className="text-title-md text-foreground">
        Details
      </h2>
      <dl className="grid grid-cols-2 gap-x-10 gap-y-6 lg:grid-cols-3">
        <Fact label="Type">{TYPE_LABEL[tld.Type] ?? tld.Type}</Fact>
        <Fact label="Registry operator">
          {tld.RyID ? (
            <span className="flex flex-col gap-0.5">
              {operatorName && <span>{operatorName}</span>}
              <Link href={`/registry-operators/${encodeURIComponent(tld.RyID)}`} className={`${rowLink} self-start font-mono text-mono-md`}>
                {tld.RyID}
              </Link>
            </span>
          ) : (
            <span className="text-muted-foreground">None</span>
          )}
        </Fact>
        <Fact label="DNS">
          <OnOff on={Boolean(tld.EnableDNS)} />
        </Fact>
        <Fact label="Escrow import">
          <OnOff on={Boolean(tld.AllowEscrowImport)} />
        </Fact>
        <Fact label="Created">
          <time dateTime={tld.CreatedAt}>{format(new Date(tld.CreatedAt), 'PPpp')}</time>
        </Fact>
        <Fact label="Updated">
          <time dateTime={tld.UpdatedAt}>{format(new Date(tld.UpdatedAt), 'PPpp')}</time>
        </Fact>
      </dl>
    </section>
  );
}
