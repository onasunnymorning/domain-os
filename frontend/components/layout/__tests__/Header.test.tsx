import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Header } from '../Header';

vi.mock('@/components/search/GlobalSearch', () => ({
  GlobalSearch: ({ open }: { open: boolean }) => (
    <div data-testid="global-search" data-open={open} />
  ),
}));
vi.mock('@/components/auth/user-menu', () => ({ UserMenu: () => null }));
vi.mock('../ThemeSwitcher', () => ({ ThemeSwitcher: () => null }));

describe('Header', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('offers search and the operations consoles to staff', () => {
    vi.stubEnv('NEXT_PUBLIC_TEMPORAL_UI_URL', 'https://temporal.example');
    vi.stubEnv('NEXT_PUBLIC_STORAGE_UI_URL', 'https://storage.example');
    render(<Header />);

    expect(screen.getByTitle('Temporal UI')).toHaveAttribute('href', 'https://temporal.example');
    expect(screen.getByTitle('Storage Console')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Search' })).toBeInTheDocument();
    expect(screen.getByTestId('global-search')).toBeInTheDocument();
  });

  it('carries none of it without staff tools, and ⌘K does nothing', () => {
    vi.stubEnv('NEXT_PUBLIC_TEMPORAL_UI_URL', 'https://temporal.example');
    vi.stubEnv('NEXT_PUBLIC_STORAGE_UI_URL', 'https://storage.example');
    const addListener = vi.spyOn(document, 'addEventListener');
    render(<Header staffTools={false} />);

    expect(screen.queryByTitle('Temporal UI')).not.toBeInTheDocument();
    expect(screen.queryByTitle('Storage Console')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Search/ })).not.toBeInTheDocument();
    expect(screen.queryByTestId('global-search')).not.toBeInTheDocument();
    expect(addListener.mock.calls.some(([type]) => type === 'keydown')).toBe(false);
    addListener.mockRestore();
  });

  it('shows the menu button only when there is a menu to open', () => {
    const { unmount } = render(<Header onMenuClick={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Open navigation' })).toBeInTheDocument();
    unmount();

    render(<Header />);
    expect(screen.queryByRole('button', { name: 'Open navigation' })).not.toBeInTheDocument();
  });
});
