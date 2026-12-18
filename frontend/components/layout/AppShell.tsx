'use client';

import { useEffect, useState } from 'react';
import { usePathname } from 'next/navigation';
import { cn } from '@/lib/utils';
import { ProtectedRoute } from '@/components/auth/protected-route';
import { AgentPanel } from '@/components/agent/AgentPanel';
import { WorkflowControlCenter } from '@/components/workflows/WorkflowControlCenter';
import { Sheet, SheetContent, SheetDescription, SheetTitle } from '@/components/ui/sheet';
import { usePinsStore } from '@/lib/stores/usePinsStore';
import { useShellStore } from '@/lib/stores/useShellStore';
import { workspaceForPath } from '@/lib/navigation/workspaces';
import { Header } from './Header';
import { MobileNav } from './MobileNav';
import { NavRail } from './NavRail';

/** A workspace gets bottom navigation on small screens when its views fit in one row. */
const BOTTOM_NAV_MAX_VIEWS = 4;

interface AppShellProps {
  children: React.ReactNode;
  /**
   * Everything in the frame that belongs to registry staff: search across the
   * registry, the links to the operations consoles, the assistant, and the
   * panel that tracks running workflows. All of it reaches staff pages or
   * staff data, so a workspace for anyone else turns it off as one.
   */
  staffTools?: boolean;
}

/**
 * The frame around every signed-in page: navigation rail, top bar and the
 * page itself, laid straight onto the backdrop with nothing boxed.
 *
 * On small screens the rail is not on the page. It opens as a sheet from the
 * top bar, and a workspace with few views also gets bottom navigation.
 */
export function AppShell({ children, staffTools = true }: AppShellProps) {
  const pathname = usePathname();
  const workspace = workspaceForPath(pathname);
  const [menuOpen, setMenuOpen] = useState(false);
  const [agentPanelOpen, setAgentPanelOpen] = useState(false);

  // The stores skip hydration so the first render matches the server's.
  useEffect(() => {
    void useShellStore.persist.rehydrate();
    void usePinsStore.persist.rehydrate();
  }, []);

  const bottomNav = workspace.views.length <= BOTTOM_NAV_MAX_VIEWS;
  const askAlpaca = staffTools
    ? () => {
        setMenuOpen(false);
        setAgentPanelOpen(true);
      }
    : undefined;

  return (
    <ProtectedRoute>
      <div
        className={cn(
          'mx-auto flex min-h-screen gap-8 px-4 md:px-6',
          // The operator's pages are composed for the design's 1280px
          // measure. Staff pages carry wide tables and keep the room they
          // had before.
          workspace.id === 'operator' ? 'max-w-[1280px]' : 'max-w-[1536px]'
        )}
      >
        <NavRail className="sticky top-0 hidden h-screen md:flex" onAskAlpaca={askAlpaca} />

        <div className="flex min-w-0 flex-1 flex-col">
          {/* With bottom navigation, its More button opens the menu instead. */}
          <Header
            staffTools={staffTools}
            onMenuClick={bottomNav ? undefined : () => setMenuOpen(true)}
          />
          <main className={cn('flex-1 py-4 md:py-6', bottomNav && 'pb-24 md:pb-6')}>
            {children}
          </main>
        </div>
      </div>

      <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
        <SheetContent side="left" className="w-64 overflow-y-auto px-6 pt-8">
          <SheetTitle className="sr-only">Navigation</SheetTitle>
          <SheetDescription className="sr-only">
            Workspaces and the views of the current one.
          </SheetDescription>
          <NavRail
            collapsible={false}
            className="min-h-full w-full"
            onNavigate={() => setMenuOpen(false)}
            onAskAlpaca={askAlpaca}
          />
        </SheetContent>
      </Sheet>

      {bottomNav && <MobileNav workspace={workspace} onMore={() => setMenuOpen(true)} />}
      {staffTools && <WorkflowControlCenter />}
      {staffTools && <AgentPanel open={agentPanelOpen} onOpenChange={setAgentPanelOpen} />}
    </ProtectedRoute>
  );
}
