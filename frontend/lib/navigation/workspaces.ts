/**
 * The workspaces of the interface and the views each one offers.
 *
 * A workspace is a part of the application built for one audience: a registry
 * operator looking at their portfolio, registry staff running the platform, a
 * registrar looking at its own business. Each has its own pages; they share
 * the shell and the design system.
 *
 * The switcher is navigation, not access control. The interface has no roles
 * yet (permissions in the token are shown, never enforced, see
 * lib/auth/jwt.ts), so anyone who can sign in can open either workspace. What
 * a user may see is decided by the API. Gating a workspace on a claim is
 * future work, described in docs/adr/0006-tenancy-model.md.
 *
 * Which workspace is active follows the route: everything under /portfolio is
 * the operator's, everything else is admin. That keeps a reload, a shared link
 * and the back button all agreeing on where the user is.
 */

import type { LucideIcon } from 'lucide-react';
import {
  Building2,
  Clock,
  Contact,
  FileSearch,
  FileText,
  FlaskConical,
  Globe,
  Home,
  KeyRound,
  Library,
  LineChart,
  Network,
  Plug,
  Server,
  ServerOff,
  Settings,
  Users,
  Zap,
} from 'lucide-react';

export type WorkspaceId = 'operator' | 'registrar' | 'admin';

export interface NavView {
  name: string;
  href: string;
  icon: LucideIcon;
  /**
   * Other route prefixes that belong to this view, for pages that are part of
   * it but live under a different path.
   */
  alsoActiveFor?: RegExp;
}

export interface Workspace {
  id: WorkspaceId;
  name: string;
  /** Where choosing this workspace takes the user. */
  home: string;
  views: NavView[];
  /** A workspace that is named in the switcher but has no pages yet. */
  comingSoon?: boolean;
}

const OPERATOR_ROOT = '/portfolio';

export const WORKSPACES: Workspace[] = [
  {
    id: 'operator',
    name: 'Registry Operator',
    home: OPERATOR_ROOT,
    views: [
      { name: 'Portfolio Overview', href: '/portfolio', icon: LineChart },
      { name: 'TLDs', href: '/portfolio/tlds', icon: Globe },
      { name: 'Registrars', href: '/portfolio/registrars', icon: Users },
    ],
  },
  {
    id: 'registrar',
    name: 'Registrar',
    home: '/',
    views: [],
    comingSoon: true,
  },
  {
    id: 'admin',
    name: 'Admin',
    home: '/',
    views: [
      { name: 'Dashboard', href: '/', icon: Home },
      { name: 'Registry Operators', href: '/registry-operators', icon: Building2 },
      { name: 'TLDs', href: '/tlds', icon: Globe },
      {
        name: 'Registrars',
        href: '/registrars',
        icon: Users,
        // A registrar family's pages are part of Registrars.
        alsoActiveFor: /^\/(registrar-families|new-registrar-family)(\/|$)/,
      },
      { name: 'Domains', href: '/domains', icon: Server },
      { name: 'Contacts', href: '/contacts', icon: Contact },
      { name: 'Hosts', href: '/hosts', icon: Network },
      { name: 'EPP', href: '/epp', icon: Plug },
      { name: 'Lifecycle Policies', href: '/lifecycle-policies', icon: Clock },
      { name: 'Reference Data', href: '/reference', icon: Library },
      { name: 'Platform Settings', href: '/settings', icon: Settings },
      { name: 'Blocking', href: '/nndns', icon: ServerOff },
      { name: 'Workflows', href: '/workflows', icon: Zap },
      { name: 'Escrow Runs', href: '/escrow/validations', icon: FileSearch },
      { name: 'Escrow Setup', href: '/escrow/keys', icon: KeyRound },
      { name: 'Synthetic Deposit', href: '/escrow/synthetic', icon: FlaskConical },
      { name: 'Documentation', href: '/docs', icon: FileText },
    ],
  },
];

/** True when path is prefix itself or a page beneath it. */
function isUnder(path: string, prefix: string): boolean {
  return path === prefix || path.startsWith(prefix + '/');
}

/** The workspace a route belongs to. */
export function workspaceForPath(pathname: string): Workspace {
  const id: WorkspaceId = isUnder(pathname, OPERATOR_ROOT) ? 'operator' : 'admin';
  return WORKSPACES.find((w) => w.id === id)!;
}

/**
 * Whether a view is the one the user is on. A workspace's home matches only
 * itself, or it would light up for every page beneath it.
 */
export function isViewActive(view: NavView, workspace: Workspace, pathname: string): boolean {
  if (view.href === workspace.home) {
    return pathname === view.href;
  }
  return isUnder(pathname, view.href) || (view.alsoActiveFor?.test(pathname) ?? false);
}
