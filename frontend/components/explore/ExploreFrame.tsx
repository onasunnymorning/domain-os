import Link from 'next/link';
import { ThemeSwitcher } from '@/components/layout/ThemeSwitcher';
import { EXPLORE_HOME } from '@/lib/explore/address';

/**
 * The frame around Explore's public pages: a name that leads back to the
 * search, the theme switch, the page, and one standing line on what the
 * figures are. It is not AppShell and takes nothing from it: no sign-in, no
 * navigation rail, no staff tools, no link into the signed-in workspaces.
 */
export function ExploreFrame({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto flex min-h-screen max-w-[1280px] flex-col px-4 md:px-6">
      <a
        href="#explore-main"
        className="sr-only rounded-sm focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:bg-background focus:px-3 focus:py-2 focus:text-sm focus:ring-2 focus:ring-ring"
      >
        Skip to the page
      </a>
      <header className="flex items-center justify-between py-3 md:py-4">
        <Link
          href={EXPLORE_HOME}
          className="rounded-sm font-headline text-title-md text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          RSP <span aria-hidden="true" className="text-muted-foreground/60">|</span> Explore
        </Link>
        <ThemeSwitcher />
      </header>
      <main id="explore-main" className="flex-1 py-4 md:py-8">
        {children}
      </main>
      <footer className="border-t border-border/60 py-6 text-xs leading-relaxed text-muted-foreground">
        <p className="max-w-3xl">
          Domain counts are what each registry reported to ICANN in its monthly per-registrar report. They describe the
          TLDs named beside them. That a registrar sponsors domains in a comparable TLD does not show that it sells,
          is connected to, or has agreed to carry any other TLD.
        </p>
      </footer>
    </div>
  );
}
