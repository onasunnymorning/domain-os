import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { usePathname } from 'next/navigation';
import { NavRail } from '../NavRail';
import { useShellStore } from '@/lib/stores/useShellStore';
import { usePinsStore } from '@/lib/stores/usePinsStore';

const initialState = useShellStore.getState();

function renderRail(pathname: string, props: Partial<React.ComponentProps<typeof NavRail>> = {}) {
  vi.mocked(usePathname).mockReturnValue(pathname);
  return render(<NavRail onAskAlpaca={vi.fn()} {...props} />);
}

describe('NavRail', () => {
  beforeEach(() => {
    useShellStore.setState(initialState, true);
  });

  it('shows the admin views on an admin page and marks the current one', () => {
    renderRail('/tlds/example');

    const views = screen.getByRole('navigation', { name: 'Admin views' });
    expect(within(views).getAllByRole('link')).toHaveLength(13);
    expect(within(views).getByRole('link', { name: 'TLDs' })).toHaveAttribute('aria-current', 'page');
    expect(within(views).getByRole('link', { name: 'Dashboard' })).not.toHaveAttribute('aria-current');
  });

  it('shows the operator views under /portfolio', () => {
    renderRail('/portfolio/tlds');

    const views = screen.getByRole('navigation', { name: 'Registry Operator views' });
    expect(within(views).getAllByRole('link').map((l) => l.getAttribute('href'))).toEqual([
      '/portfolio',
      '/portfolio/tlds',
      '/portfolio/registrars',
    ]);
    expect(within(views).getByRole('link', { name: 'TLDs' })).toHaveAttribute('aria-current', 'page');
  });

  it('names the current workspace while the switcher is folded', () => {
    renderRail('/portfolio');

    const toggle = screen.getByRole('button', { name: /Workspace/ });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(toggle).toHaveTextContent('Registry Operator');
  });

  it('offers the other workspaces once the switcher is opened, and the registrar one only by name', async () => {
    const user = userEvent.setup();
    renderRail('/');

    await user.click(screen.getByRole('button', { name: /Workspace/ }));

    expect(screen.getByRole('link', { name: 'Registry Operator' })).toHaveAttribute('href', '/portfolio');
    expect(screen.getByRole('link', { name: 'Admin' })).toHaveAttribute('aria-current', 'true');
    expect(screen.queryByRole('link', { name: 'Registrar' })).not.toBeInTheDocument();
    expect(screen.getByText('Registrar')).toHaveAttribute('aria-disabled', 'true');
  });

  it('folds down to icons and keeps every view reachable by name', async () => {
    const user = userEvent.setup();
    renderRail('/');

    await user.click(screen.getByRole('button', { name: 'Collapse' }));

    expect(useShellStore.getState().railCollapsed).toBe(true);
    expect(screen.getByRole('complementary')).toHaveAttribute('data-collapsed', 'true');
    expect(screen.queryByRole('button', { name: /Workspace/ })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Domains' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Expand navigation' }));
    expect(useShellStore.getState().railCollapsed).toBe(false);
  });

  it('stays open inside the mobile sheet even when the rail is folded', () => {
    useShellStore.setState({ railCollapsed: true });
    renderRail('/', { collapsible: false });

    expect(screen.getByRole('complementary')).toHaveAttribute('data-collapsed', 'false');
    expect(screen.queryByRole('button', { name: 'Collapse' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Workspace/ })).toBeInTheDocument();
  });

  it('tells the sheet to close when a view is followed, and opens the assistant', async () => {
    const user = userEvent.setup();
    const onNavigate = vi.fn();
    const onAskAlpaca = vi.fn();
    renderRail('/', { onNavigate, onAskAlpaca });

    await user.click(screen.getByRole('link', { name: 'Domains' }));
    expect(onNavigate).toHaveBeenCalledTimes(1);

    await user.click(screen.getByRole('button', { name: /Ask Alpaca/ }));
    expect(onAskAlpaca).toHaveBeenCalledTimes(1);
  });

  it('shows the pinned section only to the operator', () => {
    const { unmount } = renderRail('/portfolio');
    expect(screen.getByRole('button', { name: 'Pinned' })).toBeInTheDocument();
    unmount();

    renderRail('/');
    expect(screen.queryByRole('button', { name: 'Pinned' })).not.toBeInTheDocument();
  });
});

describe('NavRail in a workspace without staff tools', () => {
  beforeEach(() => {
    useShellStore.setState(initialState, true);
  });

  it('does not offer the assistant when given no way to open it', () => {
    vi.mocked(usePathname).mockReturnValue('/portfolio');
    render(<NavRail />);

    expect(screen.queryByRole('button', { name: /Ask Alpaca/ })).not.toBeInTheDocument();
  });

  it('keeps the brand link inside the workspace', () => {
    vi.mocked(usePathname).mockReturnValue('/portfolio/tlds');
    const { unmount } = render(<NavRail />);
    expect(screen.getByRole('link', { name: 'CO Registry home' })).toHaveAttribute(
      'href',
      '/portfolio'
    );
    unmount();

    vi.mocked(usePathname).mockReturnValue('/tlds');
    render(<NavRail />);
    expect(screen.getByRole('link', { name: 'CO Registry home' })).toHaveAttribute('href', '/');
  });
});

describe('NavRail pinned views', () => {
  beforeEach(() => {
    usePinsStore.setState({ pins: [] });
    useShellStore.setState({
      railCollapsed: false,
      sectionOpen: { workspace: false, views: true, pinned: true },
    });
    vi.mocked(usePathname).mockReturnValue('/portfolio');
  });

  it('lists pins as links to the saved view', () => {
    usePinsStore.setState({
      pins: [{ href: '/portfolio?tld=club&period=90d', label: '.club · Last 90 days' }],
    });
    render(<NavRail />);
    expect(screen.getByRole('link', { name: '.club · Last 90 days' })).toHaveAttribute(
      'href',
      '/portfolio?tld=club&period=90d'
    );
    expect(screen.queryByText(/Pin a view to keep/)).not.toBeInTheDocument();
  });

  it('removes a pin from the rail', async () => {
    usePinsStore.setState({ pins: [{ href: '/portfolio', label: 'All TLDs · Month to date' }] });
    render(<NavRail />);
    await userEvent.click(screen.getByRole('button', { name: 'Unpin All TLDs · Month to date' }));
    expect(usePinsStore.getState().pins).toEqual([]);
    expect(screen.getByText(/Pin a view to keep/)).toBeInTheDocument();
  });
});
