import { describe, expect, it } from 'vitest';
import { WORKSPACES, isViewActive, workspaceForPath } from '../workspaces';

const admin = WORKSPACES.find((w) => w.id === 'admin')!;
const operator = WORKSPACES.find((w) => w.id === 'operator')!;
const view = (ws: typeof admin, href: string) => ws.views.find((v) => v.href === href)!;

describe('workspaceForPath', () => {
  it.each(['/portfolio', '/portfolio/tlds', '/portfolio/registrars'])(
    'puts %s in the operator workspace',
    (path) => {
      expect(workspaceForPath(path).id).toBe('operator');
    }
  );

  it.each(['/', '/tlds', '/registrars/abc', '/escrow/keys', '/docs'])(
    'puts %s in the admin workspace',
    (path) => {
      expect(workspaceForPath(path).id).toBe('admin');
    }
  );

  it('does not mistake a path that merely starts with the same letters', () => {
    expect(workspaceForPath('/portfolio-report').id).toBe('admin');
  });
});

describe('isViewActive', () => {
  it('lights the home view only on the home page itself', () => {
    expect(isViewActive(view(admin, '/'), admin, '/')).toBe(true);
    expect(isViewActive(view(admin, '/'), admin, '/tlds')).toBe(false);
    expect(isViewActive(view(operator, '/portfolio'), operator, '/portfolio')).toBe(true);
    expect(isViewActive(view(operator, '/portfolio'), operator, '/portfolio/tlds')).toBe(false);
  });

  it('lights a view for the pages beneath it', () => {
    expect(isViewActive(view(admin, '/tlds'), admin, '/tlds/example/edit')).toBe(true);
    expect(isViewActive(view(operator, '/portfolio/tlds'), operator, '/portfolio/tlds')).toBe(true);
  });

  it('counts registrar family pages as Registrars', () => {
    const registrars = view(admin, '/registrars');
    expect(isViewActive(registrars, admin, '/registrar-families/acme')).toBe(true);
    expect(isViewActive(registrars, admin, '/new-registrar-family')).toBe(true);
  });

  it('does not light a view for a sibling path with the same prefix', () => {
    expect(isViewActive(view(admin, '/registrars'), admin, '/registrars-report')).toBe(false);
  });
});

describe('WORKSPACES', () => {
  it('keeps every admin page reachable', () => {
    expect(admin.views.map((v) => v.href)).toEqual([
      '/',
      '/registry-operators',
      '/tlds',
      '/registrars',
      '/domains',
      '/contacts',
      '/hosts',
      '/epp',
      '/lifecycle-policies',
      '/reference',
      '/settings',
      '/nndns',
      '/workflows',
      '/escrow/validations',
      '/escrow/keys',
      '/escrow/synthetic',
      '/docs',
    ]);
  });

  it('names the registrar workspace without offering it', () => {
    const registrar = WORKSPACES.find((w) => w.id === 'registrar')!;
    expect(registrar.comingSoon).toBe(true);
    expect(registrar.views).toEqual([]);
  });
});
