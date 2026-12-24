import { describe, it, expect } from 'vitest';
import type { WorkflowMeta } from '@/lib/api/workflows';
import {
  filterWorkflows,
  groupWorkflows,
  highlightParts,
  scheduleLabel,
  searchTerms,
  workflowArea,
  workflowAreas,
  type WorkflowFilter,
} from '../catalog';

function wf(over: Partial<WorkflowMeta> & { key: string }): WorkflowMeta {
  return {
    name: over.key,
    description: '',
    queue: 'scheduled',
    category: 'data',
    tags: [],
    hasSignal: false,
    scheduled: false,
    steps: [],
    ...over,
  };
}

const registry: WorkflowMeta[] = [
  wf({ key: 'escrow-import', name: 'TLD Import', description: 'Ingest escrow deposit data', tags: ['data', 'GO'] }),
  wf({ key: 'escrow-validation', name: 'Escrow Validation (EVE)', tags: ['data', 'escrow', 'eve', 'GO'] }),
  wf({ key: 'update-fx', name: 'Update FX Rates', description: 'Fetches exchange rates', tags: ['data', 'GO'], scheduled: true, scheduleId: 'update-fx' }),
  wf({ key: 'refresh-tmch', name: 'Refresh TMCH Data', tags: ['data', 'launch', 'tmch'], scheduled: true }),
  wf({ key: 'expiry-loop', name: 'Expire Domains', category: 'lifecycle', tags: ['lifecycle', 'GO'], scheduled: true }),
];

const all: WorkflowFilter = { query: '', kind: 'all', area: null };
const keys = (list: WorkflowMeta[]) => list.map((w) => w.key);

describe('workflowArea', () => {
  it('is the first subject tag a workflow carries', () => {
    expect(workflowArea(registry[1])).toBe('escrow');
    expect(workflowArea(registry[3])).toBe('launch');
  });

  it('falls back to the category when no tag names a subject', () => {
    expect(workflowArea(registry[0])).toBe('data');
    expect(workflowArea(registry[4])).toBe('lifecycle');
  });

  it('never makes an area of an implementation tag', () => {
    expect(workflowAreas(registry).map((a) => a.area)).not.toContain('GO');
  });
});

describe('workflowAreas', () => {
  it('counts every workflow once, by area name', () => {
    expect(workflowAreas(registry)).toEqual([
      { area: 'data', count: 2 },
      { area: 'escrow', count: 1 },
      { area: 'launch', count: 1 },
      { area: 'lifecycle', count: 1 },
    ]);
  });
});

describe('filterWorkflows', () => {
  it('keeps everything with no filter', () => {
    expect(filterWorkflows(registry, all)).toHaveLength(registry.length);
  });

  it('searches name, description, key, tags and schedule ID, ignoring case', () => {
    expect(keys(filterWorkflows(registry, { ...all, query: 'FX' }))).toEqual(['update-fx']);
    expect(keys(filterWorkflows(registry, { ...all, query: 'exchange' }))).toEqual(['update-fx']);
    expect(keys(filterWorkflows(registry, { ...all, query: 'tmch' }))).toEqual(['refresh-tmch']);
    expect(keys(filterWorkflows(registry, { ...all, query: 'escrow' }))).toEqual([
      'escrow-import',
      'escrow-validation',
    ]);
  });

  it('needs every word of the search to match', () => {
    expect(keys(filterWorkflows(registry, { ...all, query: 'escrow eve' }))).toEqual([
      'escrow-validation',
    ]);
    expect(filterWorkflows(registry, { ...all, query: 'escrow tmch' })).toEqual([]);
  });

  it('narrows by kind', () => {
    expect(keys(filterWorkflows(registry, { ...all, kind: 'on-demand' }))).toEqual([
      'escrow-import',
      'escrow-validation',
    ]);
    expect(filterWorkflows(registry, { ...all, kind: 'scheduled' })).toHaveLength(3);
  });

  it('combines search, kind and area, so each one narrows the others', () => {
    expect(
      keys(filterWorkflows(registry, { query: 'data', kind: 'scheduled', area: 'data' }))
    ).toEqual(['update-fx']);
    expect(filterWorkflows(registry, { query: '', kind: 'on-demand', area: 'launch' })).toEqual([]);
  });
});

describe('groupWorkflows', () => {
  it('puts on-demand workflows before scheduled ones, each by name', () => {
    const groups = groupWorkflows(registry);
    expect(groups.map((g) => g.kind)).toEqual(['on-demand', 'scheduled']);
    expect(keys(groups[0].workflows)).toEqual(['escrow-validation', 'escrow-import']);
    expect(keys(groups[1].workflows)).toEqual(['expiry-loop', 'refresh-tmch', 'update-fx']);
  });

  it('leaves an empty group out', () => {
    expect(groupWorkflows(registry.filter((w) => w.scheduled)).map((g) => g.kind)).toEqual([
      'scheduled',
    ]);
    expect(groupWorkflows([])).toEqual([]);
  });
});

describe('scheduleLabel', () => {
  it('reads the default out of a schedule named after its setting', () => {
    expect(scheduleLabel('Every TMCH_REFRESH_INTERVAL (default 6h)')).toEqual({
      label: 'Every 6 hours',
      setting: 'TMCH_REFRESH_INTERVAL',
      isDefault: true,
    });
  });

  it('spells the default out in hours, or in days once it is whole days', () => {
    expect(scheduleLabel('Every A_INTERVAL (default 168h)').label).toBe('Every 7 days');
    expect(scheduleLabel('Every A_INTERVAL (default 24h)').label).toBe('Every 24 hours');
    expect(scheduleLabel('Every A_INTERVAL (default 1h)').label).toBe('Every hour');
    expect(scheduleLabel('Every A_INTERVAL (default 90m)').label).toBe('Every 90m');
  });

  it('takes a trailing setting name off the interval', () => {
    expect(scheduleLabel('Every 2 minutes (ESCROW_INTAKE_SWEEP_INTERVAL)')).toEqual({
      label: 'Every 2 minutes',
      setting: 'ESCROW_INTAKE_SWEEP_INTERVAL',
      isDefault: true,
    });
  });

  it('leaves a plain schedule as it is', () => {
    expect(scheduleLabel('Daily at 18:00 UTC')).toEqual({
      label: 'Daily at 18:00 UTC',
      isDefault: false,
    });
    expect(scheduleLabel('Every hour (roughly)')).toEqual({
      label: 'Every hour (roughly)',
      isDefault: false,
    });
  });
});

describe('highlightParts', () => {
  it('returns the text whole when there is nothing to mark', () => {
    expect(highlightParts('Update FX Rates', [])).toEqual([
      { text: 'Update FX Rates', match: false },
    ]);
    expect(highlightParts('Update FX Rates', ['zzz'])).toEqual([
      { text: 'Update FX Rates', match: false },
    ]);
  });

  it('marks every occurrence of every term and keeps the original case', () => {
    expect(highlightParts('Escrow sFTP intake, escrow', searchTerms('ESCROW sftp'))).toEqual([
      { text: 'Escrow', match: true },
      { text: ' ', match: false },
      { text: 'sFTP', match: true },
      { text: ' intake, ', match: false },
      { text: 'escrow', match: true },
    ]);
  });

  it('merges terms that overlap', () => {
    expect(highlightParts('refresh', ['refr', 'fresh'])).toEqual([{ text: 'refresh', match: true }]);
  });
});
