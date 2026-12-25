'use client';

import Link from 'next/link';
import { useActivePhases } from '@/lib/hooks/usePhases';
import { Skeleton } from '@/components/ui/skeleton';
import { dash, rowLink } from '@/components/editorial/listParts';

interface TLDActivePhasesProps {
  tldName: string;
}

/**
 * The phases a TLD is in now, as links to each on the TLD's page. A launch
 * phase says so beside its name.
 */
export function TLDActivePhases({ tldName }: TLDActivePhasesProps) {
  const { data: activePhases, isLoading } = useActivePhases(tldName);

  if (isLoading) return <Skeleton className="h-4 w-16" />;
  if (!activePhases || activePhases.length === 0) return dash;

  return (
    <span className="flex flex-wrap gap-x-4 gap-y-1">
      {activePhases.map((phase) => (
        <span key={phase.name} className="inline-flex items-baseline gap-1.5 whitespace-nowrap">
          <Link
            href={`/tlds/${tldName}?phase=${encodeURIComponent(phase.name)}`}
            onClick={(e) => e.stopPropagation()}
            className={rowLink}
          >
            {phase.name}
          </Link>
          {phase.type === 'Launch' && <span className="text-xs text-warning">launch</span>}
        </span>
      ))}
    </span>
  );
}
