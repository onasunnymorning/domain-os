import { ExternalLink } from 'lucide-react';
import type { ExploreComparisonComplete } from '@/lib/api/explore';
import { dateLabel, formatCount, monthLabel, sourceLink, tldLabel } from '@/lib/explore/format';

export const SOURCES_ID = 'explore-sources';

const microLabel = 'font-sans text-[11px] font-semibold uppercase tracking-wider text-muted-foreground';

/**
 * Where the numbers of a comparison come from: for each selected TLD, the
 * report file the API names, which version of it is published and when it
 * was retrieved, with that TLD's own totals; then how the calculated values
 * were made. "View sources" beside a figure leads here.
 */
export function ComparisonSources({ comparison }: { comparison: ExploreComparisonComplete }) {
  const month = monthLabel(comparison.month);
  return (
    <section
      id={SOURCES_ID}
      aria-labelledby="explore-sources-title"
      tabIndex={-1}
      className="flex scroll-mt-6 flex-col gap-4 focus-visible:outline-none"
    >
      <div className="flex max-w-3xl flex-col gap-1">
        <h2 id="explore-sources-title" className="text-headline-md font-bold text-foreground">
          Sources
        </h2>
        <p className="text-sm leading-relaxed text-muted-foreground">
          Every count on this page is read from the monthly per-registrar report each registry files with ICANN. Shares,
          ranks and totals are calculated from those counts ({comparison.method}).
        </p>
      </div>
      <ul className="grid grid-cols-1 gap-x-12 gap-y-6 lg:grid-cols-2">
        {comparison.coverage.map((c) => {
          const link = sourceLink(c.source?.sourceUrl);
          return (
            <li key={c.tld} className="flex flex-col gap-2 border-t border-border pt-3 text-sm">
              <h3 className="font-mono text-sm font-semibold text-foreground">{tldLabel(c.tld)}</h3>
              {c.source ? (
                <>
                  {link ? (
                    <a
                      href={link.href}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1.5 self-start rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      ICANN monthly registry report, {month}
                      <ExternalLink aria-hidden="true" className="size-3.5" />
                      <span className="sr-only">(opens {link.host})</span>
                    </a>
                  ) : (
                    <span className="text-foreground">ICANN monthly registry report, {month}</span>
                  )}
                  <p className="break-all font-mono text-xs text-muted-foreground">{c.source.sourceUrl}</p>
                  <p className="text-xs text-muted-foreground">
                    Version {c.source.fileVersion}
                    {c.source.fileVersion > 1 ? ' (the report was corrected; this is the version now published)' : ''}
                    {c.source.publishedAt ? ` · published here ${dateLabel(c.source.publishedAt)}` : ''}
                    {` · retrieved ${dateLabel(c.source.retrievedAt)}`}
                  </p>
                </>
              ) : (
                <p className="text-muted-foreground">The API named no source file for this TLD.</p>
              )}
              <dl className="grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-4">
                <Figure term="Reported total" value={c.reportedTotal} />
                <Figure term="Sponsored" value={c.sponsoredDomains} />
                <Figure term="Excluded" value={c.excludedDomains} />
                <Figure term="Registrars" value={c.sponsoringRegistrars} />
              </dl>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function Figure({ term, value }: { term: string; value?: number }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className={microLabel}>{term}</dt>
      <dd className="font-mono tabular-nums text-foreground">{value === undefined ? '—' : formatCount(value)}</dd>
    </div>
  );
}
