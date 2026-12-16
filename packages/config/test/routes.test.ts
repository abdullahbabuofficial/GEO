import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import {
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
});
