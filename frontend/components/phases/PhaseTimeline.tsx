'use client';

import { usePhases } from '@/lib/hooks/usePhases';
import { Phase } from '@/lib/types/phase';
import { useState, useEffect } from 'react';
import { useRouter, usePathname } from 'next/navigation';
import { PhaseDetailDrawer } from './PhaseDetailDrawer';
import { PhaseCreateConversation } from './PhaseCreateConversation';
import { GanttTimeline } from './GanttTimeline';
import { Plus } from 'lucide-react';
import { DataRefusal } from '@/components/editorial';
import { rowLink, textAction } from '@/components/editorial/listParts';
import { Skeleton } from '@/components/ui/skeleton';
import { cn } from '@/lib/utils';
import { WorkflowShortcuts } from '@/components/shared/WorkflowShortcuts';

interface PhaseTimelineProps {
  tldName: string;
  initialPhaseName?: string;
}

export function PhaseTimeline({ tldName, initialPhaseName }: PhaseTimelineProps) {
  const router = useRouter();
  const pathname = usePathname();
  const { data: phases, isLoading, error, refetch } = usePhases(tldName);
  const [selectedPhase, setSelectedPhase] = useState<Phase | null>(null);
  const [showCreateWizard, setShowCreateWizard] = useState(false);
  const [hasOpenedInitialPhase, setHasOpenedInitialPhase] = useState(false);

  // Open the phase drawer if initialPhaseName is provided (only once)
  useEffect(() => {
    if (initialPhaseName && phases && phases.length > 0 && !hasOpenedInitialPhase) {
      const phase = phases.find(p => p.name === initialPhaseName);
      if (phase) {
        setSelectedPhase(phase);
        setHasOpenedInitialPhase(true);
      }
    }
  }, [initialPhaseName, phases, hasOpenedInitialPhase]);

  // Handle closing the phase drawer and removing query parameter
  const handleCloseDrawer = () => {
    setSelectedPhase(null);
    // Remove the phase query parameter from the URL
    if (initialPhaseName) {
      router.replace(pathname);
    }
  };

  if (isLoading) {
    return (
      <div className="flex flex-col gap-4" aria-busy="true">
        <Skeleton className="h-5 w-40" />
        <Skeleton className="h-6 w-full" />
        {[0, 1].map((i) => (
          <div key={i} className="flex">
            <div className="w-24 shrink-0" />
            <Skeleton className="h-8 flex-1" />
          </div>
        ))}
      </div>
    );
  }

  if (error) {
    return <DataRefusal what="The phases" reason={error.message} onRetry={() => void refetch()} />;
  }

  const gaPhases = (phases || []).filter(p => p.type === 'GA');
  const launchPhases = (phases || []).filter(p => p.type === 'Launch');
  const hasAnyPhases = (phases || []).length > 0;

  return (
    <>
      {/* Drawn over the backdrop, with no box of its own: the bars are the figure. */}
      <section aria-labelledby="tld-phases-title" className="flex flex-col gap-4">
        <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-2">
          <div className="flex items-baseline gap-3">
            <h2 id="tld-phases-title" className="text-title-md text-foreground">
              Phase timeline
            </h2>
            {hasAnyPhases && (
              <span className="font-mono text-xs tabular-nums text-muted-foreground">
                {phases!.length} phase{phases!.length !== 1 ? 's' : ''}
              </span>
            )}
          </div>
          {hasAnyPhases && (
            <button
              type="button"
              onClick={() => setShowCreateWizard(true)}
              className={cn(textAction, 'gap-1.5 text-sm font-semibold text-primary underline-offset-4 hover:underline')}
            >
              <Plus aria-hidden="true" className="size-4" />
              Add phase
            </button>
          )}
        </div>

        {hasAnyPhases ? (
          <GanttTimeline gaPhases={gaPhases} launchPhases={launchPhases} onPhaseClick={setSelectedPhase} />
        ) : (
          <EmptyPhaseState onAddPhase={() => setShowCreateWizard(true)} />
        )}
      </section>

      {/* Phase Detail Drawer */}
      <PhaseDetailDrawer
        phase={selectedPhase}
        open={!!selectedPhase}
        onClose={handleCloseDrawer}
        tldName={tldName}
        allPhases={phases || []}
      />

      {/* Create Phase Conversation */}
      <PhaseCreateConversation
        tldName={tldName}
        open={showCreateWizard}
        onClose={() => setShowCreateWizard(false)}
        existingPhases={phases || []}
      />
    </>
  );
}

/** What stands where the timeline would be while a TLD has no phase. */
function EmptyPhaseState({ onAddPhase }: { onAddPhase: () => void }) {
  return (
    <div className="flex max-w-prose flex-col gap-4 py-6 text-sm">
      <div className="flex flex-col gap-1">
        <p className="font-semibold text-foreground">No phases yet</p>
        <p className="text-muted-foreground">
          Phases set the pricing, policies and registration rules for this TLD at different points in time.
        </p>
      </div>
      <button type="button" onClick={onAddPhase} className={cn(rowLink, 'inline-flex items-center gap-1.5 self-start font-semibold')}>
        <Plus aria-hidden="true" className="size-4" />
        Create the first phase
      </button>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-border/60 pt-4 text-muted-foreground">
        <span>Bringing in an existing registry? Import its escrow deposit first.</span>
        <WorkflowShortcuts workflowKeys={['escrow-import']} variant="inline" />
      </div>
    </div>
  );
}
