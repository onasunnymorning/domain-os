'use client';

import { Pin, PinOff } from 'lucide-react';
import { usePinsStore } from '@/lib/stores/usePinsStore';
import { cn } from '@/lib/utils';

/**
 * Saves the view as it stands — its address, with TLD, period and comparison
 * — to the rail, or removes it when it is already there.
 */
export function PinViewButton({ href, label, className }: { href: string; label: string; className?: string }) {
  const pinned = usePinsStore((s) => s.pins.some((p) => p.href === href));
  const toggle = usePinsStore((s) => s.toggle);
  const Icon = pinned ? PinOff : Pin;

  return (
    <button
      type="button"
      onClick={() => toggle({ href, label })}
      aria-pressed={pinned}
      className={cn(
        'inline-flex items-center gap-1.5 rounded-sm text-sm text-muted-foreground',
        'transition-colors duration-(--duration-state-change) hover:text-primary',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
        pinned && 'text-primary',
        className
      )}
    >
      <Icon aria-hidden="true" className="size-4" />
      {pinned ? 'Unpin view' : 'Pin view'}
    </button>
  );
}
