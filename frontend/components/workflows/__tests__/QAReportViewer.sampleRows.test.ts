import { describe, expect, it } from 'vitest';

import { sampleRows } from '../QAReportViewer';

describe('sampleRows', () => {
  it('keeps the columns of items that are rows', () => {
    const { columns, rows } = sampleRows([
      { contact: 'C-1', missing: 'name' },
      { contact: 'C-2', missing: 'city', domains: 3 },
    ]);
    expect(columns).toEqual(['contact', 'missing', 'domains']);
    expect(rows).toHaveLength(2);
  });

  // A check once sent a list of contact IDs; each ID was drawn one character
  // per column, under the headings 0, 1, 2...
  it('gives a plain value one column and never splits it', () => {
    const { columns, rows } = sampleRows(['CCEN-20618322', 'XG12154695-Y']);
    expect(columns).toEqual(['value']);
    expect(rows).toEqual([{ value: 'CCEN-20618322' }, { value: 'XG12154695-Y' }]);
  });
});
