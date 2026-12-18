/**
 * Pinned views: a view of the operator workspace saved with its TLD, period
 * and comparison, so one click brings it back.
 *
 * Kept in the browser. A pin is the address of the view, nothing more, so a
 * pinned view always shows current data. Hydration is deferred for the same
 * reason as the shell store: the server cannot know what is in localStorage.
 */

import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export interface Pin {
  /** The address: path plus query, e.g. /portfolio?tld=shop&period=90d. */
  href: string;
  label: string;
}

/** More than this and the rail stops being a short list. The oldest pin goes. */
export const MAX_PINS = 8;

interface PinsStore {
  pins: Pin[];
  isPinned: (href: string) => boolean;
  pin: (pin: Pin) => void;
  unpin: (href: string) => void;
  toggle: (pin: Pin) => void;
}

export const usePinsStore = create<PinsStore>()(
  persist(
    (set, get) => ({
      pins: [],
      isPinned: (href) => get().pins.some((p) => p.href === href),
      pin: (pin) =>
        set((s) => {
          if (s.pins.some((p) => p.href === pin.href)) return s;
          return { pins: [...s.pins, pin].slice(-MAX_PINS) };
        }),
      unpin: (href) => set((s) => ({ pins: s.pins.filter((p) => p.href !== href) })),
      toggle: (pin) => (get().isPinned(pin.href) ? get().unpin(pin.href) : get().pin(pin)),
    }),
    {
      name: 'pins-store',
      skipHydration: true,
      partialize: (s) => ({ pins: s.pins }),
    }
  )
);
