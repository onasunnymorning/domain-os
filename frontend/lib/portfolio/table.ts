/**
 * What the operator directories share: counting a facet's values and writing
 * the rows on screen to a CSV file.
 */

export interface FacetOption {
  value: string;
  label: string;
  count: number;
}

/**
 * The values a facet offers, each with how many rows carry it, most first. A
 * row may carry several values (a registrar is accredited in several TLDs).
 */
export function facet<Row>(
  rows: Row[],
  value: (r: Row) => string | string[],
  label: (v: string) => string
): FacetOption[] {
  const counts = new Map<string, number>();
  for (const r of rows) {
    const values = value(r);
    for (const v of new Set(Array.isArray(values) ? values : [values])) {
      counts.set(v, (counts.get(v) ?? 0) + 1);
    }
  }
  return [...counts.entries()]
    .map(([v, count]) => ({ value: v, label: label(v), count }))
    .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label));
}

/** A facet's options for a selector: "All" with the total, then each value with its count. */
export function facetOptions(options: FacetOption[], total: number, all = 'All') {
  return [
    { value: '', label: all, hint: String(total) },
    ...options.map((o) => ({ value: o.value, label: o.label, hint: String(o.count) })),
  ];
}

export type CSVValue = string | number | null;

/**
 * A cell for a CSV file. Quoted when it holds a comma, a quote or a line
 * break, and never allowed to open with a character a spreadsheet would run
 * as a formula.
 */
function csvCell(value: CSVValue): string {
  let text = value === null ? '' : String(value);
  if (typeof value === 'string' && /^[=+\-@\t\r]/.test(text)) text = `'${text}`;
  return /[",\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

export function toCSV(header: string[], lines: CSVValue[][]): string {
  return [header, ...lines].map((line) => line.map(csvCell).join(',')).join('\r\n') + '\r\n';
}

/** Hands a CSV text to the browser as a file to save. */
export function downloadCSV(filename: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/csv;charset=utf-8' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
