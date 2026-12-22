/**
 * What is typed into Explore's search box, kept for as long as the tab is
 * open so that coming back from a result finds the search still there.
 *
 * In memory only, on purpose: it is not persisted, not written to the
 * address and not sent anywhere but the Explore API (ADR 0029: a search is
 * never logged or stored).
 */

import { create } from 'zustand';

interface ExploreSearchStore {
  text: string;
  setText: (text: string) => void;
}

export const useExploreSearchStore = create<ExploreSearchStore>()((set) => ({
  text: '',
  setText: (text) => set({ text }),
}));
