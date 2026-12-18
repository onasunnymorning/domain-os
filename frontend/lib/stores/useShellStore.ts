/**
 * What the user has done to the navigation rail: folded it away, or folded
 * one of its sections. Kept in the browser so it survives a reload.
 *
 * Hydration is deferred (skipHydration) and triggered by the shell after
 * mount. The server cannot know what is in localStorage, so reading it during
 * the first render would make the client's markup disagree with the server's.
 */

import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export type RailSection = 'workspace' | 'views' | 'pinned';

interface ShellStore {
  railCollapsed: boolean;
  sectionOpen: Record<RailSection, boolean>;
  toggleRail: () => void;
  toggleSection: (section: RailSection) => void;
}

export const useShellStore = create<ShellStore>()(
  persist(
    (set) => ({
      railCollapsed: false,
      // The workspace switcher starts folded: it shows the current workspace
      // on one line, and is opened only to change it.
      sectionOpen: { workspace: false, views: true, pinned: true },
      toggleRail: () => set((s) => ({ railCollapsed: !s.railCollapsed })),
      toggleSection: (section) =>
        set((s) => ({
          sectionOpen: { ...s.sectionOpen, [section]: !s.sectionOpen[section] },
        })),
    }),
    {
      name: 'shell-store',
      skipHydration: true,
      partialize: (s) => ({ railCollapsed: s.railCollapsed, sectionOpen: s.sectionOpen }),
    }
  )
);
