import { AppShell } from '@/components/layout/AppShell';

/**
 * The Registry Operator workspace. Everything under /portfolio shares this
 * frame, so moving between its views keeps the rail and the top bar mounted.
 *
 * Pages in this group are an operator's view of their own TLDs. They take
 * nothing from the admin pages' components and call only endpoints that can
 * be scoped to an operator, so that the workspace can later be gated on a
 * claim, or deployed on its own, without being rewritten. The frame follows
 * the same rule: staffTools is off, so it carries no search, no console links
 * and no assistant.
 */
export default function OperatorLayout({ children }: { children: React.ReactNode }) {
  return <AppShell staffTools={false}>{children}</AppShell>;
}
