'use client';

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from 'react';
import { cn } from '@/lib/utils';

interface PinnedContextValue {
  /** How tall each pinned piece is, by its order. */
  heights: Record<number, number>;
  setHeight: (order: number, height: number | null) => void;
  setStuck: (order: number, stuck: boolean) => void;
}

/** Where Pinned starts to pin: Tailwind's md. */
const PINS_FROM = '(min-width: 768px)';
/** Room kept for a table's pinned column headers under the lines. */
const HEADER_ROOM = 48;

const PinnedContext = createContext<PinnedContextValue | null>(null);

function without<T>(record: Record<number, T>, key: number): Record<number, T> {
  const next = { ...record };
  delete next[key];
  return next;
}

/**
 * The part of a page whose controls stay at the top of the window while its
 * list scrolls under them. Each control line inside is a Pinned; they stack
 * in order, and the region tells what follows how much room they take:
 *
 * - `--pinned-height` on the region is the height of the whole stack, which a
 *   table's own header pins itself under (EditorialTable's `pinnedHeader`).
 * - `data-stuck` is set once the last line is pinned, so what follows can
 *   style itself for sitting over the list (`group-data-[stuck=true]/pinned:`).
 */
export function PinnedRegion({ children, className }: { children: ReactNode; className?: string }) {
  const [heights, setHeights] = useState<Record<number, number>>({});
  const [stuck, setStuckMap] = useState<Record<number, boolean>>({});

  const setHeight = useCallback((order: number, height: number | null) => {
    setHeights((prev) => {
      if (height === null) return order in prev ? without(prev, order) : prev;
      return prev[order] === height ? prev : { ...prev, [order]: height };
    });
    if (height === null) setStuckMap((prev) => (order in prev ? without(prev, order) : prev));
  }, []);

  const setStuck = useCallback((order: number, value: boolean) => {
    setStuckMap((prev) => (prev[order] === value ? prev : { ...prev, [order]: value }));
  }, []);

  const value = useMemo(() => ({ heights, setHeight, setStuck }), [heights, setHeight, setStuck]);

  const orders = Object.keys(heights).map(Number);
  const total = orders.reduce((sum, o) => sum + heights[o], 0);
  const last = orders.length > 0 ? Math.max(...orders) : undefined;

  // What the browser scrolls into view (a row that takes focus, say) stops
  // below the pinned lines and a table header, not behind them.
  useEffect(() => {
    if (total === 0 || !window.matchMedia?.(PINS_FROM).matches) return;
    const root = document.documentElement;
    const before = root.style.scrollPaddingTop;
    root.style.scrollPaddingTop = `${total + HEADER_ROOM}px`;
    return () => {
      root.style.scrollPaddingTop = before;
    };
  }, [total]);

  return (
    <PinnedContext.Provider value={value}>
      <div
        className={cn('group/pinned', className)}
        data-stuck={last !== undefined && stuck[last] ? 'true' : undefined}
        style={{ '--pinned-height': `${total}px` } as CSSProperties}
      >
        {children}
      </div>
    </PinnedContext.Provider>
  );
}

interface PinnedProps {
  /** Where this line sits in the stack: 0 is the top, each next one under it. */
  order: number;
  children: ReactNode;
  className?: string;
}

/**
 * One line of controls that stays in view from the md breakpoint up: it stops
 * under the lines before it, and frosts over once the list is scrolling
 * beneath. It stays within its parent element, so that parent has to hold the
 * list too.
 *
 * Outside a PinnedRegion it is an ordinary block.
 */
export function Pinned({ order, children, className }: PinnedProps) {
  const ctx = useContext(PinnedContext);
  const ref = useRef<HTMLDivElement>(null);
  const [stuck, setStuckHere] = useState(false);

  const heights = ctx?.heights;
  const setHeight = ctx?.setHeight;
  const setStuck = ctx?.setStuck;

  const top = heights
    ? Object.keys(heights)
        .map(Number)
        .filter((o) => o < order)
        .reduce((sum, o) => sum + heights[o], 0)
    : 0;

  useEffect(() => {
    const el = ref.current;
    if (!el || !setHeight) return;
    const measure = () => setHeight(order, el.offsetHeight);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => {
      observer.disconnect();
      setHeight(order, null);
    };
  }, [order, setHeight]);

  useEffect(() => {
    const el = ref.current;
    if (!el || !setStuck) return;
    // Pinned is when the line has reached its stop and the page has moved on.
    const check = () => {
      const now = el.getBoundingClientRect().top <= top + 0.5;
      setStuckHere(now);
      setStuck(order, now);
    };
    check();
    window.addEventListener('scroll', check, { passive: true });
    window.addEventListener('resize', check);
    return () => {
      window.removeEventListener('scroll', check);
      window.removeEventListener('resize', check);
    };
  }, [order, top, setStuck]);

  if (!ctx) return <div className={className}>{children}</div>;

  return (
    <div
      ref={ref}
      data-stuck={stuck ? 'true' : undefined}
      style={{ top }}
      className={cn(
        // In the flow on a small screen, where the lines wrap and would take
        // most of the window if they stayed.
        'z-20 py-2 transition-colors duration-(--duration-state-change) md:sticky',
        'md:data-[stuck=true]:bg-background/55 md:data-[stuck=true]:backdrop-blur-xl',
        className
      )}
    >
      {children}
    </div>
  );
}
