/**
 * Every figure the operator workspace shows a placeholder for, and what has to
 * exist before it can show a number. One list, so the reminders can be found
 * with a search and removed one by one as the backend catches up.
 *
 * A placeholder is rendered with <NotBuiltYet id="…" />.
 */

export interface NotBuiltYetEntry {
  /** What the user is missing. */
  label: string;
  /** What has to be built. Shown in the tooltip. */
  needs: string;
}

export const NOT_BUILT_YET = {
  'net-transaction-revenue': {
    label: 'Net transaction revenue',
    needs: 'Billing: priced transactions per domain, net of refunds within the grace periods.',
  },
  'premium-revenue': {
    label: 'Premium revenue',
    needs: 'Billing: the premium part of each priced transaction.',
  },
  'renewal-rate': {
    label: 'Renewal rate',
    needs: 'A count of domains that came up for renewal in the period, and how many renewed.',
  },
  'dns-freshness': {
    label: 'DNS freshness',
    needs: 'Per-TLD zone publication times (fresh, quiet, lagging, stale). Today only on or off is known.',
  },
  campaigns: {
    label: 'Campaigns',
    needs: 'Promotions: a campaign model with a TLD, a window and a price.',
  },
  'last-escrow': {
    label: 'Last escrow',
    needs: 'The latest escrow deposit per TLD on the TLD list, without one request per TLD.',
  },
  'registrar-standing': {
    label: 'Standing',
    needs: 'Registrar accounts: a balance and a hold state per registrar.',
  },
  'epp-credit': {
    label: 'EPP credit',
    needs: 'Registrar accounts: a balance per registrar.',
  },
  'last-epp': {
    label: 'Last EPP',
    needs: 'The last EPP login per registrar on the registrar list. It exists per credential today.',
  },
} as const satisfies Record<string, NotBuiltYetEntry>;

export type NotBuiltYetId = keyof typeof NOT_BUILT_YET;
