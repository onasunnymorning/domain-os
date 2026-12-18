'use client';

import { useEffect, useState } from 'react';
import { Menu, Search, ExternalLink, Activity, Database } from 'lucide-react';
import { getTemporalUiUrl, getStorageUiUrl } from '@/lib/env';
import { Button } from '@/components/ui/button';
import { UserMenu } from '@/components/auth/user-menu';
import { GlobalSearch } from '@/components/search/GlobalSearch';
import { ThemeSwitcher } from './ThemeSwitcher';

interface HeaderProps {
  /**
   * Opens the navigation on small screens, where the rail is not on the page.
   * Left out, the top bar shows no menu button.
   */
  onMenuClick?: () => void;
  /**
   * Search across the registry and links to the operations consoles. These
   * reach staff pages, so a workspace for anyone else leaves them out.
   */
  staffTools?: boolean;
}

/**
 * The top bar: search and the few utilities that belong to the whole
 * application. It has no background and scrolls away with the page, so
 * nothing ever slides underneath it.
 */
export function Header({ onMenuClick, staffTools = true }: HeaderProps) {
  const [searchOpen, setSearchOpen] = useState(false);
  const temporalUiUrl = getTemporalUiUrl();
  const storageUiUrl = getStorageUiUrl();

  // Global ⌘K / Ctrl+K shortcut
  useEffect(() => {
    if (!staffTools) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault();
        setSearchOpen((prev) => !prev);
      }
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => document.removeEventListener('keydown', handleKeyDown);
  }, [staffTools]);

  return (
    <>
      <header className="flex h-14 items-center gap-2">
        {onMenuClick && (
          <Button
            variant="ghost"
            size="icon"
            className="-ml-2 md:hidden"
            onClick={onMenuClick}
            aria-label="Open navigation"
          >
            <Menu className="h-5 w-5" />
          </Button>
        )}

        {staffTools && (
          <button
            type="button"
            onClick={() => setSearchOpen(true)}
            className="hidden items-center gap-2 py-1.5 text-body-sm text-muted-foreground transition-colors duration-(--duration-state-change) ease-state-change hover:text-foreground sm:flex"
          >
            <Search className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Search</span>
            <kbd className="pointer-events-none ml-1 hidden select-none items-center gap-0.5 font-mono text-mono-sm text-muted-foreground/70 md:inline-flex">
              <span>⌘</span>K
            </kbd>
          </button>
        )}

        <div className="ml-auto flex items-center gap-1">
          {/* External tool links, hidden when the URL is not configured */}
          {staffTools && (
            <div className="hidden items-center gap-1 sm:flex">
              {temporalUiUrl && (
                <a
                  href={temporalUiUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex items-center gap-1.5 px-2 py-1.5 text-body-sm text-muted-foreground transition-colors duration-(--duration-state-change) ease-state-change hover:text-foreground"
                  title="Temporal UI"
                >
                  <Activity className="h-3.5 w-3.5" aria-hidden="true" />
                  <span className="hidden lg:inline">Temporal</span>
                  <ExternalLink className="h-3 w-3 opacity-50" aria-hidden="true" />
                </a>
              )}
              {storageUiUrl && (
                <a
                  href={storageUiUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex items-center gap-1.5 px-2 py-1.5 text-body-sm text-muted-foreground transition-colors duration-(--duration-state-change) ease-state-change hover:text-foreground"
                  title="Storage Console"
                >
                  <Database className="h-3.5 w-3.5" aria-hidden="true" />
                  <span className="hidden lg:inline">Storage</span>
                  <ExternalLink className="h-3 w-3 opacity-50" aria-hidden="true" />
                </a>
              )}
            </div>
          )}

          {staffTools && (
            <Button
              variant="ghost"
              size="icon"
              className="sm:hidden"
              onClick={() => setSearchOpen(true)}
              aria-label="Search"
            >
              <Search className="h-5 w-5" />
            </Button>
          )}

          <ThemeSwitcher />
          <UserMenu />
        </div>
      </header>

      {staffTools && <GlobalSearch open={searchOpen} onOpenChange={setSearchOpen} />}
    </>
  );
}
