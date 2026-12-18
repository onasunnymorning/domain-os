'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { Menu } from 'lucide-react';
import { cn } from '@/lib/utils';
import { isViewActive, type Workspace } from '@/lib/navigation/workspaces';

interface MobileNavProps {
  workspace: Workspace;
  /** Opens the full navigation: the other workspaces and everything else in the rail. */
  onMore: () => void;
}

/**
 * Bottom navigation for small screens, for a workspace with few enough views
 * to fit: one thumb-reach tap between them. It is the one place in the shell
 * with a surface of its own, because page content scrolls beneath it.
 */
export function MobileNav({ workspace, onMore }: MobileNavProps) {
  const pathname = usePathname();
  const itemClass =
    'flex flex-1 flex-col items-center gap-1 py-2 text-label-sm transition-colors duration-(--duration-state-change) ease-state-change';

  return (
    <nav
      aria-label={`${workspace.name} views`}
      className="fixed inset-x-0 bottom-0 z-40 flex border-t border-border bg-background/85 px-2 pb-[env(safe-area-inset-bottom)] backdrop-blur-md md:hidden"
    >
      {workspace.views.map((view) => {
        const active = isViewActive(view, workspace, pathname);
        return (
          <Link
            key={view.href}
            href={view.href}
            aria-current={active ? 'page' : undefined}
            className={cn(itemClass, active ? 'text-primary' : 'text-muted-foreground')}
          >
            <view.icon className="h-5 w-5" aria-hidden="true" />
            <span>{view.name.replace(/^Portfolio /, '')}</span>
          </Link>
        );
      })}
      <button type="button" onClick={onMore} className={cn(itemClass, 'text-muted-foreground')}>
        <Menu className="h-5 w-5" aria-hidden="true" />
        <span>More</span>
      </button>
    </nav>
  );
}
