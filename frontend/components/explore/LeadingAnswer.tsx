import type { ExploreComparisonComplete } from '@/lib/api/explore';
import { formatCount, listLabel, monthLabel, tldLabel } from '@/lib/explore/format';

/**
 * The answer in one sentence, with its month said first: which registrar
 * sponsors the most domains across the selection, out of how many. It is the
 * first row of the API's ranking and the API's own totals, written out; it
 * is also the text equivalent of the share bars in the table beneath it.
 */
export function LeadingAnswer({ comparison }: { comparison: ExploreComparisonComplete }) {
  const leader = comparison.rows[0];
  const names = listLabel(comparison.selection.map((tld) => tldLabel(tld)));
  const where = comparison.selection.length === 1 ? `In ${names}` : `Across ${names}`;
  const month = monthLabel(comparison.month);

  if (!leader) {
    return (
      <p className="max-w-2xl text-base leading-relaxed text-foreground">
        <span className="font-semibold">{month}.</span> {where}, no registrar sponsored a domain.
      </p>
    );
  }

  return (
    <p className="max-w-2xl text-base leading-relaxed text-foreground">
      <span className="font-semibold">{month}.</span> {where}, <span className="font-semibold">{leader.name}</span>{' '}
      sponsored {formatCount(leader.combined)} of {formatCount(comparison.totals.sponsoredDomains)} domains
      {leader.share.available && leader.share.percent ? ` (${leader.share.percent})` : ''}. It ranks first.
    </p>
  );
}
