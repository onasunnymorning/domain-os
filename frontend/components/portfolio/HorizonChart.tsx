'use client';

import { useId } from 'react';
import { Area, AreaChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import type { AnalyticsBucket, MovementBucket } from '@/lib/api/analytics';
import { formatCount, formatSigned } from '@/lib/portfolio/format';

interface HorizonChartProps {
  series: MovementBucket[];
  bucket: AnalyticsBucket;
  /** What the line is, for assistive technology. */
  label: string;
}

const dayFormat = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });
const monthFormat = new Intl.DateTimeFormat('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' });

function bucketLabel(start: string, bucket: AnalyticsBucket): string {
  return (bucket === 'month' ? monthFormat : dayFormat).format(new Date(start));
}

/**
 * Domains under management over the period: one line in the primary colour
 * with a soft fill beneath, no box and no grid. The axis is reduced to its
 * first and last date; the exact figures are in the tooltip.
 *
 * The scale does not start at zero. A portfolio of a million domains that
 * moves by a thousand would draw as a flat line; what the chart is for is the
 * shape of the movement, and the figure above it carries the magnitude.
 */
export function HorizonChart({ series, bucket, label }: HorizonChartProps) {
  const gradientId = useId();
  if (series.length < 2) return null;

  const data = series.map((b) => ({
    start: b.start,
    dum: b.domains_under_management,
    net: b.net_adds,
  }));
  const first = data[0].start;
  const last = data[data.length - 1].start;

  return (
    <div role="img" aria-label={label} className="h-28 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 6, right: 2, bottom: 0, left: 2 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.22} />
              <stop offset="100%" stopColor="var(--primary)" stopOpacity={0} />
            </linearGradient>
          </defs>
          <XAxis
            dataKey="start"
            ticks={[first, last]}
            tickFormatter={(v: string) => bucketLabel(v, bucket)}
            interval="preserveStartEnd"
            axisLine={false}
            tickLine={false}
            tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
            height={18}
          />
          <YAxis hide domain={['dataMin', 'dataMax']} />
          <Tooltip
            cursor={{ stroke: 'var(--outline)', strokeWidth: 1 }}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const point = payload[0].payload as (typeof data)[number];
              return (
                <div className="rounded-md border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
                  <p className="text-muted-foreground">{bucketLabel(point.start, bucket)}</p>
                  <p className="font-mono tabular-nums">{formatCount(point.dum)} domains</p>
                  <p className="font-mono tabular-nums text-muted-foreground">
                    {formatSigned(point.net)} net
                  </p>
                </div>
              );
            }}
          />
          <Area
            type="monotone"
            dataKey="dum"
            stroke="var(--primary)"
            strokeWidth={2}
            fill={`url(#${gradientId})`}
            dot={false}
            activeDot={{ r: 4, fill: 'var(--primary)', stroke: 'var(--background)', strokeWidth: 2 }}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}
