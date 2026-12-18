import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { cn } from '../utils';

describe('cn', () => {
  it('keeps a type-scale size beside a colour', () => {
    expect(cn('text-mono-md', 'text-destructive')).toBe('text-mono-md text-destructive');
    expect(cn('text-success', 'text-label-sm')).toBe('text-success text-label-sm');
  });

  it('still lets a later size or colour win over an earlier one', () => {
    expect(cn('text-mono-md', 'text-mono-sm')).toBe('text-mono-sm');
    expect(cn('text-sm', 'text-headline-md')).toBe('text-headline-md');
    expect(cn('text-success', 'text-destructive')).toBe('text-destructive');
  });

  it('knows every size the theme defines', () => {
    const css = readFileSync(join(__dirname, '..', '..', 'app', 'globals.css'), 'utf8');
    const sizes = new Set(
      [...css.matchAll(/^\s*--text-([a-z]+-[a-z]+):/gm)].map((m) => m[1])
    );
    expect(sizes.size).toBeGreaterThan(5);
    for (const size of sizes) {
      expect(cn(`text-${size}`, 'text-primary'), size).toBe(`text-${size} text-primary`);
    }
  });
});
