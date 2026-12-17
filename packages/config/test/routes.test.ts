import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import {
  isAdminDestination,
  locationReturnPath,
  resolveAdminURL,
  resolvePostAuthDestination,
  resolvePublicLoginURL,
  resolvePublicSetupURL,
  safeReturnPath,
} from '../src/routes.ts';

describe('@geo/config route resolution and return-path validation', () => {
  test('safeReturnPath allows internal /app and /admin paths and blocks open redirects', () => {
    assert.equal(safeReturnPath('/admin'), '/admin');
    assert.equal(safeReturnPath('/admin/audit?cursor=50'), '/admin/audit?cursor=50');
    assert.equal(safeReturnPath('/app/devices?tab=live'), '/app/devices?tab=live');

    assert.equal(safeReturnPath('https://evil.example/admin'), null);
    assert.equal(safeReturnPath('//evil.example/admin'), null);
    assert.equal(safeReturnPath('/\\evil.example'), null);
    assert.equal(safeReturnPath('/login'), null);
    assert.equal(safeReturnPath('/setup'), null);
    assert.equal(safeReturnPath('javascript:alert(1)'), null);
    assert.equal(safeReturnPath(''), null);
  });

  test('resolvePublicLoginURL and resolvePublicSetupURL preserve safe next and reason parameters', () => {
    assert.equal(resolvePublicLoginURL(), '/login');
    assert.equal(
      resolvePublicLoginURL({ next: '/admin/metrics', reason: 'expired' }),
      '/login?next=%2Fadmin%2Fmetrics&reason=expired',
    );
    assert.equal(resolvePublicLoginURL('https://evil.example'), '/login');
    assert.equal(resolvePublicSetupURL('/admin/'), '/setup?next=%2Fadmin%2F');
  });

  test('resolveAdminURL and resolvePostAuthDestination route /admin and /app targets safely', () => {
    assert.equal(resolveAdminURL(), '/admin/');
    assert.equal(resolveAdminURL('/admin?tab=health'), '/admin/?tab=health');
    assert.equal(resolveAdminURL('/admin/health'), '/admin/health');
    assert.equal(resolvePostAuthDestination('/admin/config'), '/admin/config');
    assert.equal(resolvePostAuthDestination('/admin?tab=health'), '/admin/?tab=health');
    assert.equal(resolvePostAuthDestination('/admin#audit'), '/admin/#audit');
    assert.equal(resolvePostAuthDestination('/app/security?rebind=1'), '/app/security?rebind=1');
    assert.equal(resolvePostAuthDestination('//evil.example'), '/app');
    assert.equal(
      resolvePostAuthDestination('/admin/audit?cursor=20#row-3'),
      '/admin/audit?cursor=20#row-3',
    );
    assert.equal(
      resolvePostAuthDestination('/admin/users?filter=x#row-3'),
      '/admin/users?filter=x#row-3',
    );

    const prevWindow = (globalThis as { window?: unknown }).window;
    (globalThis as { window?: unknown }).window = {
      location: { protocol: 'http:', hostname: 'localhost', port: '5173' },
    };
    try {
      assert.equal(
        resolvePostAuthDestination('/admin?tab=health'),
        'http://localhost:5175/admin?tab=health',
      );
      assert.equal(
        resolvePostAuthDestination('/admin#audit'),
        'http://localhost:5175/admin#audit',
      );
      assert.equal(
        resolvePostAuthDestination('/app?tab=map'),
        'http://localhost:5174/app?tab=map',
      );
    } finally {
      if (prevWindow === undefined) {
        delete (globalThis as { window?: unknown }).window;
      } else {
        (globalThis as { window?: unknown }).window = prevWindow;
      }
    }
  });

  test('locationReturnPath keeps query and hash and round-trips through sign-in next', () => {
    const target = locationReturnPath({
      pathname: '/admin/audit',
      search: '?cursor=20',
      hash: '#row-3',
    });
    assert.equal(target, '/admin/audit?cursor=20#row-3');
    const login = resolvePublicLoginURL({ next: target, reason: 'expired' });
    const next = new URL(login, 'https://geo.local').searchParams.get('next');
    assert.equal(next, '/admin/audit?cursor=20#row-3');
    assert.equal(resolvePostAuthDestination(next), '/admin/audit?cursor=20#row-3');
    assert.equal(isAdminDestination(resolvePostAuthDestination(next)), true);
  });

  test('isAdminDestination uses the parsed pathname, including query-only and hash-only /admin', () => {
    assert.equal(isAdminDestination(resolvePostAuthDestination('/admin?filter=x#row-3')), true);
    assert.equal(isAdminDestination(resolvePostAuthDestination('/admin#row-3')), true);
    assert.equal(isAdminDestination(resolvePostAuthDestination('/admin/audit?cursor=20#row-3')), true);
    assert.equal(isAdminDestination(resolvePostAuthDestination('/app/map?tab=live#device-1')), false);
    assert.equal(isAdminDestination(resolvePostAuthDestination('//evil.example')), false);
    assert.equal(isAdminDestination('/admin.evil.com'), false);
  });

  test('open redirects and encoded variants fall back to the user app', () => {
    for (const sample of [
      'https://evil.com/admin',
      '//evil.com',
      '///evil.com',
      '/\\evil.com',
      'javascript:alert(1)',
      'JavaScript:alert(1)',
      '/javascript:alert(1)',
      'javascript%3Aalert(1)',
      '/%2F%2Fevil.com',
      '/%5C%5Cevil.com',
      '/%252F%252Fevil.com',
      '/.//evil.com',
      '/admin/%2e%2e/%2e%2e/%2f%2fevil.com',
      '/login',
      '/setup',
    ]) {
      assert.equal(safeReturnPath(sample), null, sample);
      assert.equal(resolvePostAuthDestination(sample), '/app', sample);
    }
  });
});
