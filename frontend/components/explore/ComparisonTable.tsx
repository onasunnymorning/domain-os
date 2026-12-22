'use client';

import { useState } from 'react';
import { ExternalLink } from 'lucide-react';
import type { ExploreComparisonComplete, ExploreComparisonRow } from '@/lib/api/explore';
import { formatCount, monthLabel, sourceLink, tldLabel } from '@/lib/explore/format';
import { cn } from '@/lib/utils';

/** Rows shown before the visitor asks for all of them. */
const FIRST_ROWS = 25;

const th =
  'px-2 pb-2 text-left align-bottom sm:px-3 font-sans text-[11px] font-semibold uppercase tracking-wider text-muted-foreground first:pl-0 last:pr-0';
const td = 'px-2 py-3 align-baseline first:pl-0 last:pr-0 sm:px-3';
const figure = 'text-right font-mono tabular-nums';

/**
 * The ranked registrars of a comparison, as the API ranked them: rank,
 * registrar, combined count and share first, then the count in each selected
 * TLD so that one large TLD cannot hide the others, then how many of the
 * selected TLDs the registrar is in.
 *
 * A real table, in a region that takes focus so it can be scrolled sideways
 * from the keyboard on a narrow screen. The bar beside a share only repeats
 * the percentage written next to it.
 */
export function ComparisonTable({ comparison }: { comparison: ExploreComparisonComplete }) {
  const [all, setAll] = useState(false);
  const rows = all ? comparison.rows : comparison.rows.slice(0, FIRST_ROWS);
  const month = monthLabel(comparison.month);
  const sources = new Map(comparison.coverage.map((c) => [c.tld, sourceLink(c.source?.sourceUrl)]));

  return (
    <div className="flex flex-col gap-3">
      <div
        role="region"
        aria-labelledby="explore-ranking-caption"
        tabIndex={0}
        className="w-full overflow-x-auto rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <table className="w-full border-collapse text-sm">
          <caption id="explore-ranking-caption" className="sr-only">
            Registrars ranked by sponsored domains, {month}
          </caption>
          <thead>
            <tr className="border-b border-border">
              <th scope="col" className={cn(th, "w-8 before:content-['#'] sm:before:content-none")}>
                <span className="max-sm:sr-only">Rank</span>
              </th>
              <th scope="col" className={th}>
                Registrar
              </th>
              <th scope="col" className={cn(th, 'text-right')}>
                Combined
              </th>
              <th scope="col" className={cn(th, 'text-right')}>
                Share
              </th>
              {comparison.selection.map((tld) => {
                const source = sources.get(tld);
                return (
                  <th key={tld} scope="col" className={cn(th, 'text-right normal-case')}>
                    <span className="inline-flex items-center justify-end gap-1.5">
                      <span className="font-mono text-xs tracking-normal">{tldLabel(tld)}</span>
                      {source && (
                        <a
                          href={source.href}
                          target="_blank"
                          rel="noopener noreferrer"
                          aria-label={`Source report for ${tldLabel(tld)}, ${month} (opens ${source.host})`}
                          className="rounded-sm text-muted-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                          <ExternalLink aria-hidden="true" className="size-3" />
                        </a>
                      )}
                    </span>
                  </th>
                );
              })}
              <th scope="col" className={cn(th, 'text-right')}>
                In TLDs
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <RankedRow key={row.ianaId} row={row} selection={comparison.selection} />
            ))}
          </tbody>
        </table>
      </div>

      {comparison.rows.length === 0 && (
        <p role="status" className="py-8 text-center text-sm text-muted-foreground">
          No registrar sponsored a domain in the selected TLDs in {month}.
        </p>
      )}

      {comparison.rows.length > FIRST_ROWS && (
        <button
          type="button"
          onClick={() => setAll((v) => !v)}
          aria-expanded={all}
          className="self-start rounded-sm text-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {all ? `Show the first ${FIRST_ROWS} only` : `Show all ${formatCount(comparison.rows.length)} registrars`}
        </button>
      )}

      <p className="max-w-3xl text-xs leading-relaxed text-muted-foreground">
        Registrars are ranked by sponsored domains, then by IANA ID. A dash means the registrar is not listed in that
        TLD&apos;s report; a 0 is a count the registry reported. Names are from IANA&apos;s registrar list, with the
        report&apos;s spelling beneath where it differs.
      </p>
    </div>
  );
}

function RankedRow({ row, selection }: { row: ExploreComparisonRow; selection: string[] }) {
  return (
    <tr className="border-b border-border/60">
      <td className={cn(td, 'font-mono tabular-nums text-muted-foreground')}>{row.rank}</td>
      <th scope="row" className={cn(td, 'min-w-32 text-left font-normal sm:min-w-48')}>
        <span className="flex flex-col gap-0.5">
          <span className="font-medium text-foreground">{row.name}</span>
          <span className="text-xs text-muted-foreground">
            <span className="font-mono">IANA {row.ianaId}</span>
            {row.nameBasis === 'reported'
              ? ' · name as the report writes it'
              : row.reportedName && row.reportedName !== row.name
                ? ` · reported as ${row.reportedName}`
                : ''}
          </span>
        </span>
      </th>
      <td className={cn(td, figure, 'font-semibold text-foreground')}>{formatCount(row.combined)}</td>
      <td className={cn(td, figure)}>
        {row.share.available && row.share.percent ? (
          <span className="inline-flex items-center justify-end gap-2">
            {/* Decoration: the same share as the text, drawn against 100%. */}
            {row.share.basisPoints !== undefined && (
              <span aria-hidden="true" className="hidden h-1.5 w-16 overflow-hidden rounded-full bg-border/50 sm:block">
                <span className="block h-full rounded-full bg-primary" style={{ width: `${row.share.basisPoints / 100}%` }} />
              </span>
            )}
            <span className="min-w-[6ch]">{row.share.percent}</span>
          </span>
        ) : (
          <span className="font-sans text-muted-foreground">Unavailable</span>
        )}
      </td>
      {selection.map((tld) => {
        const cell = row.perTld[tld];
        return (
          <td key={tld} className={cn(td, figure)}>
            {cell?.reported ? (
              formatCount(cell.domains)
            ) : (
              <>
                <span aria-hidden="true" className="text-muted-foreground">
                  —
                </span>
                <span className="sr-only">not listed in this report</span>
              </>
            )}
          </td>
        );
      })}
      <td className={cn(td, figure, 'text-muted-foreground')}>
        <span aria-hidden="true">{row.peerCoverage.label}</span>
        <span className="sr-only">
          {row.peerCoverage.covered} of {row.peerCoverage.selected}
        </span>
      </td>
    </tr>
  );
}
