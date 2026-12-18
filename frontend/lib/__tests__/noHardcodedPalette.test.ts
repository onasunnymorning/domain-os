import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';

/**
 * Colour comes from the design tokens in app/globals.css, never from
 * Tailwind's built-in palette. A class such as `text-orange-600` keeps its
 * colour when the theme changes and has no dark counterpart of its own, which
 * is how the previous theme ended up with a thousand of them.
 *
 * Use the token that says what the colour means: `text-success` for growth,
 * `text-warning` for caution, `text-destructive` for decline or danger,
 * `text-info`, `text-primary`, `text-muted-foreground`. The mapping from the
 * design's names is in docs/ui/README.md.
 *
 * A panel that must stay dark in both themes (a terminal, a code diff) takes
 * the `dark` class on its container and uses the same tokens beneath it.
 */

const ROOTS = ['app', 'components', 'lib'];
const FRONTEND = join(__dirname, '..', '..');

const HUES =
  'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';
const PALETTE_CLASS = new RegExp(
  `(?<![\\w-])(?:[a-z0-9\\[\\]&>*_.-]+:)*(?:text|bg|border(?:-[trblxy])?|ring(?:-offset)?|from|to|via|fill|stroke|divide|outline|shadow|decoration|accent|caret|placeholder|scrollbar-thumb)-(?:${HUES})-\\d{2,3}(?:/(?:\\d+|\\[[\\d.]+\\]))?(?![\\w-])`,
  'g'
);

/** Files allowed to keep palette classes, each with the reason. Keep it empty. */
const ALLOWED: Record<string, string> = {};

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) {
      return name === '__tests__' || name === 'node_modules' ? [] : sourceFiles(path);
    }
    return /\.tsx?$/.test(name) && !/\.test\.tsx?$/.test(name) ? [path] : [];
  });
}

describe('colour classes', () => {
  it('come from design tokens, not from the Tailwind palette', () => {
    const offenders: string[] = [];
    for (const root of ROOTS) {
      for (const file of sourceFiles(join(FRONTEND, root))) {
        const rel = relative(FRONTEND, file);
        if (rel in ALLOWED) continue;
        const lines = readFileSync(file, 'utf8').split('\n');
        lines.forEach((line, i) => {
          for (const match of line.matchAll(PALETTE_CLASS)) {
            offenders.push(`${rel}:${i + 1}  ${match[0]}`);
          }
        });
      }
    }
    expect(offenders).toEqual([]);
  });

  it('recognises a palette class when it sees one', () => {
    const hits = (s: string) => [...s.matchAll(PALETTE_CLASS)].map((m) => m[0]);
    expect(hits('text-orange-600 dark:hover:bg-emerald-950/30 border-l-red-500')).toEqual([
      'text-orange-600',
      'dark:hover:bg-emerald-950/30',
      'border-l-red-500',
    ]);
    expect(hits('text-success bg-warning/10 border-border grid-cols-12 gap-500')).toEqual([]);
  });
});
