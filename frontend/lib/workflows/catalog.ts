/**
 * How the Workflow Launchpad sorts, filters and words the workflow registry.
 * Pure functions over WorkflowMeta, so the page only renders what they return.
 */

import type { WorkflowMeta } from '@/lib/api/workflows';

export type WorkflowKind = 'all' | 'on-demand' | 'scheduled';

export interface WorkflowFilter {
  query: string;
  kind: WorkflowKind;
  /** An area from workflowArea, or null for every area. */
  area: string | null;
}

/**
 * Tags that name what a workflow is about. The first one a workflow carries,
 * in this order, is its area. The rest of the registry's tags say how a
 * workflow is built or what it does ("GO", "sync", "cleanup") and would only
 * split the list into groups of one.
 */
const AREA_TAGS = ['escrow', 'reference', 'launch', 'events', 'spec5', 'dns'];

/** The subject a workflow belongs to: a known tag, else its category. */
export function workflowArea(wf: WorkflowMeta): string {
  return AREA_TAGS.find((tag) => wf.tags.includes(tag)) ?? wf.category;
}

/** Every area in the registry with how many workflows it has, by name. */
export function workflowAreas(workflows: WorkflowMeta[]): { area: string; count: number }[] {
  const counts = new Map<string, number>();
  for (const wf of workflows) {
    const area = workflowArea(wf);
    counts.set(area, (counts.get(area) ?? 0) + 1);
  }
  return [...counts.entries()]
    .map(([area, count]) => ({ area, count }))
    .sort((a, b) => a.area.localeCompare(b.area));
}

/** The words of a search, lowercased. Every one of them has to match. */
export function searchTerms(query: string): string[] {
  return query.toLowerCase().split(/\s+/).filter(Boolean);
}

function searchText(wf: WorkflowMeta): string {
  return [wf.name, wf.description, wf.key, wf.scheduleId ?? '', workflowArea(wf), ...wf.tags]
    .join(' ')
    .toLowerCase();
}

/** The workflows a filter keeps. Search, kind and area all have to hold. */
export function filterWorkflows(workflows: WorkflowMeta[], filter: WorkflowFilter): WorkflowMeta[] {
  const terms = searchTerms(filter.query);
  return workflows.filter((wf) => {
    if (filter.kind === 'scheduled' && !wf.scheduled) return false;
    if (filter.kind === 'on-demand' && wf.scheduled) return false;
    if (filter.area !== null && workflowArea(wf) !== filter.area) return false;
    if (terms.length === 0) return true;
    const text = searchText(wf);
    return terms.every((term) => text.includes(term));
  });
}

export interface WorkflowGroup {
  kind: Exclude<WorkflowKind, 'all'>;
  workflows: WorkflowMeta[];
}

/** On-demand workflows first, then scheduled ones, each by name. Empty groups are left out. */
export function groupWorkflows(workflows: WorkflowMeta[]): WorkflowGroup[] {
  const byName = (a: WorkflowMeta, b: WorkflowMeta) => a.name.localeCompare(b.name);
  const groups: WorkflowGroup[] = [
    { kind: 'on-demand', workflows: workflows.filter((wf) => !wf.scheduled).sort(byName) },
    { kind: 'scheduled', workflows: workflows.filter((wf) => wf.scheduled).sort(byName) },
  ];
  return groups.filter((group) => group.workflows.length > 0);
}

export interface ScheduleLabel {
  /** What an operator reads in the list, e.g. "Every 6 hours". */
  label: string;
  /** The environment variable that sets the interval, when the registry names one. */
  setting?: string;
  /** True when the interval shown is only the default for that setting. */
  isDefault: boolean;
}

/**
 * The registry words a schedule for whoever deploys it: "Every
 * TMCH_REFRESH_INTERVAL (default 6h)" or "Every 2 minutes
 * (ESCROW_INTAKE_SWEEP_INTERVAL)". This takes the setting's name out of the
 * interval, so the list shows an interval and the detail shows the setting.
 */
/** "6h" reads as "6 hours" and "168h" as "7 days"; anything else is left as written. */
function spellInterval(interval: string): string {
  const hours = interval.match(/^(\d+)h$/);
  if (!hours) return interval;
  const n = Number(hours[1]);
  if (n > 24 && n % 24 === 0) return `${n / 24} days`;
  return n === 1 ? 'hour' : `${n} hours`;
}

export function scheduleLabel(info: string): ScheduleLabel {
  const text = info.trim();

  const settingFirst = text.match(/^Every ([A-Z][A-Z0-9_]+) \(default ([^)]+)\)$/);
  if (settingFirst) {
    return {
      label: `Every ${spellInterval(settingFirst[2])}`,
      setting: settingFirst[1],
      isDefault: true,
    };
  }

  const settingLast = text.match(/^(.+?) \(([A-Z][A-Z0-9_]+)\)$/);
  if (settingLast) {
    return { label: settingLast[1], setting: settingLast[2], isDefault: true };
  }

  return { label: text, isDefault: false };
}

export interface TextPart {
  text: string;
  match: boolean;
}

/** Splits text where a search term occurs, so the matches can be marked. */
export function highlightParts(text: string, terms: string[]): TextPart[] {
  if (terms.length === 0 || text === '') return [{ text, match: false }];

  const lower = text.toLowerCase();
  const marked = new Array<boolean>(text.length).fill(false);
  for (const term of terms) {
    let from = lower.indexOf(term);
    while (from !== -1) {
      marked.fill(true, from, from + term.length);
      from = lower.indexOf(term, from + term.length);
    }
  }

  const parts: TextPart[] = [];
  let start = 0;
  for (let i = 1; i <= text.length; i++) {
    if (i === text.length || marked[i] !== marked[start]) {
      parts.push({ text: text.slice(start, i), match: marked[start] });
      start = i;
    }
  }
  return parts;
}
