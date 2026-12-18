'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { ChevronDown, ChevronRight, PanelLeftClose, PanelLeftOpen, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { formatAppVersion } from '@/lib/env';
import { AlpacaLogo } from '@/components/icons/AlpacaLogo';
import { useShellStore, type RailSection } from '@/lib/stores/useShellStore';
import { usePinsStore } from '@/lib/stores/usePinsStore';
import { WORKSPACES, isViewActive, workspaceForPath } from '@/lib/navigation/workspaces';
import { BrandMark } from './BrandMark';

interface NavRailProps {
  /** Called after the user follows a link, so a sheet holding the rail can close. */
  onNavigate?: () => void;
  /** Opens the assistant. Left out, the rail does not offer it. */
  onAskAlpaca?: () => void;
  /**
   * Whether the rail may fold down to icons. The copy inside the mobile sheet
   * may not: there it is the whole menu.
   */
  collapsible?: boolean;
  className?: string;
}

/**
 * The navigation rail: which workspace the user is in, the views it offers,
 * and their pinned views. No boxes and no borders; the active view is marked
 * by colour and a hairline.
 */
export function NavRail({ onNavigate, onAskAlpaca, collapsible = true, className }: NavRailProps) {
  const pathname = usePathname();
  const railCollapsed = useShellStore((s) => s.railCollapsed);
  const sectionOpen = useShellStore((s) => s.sectionOpen);
  const toggleRail = useShellStore((s) => s.toggleRail);
  const toggleSection = useShellStore((s) => s.toggleSection);

  const collapsed = collapsible && railCollapsed;
  const workspace = workspaceForPath(pathname);

  return (
    <aside
      aria-label="Navigation"
      data-collapsed={collapsed}
      className={cn(
        'flex shrink-0 flex-col justify-between gap-8 py-6 transition-[width] duration-(--duration-surface-enter) ease-surface-enter',
        collapsed ? 'w-10' : 'w-48',
        className
      )}
    >
      <div className="flex min-h-0 flex-col gap-8">
        <BrandMark collapsed={collapsed} onNavigate={onNavigate} />

        {!collapsed && (
          <RailSectionBlock
            id="workspace"
            label="Workspace"
            summary={workspace.name}
            open={sectionOpen.workspace}
            onToggle={toggleSection}
          >
            <ul className="flex flex-col gap-1 pl-2">
              {WORKSPACES.map((w) => {
                const current = w.id === workspace.id;
                if (w.comingSoon) {
                  return (
                    <li key={w.id}>
                      <span
                        aria-disabled="true"
                        title="Not built yet"
                        className="block py-1 text-label-md text-muted-foreground/50"
                      >
                        {w.name}
                      </span>
                    </li>
                  );
                }
                return (
                  <li key={w.id}>
                    <Link
                      href={w.home}
                      onClick={onNavigate}
                      aria-current={current ? 'true' : undefined}
                      className={cn(
                        'block py-1 text-label-md transition-colors duration-(--duration-state-change) ease-state-change',
                        current ? 'text-primary' : 'text-muted-foreground hover:text-foreground'
                      )}
                    >
                      {w.name}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </RailSectionBlock>
        )}

        <RailSectionBlock
          id="views"
          label="Views"
          open={collapsed || sectionOpen.views}
          onToggle={toggleSection}
          bare={collapsed}
          scroll
        >
          <nav aria-label={`${workspace.name} views`}>
            <ul className="flex flex-col gap-0.5">
              {workspace.views.map((view) => {
                const active = isViewActive(view, workspace, pathname);
                return (
                  <li key={view.href}>
                    <Link
                      href={view.href}
                      onClick={onNavigate}
                      aria-current={active ? 'page' : undefined}
                      title={collapsed ? view.name : undefined}
                      className={cn(
                        'flex items-center gap-2.5 border-l py-1.5 text-label-md transition-colors duration-(--duration-state-change) ease-state-change',
                        collapsed ? 'justify-center border-transparent px-0' : 'pl-3',
                        active
                          ? 'border-primary text-primary'
                          : 'border-transparent text-muted-foreground hover:text-foreground',
                        active && collapsed && 'border-transparent'
                      )}
                    >
                      <view.icon className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span className={cn(collapsed && 'sr-only')}>{view.name}</span>
                    </Link>
                  </li>
                );
              })}
            </ul>
          </nav>
        </RailSectionBlock>

        {!collapsed && workspace.id === 'operator' && (
          <RailSectionBlock
            id="pinned"
            label="Pinned"
            open={sectionOpen.pinned}
            onToggle={toggleSection}
          >
            <PinnedViews onNavigate={onNavigate} />
          </RailSectionBlock>
        )}
      </div>

      <div className={cn('flex flex-col gap-2', collapsed && 'items-center')}>
        {onAskAlpaca && (
          <button
            type="button"
            onClick={onAskAlpaca}
            title={collapsed ? 'Ask Alpaca' : undefined}
            className={cn(
              'group flex items-center gap-2.5 py-1.5 text-label-md text-muted-foreground transition-colors duration-(--duration-state-change) ease-state-change hover:text-foreground',
              !collapsed && 'pl-3'
            )}
          >
            <AlpacaLogo className="h-4 w-4 shrink-0" />
            <span className={cn(collapsed && 'sr-only')}>Ask Alpaca</span>
          </button>
        )}

        {collapsible && (
          <button
            type="button"
            onClick={toggleRail}
            aria-expanded={!collapsed}
            title={collapsed ? 'Expand navigation' : undefined}
            className={cn(
              'flex items-center gap-2.5 py-1.5 text-label-md text-muted-foreground transition-colors duration-(--duration-state-change) ease-state-change hover:text-foreground',
              !collapsed && 'pl-3'
            )}
          >
            {collapsed ? (
              <PanelLeftOpen className="h-4 w-4 shrink-0" aria-hidden="true" />
            ) : (
              <PanelLeftClose className="h-4 w-4 shrink-0" aria-hidden="true" />
            )}
            <span className={cn(collapsed && 'sr-only')}>
              {collapsed ? 'Expand navigation' : 'Collapse'}
            </span>
          </button>
        )}

        {!collapsed && (
          <p className="pl-3 pt-2 font-mono text-mono-sm text-muted-foreground/70">
            {formatAppVersion()}
          </p>
        )}
      </div>
    </aside>
  );
}

interface RailSectionBlockProps {
  id: RailSection;
  label: string;
  /** Shown beside the label while the section is folded. */
  summary?: string;
  open: boolean;
  onToggle: (section: RailSection) => void;
  /** Render the content alone, with no heading: the collapsed rail. */
  bare?: boolean;
  /** Let a long section scroll inside the rail instead of pushing the footer off screen. */
  scroll?: boolean;
  children: React.ReactNode;
}

function RailSectionBlock({
  id,
  label,
  summary,
  open,
  onToggle,
  bare,
  scroll,
  children,
}: RailSectionBlockProps) {
  if (bare) {
    return <div className={cn(scroll && 'min-h-0 overflow-y-auto')}>{children}</div>;
  }
  const contentId = `rail-section-${id}`;
  const Chevron = open ? ChevronDown : ChevronRight;
  return (
    <div className={cn('flex flex-col gap-1.5', scroll && 'min-h-0')}>
      <button
        type="button"
        onClick={() => onToggle(id)}
        aria-expanded={open}
        aria-controls={contentId}
        className="flex w-full items-center justify-between gap-1 py-1 text-left text-muted-foreground transition-colors duration-(--duration-state-change) ease-state-change hover:text-foreground"
      >
        <span className="flex min-w-0 items-baseline gap-1 truncate">
          <span className="shrink-0 font-mono text-mono-sm uppercase">
            {label}
            {!open && summary ? ':' : ''}
          </span>
          {!open && summary && (
            <span className="truncate text-label-sm text-foreground/80">{summary}</span>
          )}
        </span>
        <Chevron className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      </button>
      <div id={contentId} hidden={!open} className={cn(scroll && 'min-h-0 overflow-y-auto')}>
        {children}
      </div>
    </div>
  );
}

/**
 * The user's pinned views. A pin is an address, so opening one is a plain
 * link: the view comes back with the TLD, period and comparison it was saved
 * with, showing today's figures.
 */
function PinnedViews({ onNavigate }: { onNavigate?: () => void }) {
  const pins = usePinsStore((s) => s.pins);
  const unpin = usePinsStore((s) => s.unpin);

  if (pins.length === 0) {
    return (
      <p className="pl-3 text-label-sm text-muted-foreground/70">
        Pin a view to keep its TLD and period here.
      </p>
    );
  }

  return (
    <ul className="flex flex-col">
      {pins.map((pin) => (
        <li key={pin.href} className="group/pin flex items-center">
          <Link
            href={pin.href}
            onClick={onNavigate}
            title={pin.label}
            className={cn(
              'min-w-0 flex-1 truncate border-l border-transparent py-1.5 pl-3 text-sm text-muted-foreground',
              'transition-colors duration-(--duration-state-change) hover:text-foreground',
              'rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
            )}
          >
            {pin.label}
          </Link>
          <button
            type="button"
            onClick={() => unpin(pin.href)}
            aria-label={`Unpin ${pin.label}`}
            className={cn(
              'rounded-sm p-1 text-muted-foreground/60 opacity-0 hover:text-foreground',
              'focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
              'group-hover/pin:opacity-100 group-focus-within/pin:opacity-100'
            )}
          >
            <X aria-hidden="true" className="size-3.5" />
          </button>
        </li>
      ))}
    </ul>
  );
}
