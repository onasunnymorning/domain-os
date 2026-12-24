'use client';

import Link from 'next/link';
import { ChevronRight, Clock, ExternalLink, FileText, Play } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import type { WorkflowMeta } from '@/lib/api/workflows';
import { highlightParts, scheduleLabel, workflowArea } from '@/lib/workflows/catalog';
import { getTemporalUiUrl, getTemporalNamespace } from '@/lib/env';

interface WorkflowRowProps {
  workflow: WorkflowMeta;
  /** Search words to mark in the name and description. */
  terms: string[];
  expanded: boolean;
  onToggle: (key: string) => void;
  onLaunch: (workflow: WorkflowMeta) => void;
}

function Highlighted({ text, terms }: { text: string; terms: string[] }) {
  return (
    <>
      {highlightParts(text, terms).map((part, i) =>
        part.match ? (
          <mark key={i} className="rounded-sm bg-primary/20 text-inherit">
            {part.text}
          </mark>
        ) : (
          <span key={i}>{part.text}</span>
        )
      )}
    </>
  );
}

export function WorkflowRow({ workflow, terms, expanded, onToggle, onLaunch }: WorkflowRowProps) {
  const schedule =
    workflow.scheduled && workflow.scheduleInfo ? scheduleLabel(workflow.scheduleInfo) : null;
  const temporalUiUrl = getTemporalUiUrl();
  const scheduleUrl =
    temporalUiUrl && workflow.scheduleId
      ? `${temporalUiUrl}/namespaces/${getTemporalNamespace()}/schedules/${workflow.scheduleId}`
      : '';
  const detailId = `workflow-detail-${workflow.key}`;
  const action = workflow.scheduled ? 'Run now' : 'Launch';

  return (
    <li
      id={`workflow-${workflow.key}`}
      data-testid="workflow-row"
      className="scroll-mt-24 border-t first:border-t-0"
    >
      <div className={cn('flex items-center gap-3 px-4 py-3', !expanded && 'hover:bg-muted/40')}>
        <button
          type="button"
          onClick={() => onToggle(workflow.key)}
          aria-expanded={expanded}
          aria-controls={detailId}
          className="flex min-w-0 flex-1 items-center gap-3 rounded-sm text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
        >
          <ChevronRight
            aria-hidden="true"
            className={cn(
              'size-4 shrink-0 text-muted-foreground transition-transform',
              expanded && 'rotate-90'
            )}
          />
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-medium">
              <Highlighted text={workflow.name} terms={terms} />
            </span>
            <span className="block truncate text-xs text-muted-foreground">
              <Highlighted text={workflow.description} terms={terms} />
            </span>
          </span>
          {schedule && (
            <span className="hidden w-40 shrink-0 items-center gap-1.5 text-xs text-muted-foreground md:flex">
              <Clock aria-hidden="true" className="size-3 shrink-0" />
              <span className="truncate">{schedule.label}</span>
            </span>
          )}
          <span className="hidden w-24 shrink-0 justify-end sm:flex">
            <Badge variant="outline" className="font-normal">
              {workflowArea(workflow)}
            </Badge>
          </span>
        </button>
        <Button
          size="sm"
          variant={workflow.scheduled ? 'outline' : 'default'}
          onClick={() => onLaunch(workflow)}
          aria-label={`${action}: ${workflow.name}`}
          className="w-24 shrink-0 gap-1.5"
        >
          <Play aria-hidden="true" className="size-3" />
          {action}
        </Button>
      </div>

      {expanded && (
        <div id={detailId} className="space-y-3 px-4 pb-4 pl-11 text-sm">
          <p className="max-w-3xl text-muted-foreground">{workflow.description}</p>

          <dl className="grid gap-x-6 gap-y-2 text-xs sm:grid-cols-[auto_1fr]">
            {schedule && (
              <>
                <dt className="text-muted-foreground">Schedule</dt>
                <dd>
                  {schedule.label}
                  {schedule.setting && (
                    <span className="text-muted-foreground">
                      {schedule.isDefault ? ' by default, set by ' : ', set by '}
                      <code className="font-mono">{schedule.setting}</code>
                    </span>
                  )}
                  {workflow.scheduleId && (
                    <>
                      <span className="text-muted-foreground"> · </span>
                      {scheduleUrl ? (
                        <a
                          href={scheduleUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex items-center gap-1 font-mono underline-offset-2 hover:underline"
                        >
                          {workflow.scheduleId}
                          <ExternalLink aria-hidden="true" className="size-3" />
                          <span className="sr-only">(opens the schedule in Temporal)</span>
                        </a>
                      ) : (
                        <span className="font-mono">{workflow.scheduleId}</span>
                      )}
                    </>
                  )}
                </dd>
              </>
            )}
            <dt className="text-muted-foreground">Task queue</dt>
            <dd className="font-mono">{workflow.queue}</dd>
            {workflow.hasSignal && (
              <>
                <dt className="text-muted-foreground">Approval</dt>
                <dd>Pauses part-way and waits for your confirmation</dd>
              </>
            )}
            {workflow.steps.length > 0 && (
              <>
                <dt className="text-muted-foreground">Steps</dt>
                <dd>
                  <ol className="list-decimal space-y-0.5 pl-4 marker:text-muted-foreground">
                    {workflow.steps.map((step, i) => (
                      <li key={`${step.key}-${i}`}>{step.label}</li>
                    ))}
                  </ol>
                </dd>
              </>
            )}
            <dt className="text-muted-foreground">Tags</dt>
            <dd className="flex flex-wrap gap-1.5">
              {workflow.tags.map((tag) => (
                <Badge key={tag} variant="outline" className="px-1.5 py-0 text-[11px] font-normal">
                  {tag}
                </Badge>
              ))}
            </dd>
          </dl>

          {workflow.docMarkdown && (
            <Button size="sm" variant="outline" asChild className="gap-1.5">
              <Link href={`/docs/${workflow.key}`}>
                <FileText aria-hidden="true" className="size-3" />
                Read the docs
              </Link>
            </Button>
          )}
        </div>
      )}
    </li>
  );
}
