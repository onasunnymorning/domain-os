'use client';

import { AppShell } from './AppShell';

interface DashboardLayoutProps {
  children: React.ReactNode;
}

/**
 * The wrapper every admin page puts around itself. The frame it draws is
 * AppShell; this name is kept because the admin pages (and the tests that
 * mock this module by path) import it.
 */
export function DashboardLayout({ children }: DashboardLayoutProps) {
  return <AppShell>{children}</AppShell>;
}
