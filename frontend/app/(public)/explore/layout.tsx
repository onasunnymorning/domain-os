import type { Metadata } from 'next';
import { ExploreFrame } from '@/components/explore/ExploreFrame';

/**
 * Explore: the public, read-only pages (docs/adr/0029-public-explore-surface.md).
 * Everything under /explore shares this frame. It is not AppShell: there is
 * no sign-in in front of these pages and nothing in them reaches the admin
 * API. They read only Explore's public API, from the visitor's browser.
 *
 * One fixed title for every page of the group. A title is kept in the
 * browser's history and sent with a page view, so it never carries what a
 * visitor searched for.
 */
export const metadata: Metadata = {
  title: 'RSP | Explore',
  description:
    'Which registrars sponsor domains in comparable TLDs: 2026 round gTLD applications, their peers, and monthly registrar counts traced to their source reports.',
  // Whether ICANN's report data may be republished is undecided (ADR 0029,
  // D3). Until it is, the pages are not offered to search engines.
  robots: { index: false, follow: false },
};

export default function ExploreLayout({ children }: { children: React.ReactNode }) {
  return <ExploreFrame>{children}</ExploreFrame>;
}
