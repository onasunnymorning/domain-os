'use client';

import { useEffect, useMemo, useRef, useState, Suspense } from 'react';
import { useSearchParams } from 'next/navigation';
import { useQuery } from '@tanstack/react-query';
import { Loader2, Zap } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/DashboardLayout';
import { Button } from '@/components/ui/button';
import { WorkflowFilters } from '@/components/workflows/WorkflowFilters';
import { WorkflowRow } from '@/components/workflows/WorkflowRow';
import { WorkflowLaunchForm } from '@/components/workflows/WorkflowLaunchForm';
import { SerialDriftDialog } from '@/components/workflows/SerialDriftDialog';
import { useWorkflowStore } from '@/lib/stores/useWorkflowStore';
import { getWorkflowRegistry, type WorkflowMeta } from '@/lib/api/workflows';
import {
  filterWorkflows,
  groupWorkflows,
  searchTerms,
  workflowAreas,
  type WorkflowFilter,
} from '@/lib/workflows/catalog';
import type { WorkflowRun } from '@/lib/stores/useWorkflowStore';

const NO_FILTER: WorkflowFilter = { query: '', kind: 'all', area: null };

const GROUP_HEADINGS = {
  'on-demand': 'On demand',
  scheduled: 'Scheduled',
} as const;

const GROUP_HINTS = {
  'on-demand': 'You start these.',
  scheduled: 'These run themselves. Run one now if you can\'t wait for the next run.',
} as const;

export default function WorkflowsPage() {
  return (
    <Suspense
      fallback={
        <DashboardLayout>
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        </DashboardLayout>
      }
    >
      <WorkflowsPageContent />
    </Suspense>
  );
}

const REGISTRY_REPORTS_WORKFLOW = 'refresh-registry-reports';

function WorkflowsPageContent() {
  const searchParams = useSearchParams();
  const highlightKey = searchParams.get('highlight');
  // A link from the stored reports page opens the refresh-registry-reports
  // form, as a backfill for the TLDs it names. Only that form opens this way,
  // and opening it launches nothing.
  const linkedLaunch = searchParams.get('launch') === REGISTRY_REPORTS_WORKFLOW;
  const linkedTLDs = searchParams.get('tlds') ?? '';
  const [linkHandled, setLinkHandled] = useState(false);
  const [linkedParams, setLinkedParams] = useState<Record<string, string> | undefined>(undefined);

  const [filter, setFilter] = useState<WorkflowFilter>(NO_FILTER);
  const [expandedKey, setExpandedKey] = useState<string | null>(highlightKey);
  const [launchTarget, setLaunchTarget] = useState<WorkflowMeta | null>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  const addRun = useWorkflowStore((s) => s.addRun);
  const setModalOpen = useWorkflowStore((s) => s.setModalOpen);

  const { data: registry, isLoading } = useQuery({
    queryKey: ['workflow-registry'],
    queryFn: getWorkflowRegistry,
    staleTime: 5 * 60 * 1000, // 5 minutes — registry rarely changes
  });

  const workflows = useMemo(() => registry?.items ?? [], [registry]);
  const areas = useMemo(() => workflowAreas(workflows), [workflows]);
  const groups = useMemo(
    () => groupWorkflows(filterWorkflows(workflows, filter)),
    [workflows, filter]
  );
  const terms = useMemo(() => searchTerms(filter.query), [filter.query]);
  const shown = groups.reduce((n, group) => n + group.workflows.length, 0);
  const isFiltered = filter.query.trim() !== '' || filter.kind !== 'all' || filter.area !== null;

  const linkedWorkflow = linkedLaunch && !linkHandled ? workflows.find((wf) => wf.key === REGISTRY_REPORTS_WORKFLOW) : undefined;
  if (linkedWorkflow) {
    setLinkHandled(true);
    setLinkedParams(linkedTLDs ? { mode: 'backfill', tldsText: linkedTLDs } : undefined);
    setLaunchTarget(linkedWorkflow);
  }
  const closeLaunch = () => {
    setLinkedParams(undefined);
    setLaunchTarget(null);
  };

  // A link from global search names one workflow: open it and bring it into view.
  const loaded = workflows.length > 0;
  useEffect(() => {
    if (!highlightKey || !loaded) return;
    setFilter(NO_FILTER);
    setExpandedKey(highlightKey);
    const frame = requestAnimationFrame(() => {
      document
        .getElementById(`workflow-${highlightKey}`)
        ?.scrollIntoView({ block: 'center', behavior: 'smooth' });
    });
    return () => cancelAnimationFrame(frame);
  }, [highlightKey, loaded]);

  // "/" moves to the search box, unless the user is already typing somewhere.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      if (target?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"]')) {
        return;
      }
      e.preventDefault();
      searchRef.current?.focus();
      searchRef.current?.select();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const handleLaunched = (run: WorkflowRun) => {
    addRun(run);
    setModalOpen(true);
  };

  const launchFirst = () => {
    const first = groups[0]?.workflows[0];
    if (first && filter.query.trim() !== '') setLaunchTarget(first);
  };

  return (
    <DashboardLayout>
      <div className="space-y-6">
        {/* Header */}
        <div>
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10">
              <Zap className="h-5 w-5 text-primary" />
            </div>
            <div>
              <h1 className="text-2xl font-bold tracking-tight">Workflow Launchpad</h1>
              <p className="text-sm text-muted-foreground">
                Find a workflow, read what it does, and start it
              </p>
            </div>
          </div>
        </div>

        {/* Loading State */}
        {isLoading && (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        )}

        {!isLoading && workflows.length > 0 && (
          <>
            <WorkflowFilters
              ref={searchRef}
              filter={filter}
              onChange={setFilter}
              areas={areas}
              onSubmit={launchFirst}
            />

            <p className="text-xs text-muted-foreground" role="status">
              {isFiltered
                ? `${shown} of ${workflows.length} workflows`
                : `${workflows.length} workflows`}
              {filter.query.trim() !== '' && shown > 0 && ' · Enter opens the first one to launch'}
            </p>

            {groups.map((group) => (
              <section key={group.kind} aria-labelledby={`workflows-${group.kind}`}>
                <div className="mb-2 flex items-baseline gap-2">
                  <h2 id={`workflows-${group.kind}`} className="text-sm font-semibold">
                    {GROUP_HEADINGS[group.kind]}
                    <span className="ml-1.5 font-normal tabular-nums text-muted-foreground">
                      {group.workflows.length}
                    </span>
                  </h2>
                  <p className="text-xs text-muted-foreground">{GROUP_HINTS[group.kind]}</p>
                </div>
                <ul className="overflow-hidden rounded-lg border bg-card">
                  {group.workflows.map((wf) => (
                    <WorkflowRow
                      key={wf.key}
                      workflow={wf}
                      terms={terms}
                      expanded={expandedKey === wf.key}
                      onToggle={(key) => setExpandedKey((open) => (open === key ? null : key))}
                      onLaunch={setLaunchTarget}
                    />
                  ))}
                </ul>
              </section>
            ))}

            {/* Nothing matches the search or filters */}
            {shown === 0 && (
              <div className="rounded-lg border border-dashed p-8 text-center">
                <p className="text-sm text-muted-foreground">
                  No workflow matches your search and filters.
                </p>
                <Button
                  variant="outline"
                  size="sm"
                  className="mt-3"
                  onClick={() => setFilter(NO_FILTER)}
                >
                  Clear search and filters
                </Button>
              </div>
            )}
          </>
        )}

        {/* Empty state (no workflows at all) */}
        {!isLoading && workflows.length === 0 && (
          <div className="rounded-lg border border-dashed p-12 text-center">
            <Zap className="mx-auto h-8 w-8 text-muted-foreground/50" />
            <p className="mt-2 text-sm text-muted-foreground">
              No workflows found. Check that the backend is running.
            </p>
          </div>
        )}
      </div>

      {/* Launch Form Dialog — routes serial-drift to dedicated dialog */}
      <WorkflowLaunchForm
        workflow={launchTarget?.key === 'serial-drift' ? null : launchTarget}
        onClose={closeLaunch}
        onLaunched={handleLaunched}
        initialParams={launchTarget?.key === REGISTRY_REPORTS_WORKFLOW ? linkedParams : undefined}
      />
      <SerialDriftDialog
        workflow={launchTarget?.key === 'serial-drift' ? launchTarget : null}
        onClose={() => setLaunchTarget(null)}
        onLaunched={handleLaunched}
      />
    </DashboardLayout>
  );
}
