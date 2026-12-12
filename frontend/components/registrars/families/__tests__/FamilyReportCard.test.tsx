import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import { FamilyReportCard, formatShare } from '../FamilyReportCard';
import { FamilyMembersCard } from '../FamilyMembersCard';
import * as hooks from '@/lib/hooks/useEPP';
import * as registrarHooks from '@/lib/hooks/useRegistrars';
import * as tldHooks from '@/lib/hooks/useTLDs';

vi.mock('@/lib/hooks/useTLDs');
vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useEPP', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useEPP')>();
  return { ...actual, useRegistrarFamilyReport: vi.fn() };
});

describe('formatShare', () => {
  it('is a percentage with one decimal, and never rounds a share away', () => {
    expect(formatShare(0)).toBe('0%');
    expect(formatShare(0.5)).toBe('50.0%');
    expect(formatShare(0.12345)).toBe('12.3%');
    expect(formatShare(0.0004)).toBe('<0.1%');
    expect(formatShare(1)).toBe('100.0%');
  });
});

describe('FamilyReportCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(tldHooks.useAllTLDNames).mockReturnValue({ data: ['example'] } as any);
  });

  it('lists every family with its domains and share, then the registrars in no family', () => {
    vi.mocked(hooks.useRegistrarFamilyReport).mockReturnValue({
      isLoading: false,
      error: null,
      data: {
        filter: {},
        domains: 2000,
        families: [
          { family: 'big', members: 1, active_registrars: 1, domains: 1000, share: 0.5 },
          { family: 'acme', display_name: 'Acme Group', members: 3, active_registrars: 2, domains: 600, share: 0.3 },
          { family: 'empty', members: 0, active_registrars: 0, domains: 0, share: 0 },
        ],
        unaffiliated: { active_registrars: 7, domains: 400, share: 0.2 },
      },
    } as any);
    render(<FamilyReportCard />);

    expect(screen.getByText('2,000 domains')).toBeInTheDocument();
    const rows = screen.getAllByRole('row').slice(1);
    expect(rows).toHaveLength(4);
    expect(within(rows[0]).getByRole('link', { name: 'big' })).toHaveAttribute('href', '/registrar-families/big');
    expect(within(rows[1]).getByRole('link', { name: 'Acme Group' })).toHaveAttribute('href', '/registrar-families/acme');
    expect(within(rows[1]).getByText('2 of 3')).toBeInTheDocument();
    expect(within(rows[1]).getByText('600')).toBeInTheDocument();
    expect(within(rows[1]).getByText('30.0%')).toBeInTheDocument();
    expect(within(rows[2]).getByText('0%')).toBeInTheDocument();
    expect(within(rows[2]).getByText('0 of 0')).toBeInTheDocument();
    expect(within(rows[3]).getByText('In no family')).toBeInTheDocument();
    expect(within(rows[3]).getByText('7')).toBeInTheDocument();
    expect(within(rows[3]).getByText('20.0%')).toBeInTheDocument();

    // Every domain until a TLD or period is chosen.
    expect(vi.mocked(hooks.useRegistrarFamilyReport).mock.calls[0][0]).toEqual({});
    expect(screen.getByRole('combobox', { name: 'TLD' })).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Period' })).toBeInTheDocument();
  });

  it('says so when the report cannot be read', () => {
    vi.mocked(hooks.useRegistrarFamilyReport).mockReturnValue({ isLoading: false, error: { response: { data: { error: 'created_after must be an RFC 3339 time' } } }, data: undefined } as any);
    render(<FamilyReportCard />);
    expect(screen.getByText('created_after must be an RFC 3339 time')).toBeInTheDocument();
  });
});

describe('FamilyMembersCard', () => {
  it("lists the family's registrars with their domains, and the total", () => {
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
      isLoading: false,
      error: null,
      data: {
        Data: [
          { ClID: 'rar-a', Name: 'A Registrar', GurID: 10, DomainCount: 1200 },
          { ClID: 'rar-b', Name: 'B Registrar', GurID: 0 },
        ],
      },
    } as any);
    render(<FamilyMembersCard family="acme" />);

    expect(vi.mocked(registrarHooks.useRegistrars).mock.calls[0][0]).toMatchObject({ family_equals: 'acme', sort_by: 'domain_count', sort_order: 'desc' });
    expect(screen.getByText('1,200 domains')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'rar-a' })).toHaveAttribute('href', '/registrars/rar-a');
    const rows = screen.getAllByRole('row').slice(1);
    expect(within(rows[0]).getByText('1,200')).toBeInTheDocument();
    expect(within(rows[1]).getByText('0')).toBeInTheDocument();
    expect(within(rows[1]).getByText('-')).toBeInTheDocument();
  });

  it('says so for a family with no members', () => {
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({ isLoading: false, error: null, data: { Data: [] } } as any);
    render(<FamilyMembersCard family="acme" />);
    expect(screen.getByText('No members yet.')).toBeInTheDocument();
  });
});
