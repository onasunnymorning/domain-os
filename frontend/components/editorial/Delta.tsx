import { cn } from '@/lib/utils';
import { formatSigned, formatSignedPercent } from '@/lib/portfolio/format';

export type Tone = 'good' | 'bad' | 'neutral';

const toneClass: Record<Tone, string> = {
  good: 'text-success',
  bad: 'text-destructive',
  neutral: 'text-muted-foreground',
};

/**
 * Which way a change reads. More is good by default; pass `moreIs="bad"` for
 * a figure where growth is the problem, such as deletions.
 */
export function toneOf(value: number, moreIs: 'good' | 'bad' = 'good'): Tone {
  if (value === 0) return 'neutral';
  return value > 0 === (moreIs === 'good') ? 'good' : 'bad';
}

interface DeltaProps {
  /** The change as a count (+120). */
  value?: number;
  /** The change as a fraction of the baseline (0.021 for +2.1%). */
  fraction?: number | null;
  moreIs?: 'good' | 'bad';
  className?: string;
}

/**
 * A change, in sage when it is good and terracotta when it is not. Shows the
 * count, the percentage, or both as "+120 (+2.1%)". Renders nothing when
 * there is neither.
 */
export function Delta({ value, fraction, moreIs = 'good', className }: DeltaProps) {
  const hasFraction = fraction !== null && fraction !== undefined;
  if (value === undefined && !hasFraction) return null;

  const sign = value ?? fraction ?? 0;
  const text =
    value !== undefined && hasFraction
      ? `${formatSigned(value)} (${formatSignedPercent(fraction)})`
      : value !== undefined
        ? formatSigned(value)
        : formatSignedPercent(fraction!);

  return (
    <span className={cn('font-mono tabular-nums', toneClass[toneOf(sign, moreIs)], className)}>
      {text}
    </span>
  );
}
