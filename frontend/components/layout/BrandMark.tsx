'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useCallback, useState } from 'react';
import { cn } from '@/lib/utils';
import { AlpacaLogo } from '@/components/icons/AlpacaLogo';
import { CoLogo } from '@/components/icons/CoLogo';
import { workspaceForPath } from '@/lib/navigation/workspaces';

interface BrandMarkProps {
  collapsed?: boolean;
  onNavigate?: () => void;
}

/**
 * The installation's name at the top of the rail. It links to the home of the
 * workspace the user is in, never out of it. The small switch beside it
 * swaps between the two brands this build can present, along with the tab
 * title and the favicon. The choice is not remembered: a reload returns to
 * the default.
 */
export function BrandMark({ collapsed, onNavigate }: BrandMarkProps) {
  const home = workspaceForPath(usePathname()).home;
  const [showAlpaca, setShowAlpaca] = useState(false);

  const toggleBrand = useCallback(() => {
    setShowAlpaca((prev) => {
      const next = !prev;
      document.title = next ? 'Alpaca Names' : 'CO Registry';
      const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
      if (link) {
        link.href = next ? '/favicon.svg' : '/favicon-co.svg';
      }
      return next;
    });
  }, []);

  return (
    <div className={cn('flex items-center gap-2', collapsed && 'justify-center')}>
      <Link
        href={home}
        onClick={onNavigate}
        className="flex min-w-0 items-center gap-2 text-foreground"
        aria-label={showAlpaca ? 'Alpaca Names home' : 'CO Registry home'}
      >
        {showAlpaca ? (
          <AlpacaLogo className="h-6 w-6 shrink-0" />
        ) : (
          <CoLogo className="h-6 w-10 shrink-0" />
        )}
        {!collapsed && (
          <span className="truncate text-title-md">{showAlpaca ? 'Alpaca Names' : 'Registry'}</span>
        )}
      </Link>
      {!collapsed && (
        <button
          type="button"
          onClick={toggleBrand}
          title={showAlpaca ? 'Switch to .co' : 'Switch to Alpaca'}
          aria-label="Toggle brand"
          className="ml-auto flex items-center gap-1 rounded-full px-1.5 py-1 text-muted-foreground/40 transition-colors duration-(--duration-state-change) ease-state-change hover:text-muted-foreground"
        >
          <span
            className={cn(
              'inline-block h-1 w-1 rounded-full',
              showAlpaca ? 'bg-current' : 'bg-primary'
            )}
          />
          <span
            className={cn(
              'inline-block h-1 w-1 rounded-full',
              showAlpaca ? 'bg-primary' : 'bg-current'
            )}
          />
        </button>
      )}
    </div>
  );
}
