/**
 * What each figure on the overview means, in the words shown when it is
 * pressed. Kept beside the page so a change to how a number is counted and a
 * change to how it is described are one edit.
 */

export type MetricId =
  | 'dum'
  | 'net-adds'
  | 'net-revenue'
  | 'renewal-rate'
  | 'registrations'
  | 'deletions'
  | 'premium-revenue'
  | 'active-registrars';

export const METRIC_DEFINITIONS: Record<MetricId, { label: string; definition: string }> = {
  dum: {
    label: 'Domains under management',
    definition:
      'Every domain that existed when the period closed, including those in redemption or pending delete. A domain leaves the count when it is purged.',
  },
  'net-adds': {
    label: 'Net adds',
    definition: 'New registrations minus domains deleted over the period.',
  },
  'net-revenue': {
    label: 'Net transaction revenue',
    definition: 'What registrations, renewals, transfers and restores were billed, net of refunds.',
  },
  'renewal-rate': {
    label: 'Renewal rate',
    definition: 'Of the domains that came up for renewal in the period, the share that renewed.',
  },
  registrations: {
    label: 'New registrations',
    definition:
      'Domains created in the period, whether or not they still exist. A domain registered and deleted inside the period counts here and under domains deleted.',
  },
  deletions: {
    label: 'Domains deleted',
    definition:
      'Domains purged in the period. A domain in redemption or pending delete is not counted until it is purged.',
  },
  'premium-revenue': {
    label: 'Premium revenue',
    definition: 'The part of transaction revenue that came from premium names.',
  },
  'active-registrars': {
    label: 'Active registrars',
    definition: 'Registrars sponsoring at least one domain when the period closed.',
  },
};
