import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import {
  ApiClientError,
  createApiClient,
  extractConsentPurpose,
  extractLiveCoordinates,
  isConsentDenied,
  isOfflineError,
  isServiceUnavailable,
  isSetupRequiredError,
  parseLiveSocketMessage,
  readCsrfCookie,
  resolveLiveWebSocketURL,
  type AdminBackupsResponse,
  type AdminCarrierEvent,
  type AdminCarriers,
  type AdminConfigResponse,
  type AdminHealth,
  type AdminHealthComponent,
  type AdminMetrics,
  type AdminSubscription,
  type WebAuthnAssertionPayload,
} from '../src/index.ts';

type RecordedCall = {
  url: string;
  method: string;
  headers: Headers;
  credentials: RequestCredentials | undefined;
  body: string | undefined;
};

function makeStubFetch(
  responseBody: unknown = { ok: true },
  status = 200,
): { stubFetch: typeof fetch; calls: RecordedCall[] } {
  const calls: RecordedCall[] = [];
  const stubFetch: typeof fetch = async (input, init) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
    const headers = new Headers(init?.headers);
    calls.push({
      url,
      method: (init?.method ?? 'GET').toUpperCase(),
      headers,
      credentials: init?.credentials,
      body: typeof init?.body === 'string' ? init.body : undefined,
    });
    if (status === 204) {
      return new Response(null, { status: 204 });
    }
    return new Response(JSON.stringify(responseBody), {
      status,
      headers: { 'Content-Type': 'application/json' },
    });
  };
  return { stubFetch, calls };
}

const SAMPLE_ASSERTION: WebAuthnAssertionPayload = {
  id: 'cred-sample-123',
  rawId: 'Y3JlZC1zYW1wbGUtMTIz',
  type: 'public-key',
  response: {
    clientDataJSON: 'eyJ0eXBlIjoid2ViYXV0aG4uZ2V0In0',
    authenticatorData: 'dGVzdC1hdXRoLWRhdGE',
    signature: 'dGVzdC1zaWduYXR1cmU',
    userHandle: 'b3duZXItMQ',
  },
};

describe('UXP-02 loginFinish passkey assertion serialization', () => {
  test('serializes { ceremonyId, assertion } and never sends scaffold fields', async () => {
    const { stubFetch, calls } = makeStubFetch({
      sessionId: 'sess-1',
      expiresAt: '2026-12-16T00:00:00Z',
      stepUp: false,
    });
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-login-token',
    });

    const result = await client.auth.loginFinish({
      ceremonyId: 'cer-42',
      assertion: SAMPLE_ASSERTION,
    });

    assert.equal(result.sessionId, 'sess-1');
    assert.equal(calls.length, 1);
    const call = calls[0];
    assert.equal(call.url, '/api/v1/auth/login/verify');
    assert.equal(call.method, 'POST');
    assert.equal(call.headers.get('X-CSRF-Token'), 'csrf-login-token');
    assert.ok(call.body);
    assert.equal(call.body.includes('scaffold'), false);

    const parsed = JSON.parse(call.body) as Record<string, unknown>;
    assert.deepEqual(parsed, {
      ceremonyId: 'cer-42',
      assertion: SAMPLE_ASSERTION,
    });
    assert.equal('credentialId' in parsed, false);
    assert.equal('scaffold' in parsed, false);
  });

  test('includes optional sessionId for step-up verification while preserving assertion', async () => {
    const { stubFetch, calls } = makeStubFetch({
      sessionId: 'sess-existing',
      expiresAt: '2026-12-16T00:00:00Z',
      stepUp: true,
    });
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-step-up',
    });

    const result = await client.auth.loginFinish({
      ceremonyId: 'cer-step-up',
      assertion: SAMPLE_ASSERTION,
      sessionId: 'sess-existing',
    });

    assert.equal(result.stepUp, true);
    const parsed = JSON.parse(calls[0].body ?? '{}') as Record<string, unknown>;
    assert.deepEqual(parsed, {
      ceremonyId: 'cer-step-up',
      assertion: SAMPLE_ASSERTION,
      sessionId: 'sess-existing',
    });
    assert.equal((calls[0].body ?? '').includes('scaffold'), false);
  });
});

describe('UXP-08 CSRF header coverage across mutating methods', () => {
  type MutationCase = {
    name: string;
    expectedMethod: string;
    expectedPath: string;
    invoke: (client: ReturnType<typeof createApiClient>) => Promise<unknown>;
  };

  const mutationCases: MutationCase[] = [
    {
      name: 'devices.enrollConfirm',
      expectedMethod: 'POST',
      expectedPath: '/api/v1/devices/enroll/confirm',
      invoke: (c) => c.devices.enrollConfirm({ enrollment_token: 'enr-tok-1' }),
    },
    {
      name: 'auth.logout',
      expectedMethod: 'POST',
      expectedPath: '/api/v1/auth/logout',
      invoke: (c) => c.auth.logout(),
    },
    {
      name: 'auth.clearStepUp',
      expectedMethod: 'POST',
      expectedPath: '/api/v1/auth/step-up/clear',
      invoke: (c) => c.auth.clearStepUp(),
    },
    {
      name: 'consents.revoke',
      expectedMethod: 'DELETE',
      expectedPath: '/api/v1/consents/live_tracking',
      invoke: (c) => c.consents.revoke('live_tracking'),
    },
    {
      name: 'geofences.create',
      expectedMethod: 'POST',
      expectedPath: '/api/v1/geofences',
      invoke: (c) =>
        c.geofences.create({
          name: 'Home',
          geometry: { type: 'Polygon', coordinates: [[[0, 0], [0, 1], [1, 1], [0, 0]]] },
          triggers: ['enter', 'exit'],
          enabled: true,
        }),
    },
    {
      name: 'devices.enrollStart',
      expectedMethod: 'POST',
      expectedPath: '/api/v1/devices/enroll/start',
      invoke: (c) => c.devices.enrollStart({ label: 'Pixel', platform: 'android' }),
    },
    {
      name: 'consents.upsert',
      expectedMethod: 'PUT',
      expectedPath: '/api/v1/consents',
      invoke: (c) =>
        c.consents.upsert({ purpose: 'live_tracking', granted: true, version: 'v1' }),
    },
    {
      name: 'auth.updateProfile',
      expectedMethod: 'PATCH',
      expectedPath: '/api/v1/auth/me',
      invoke: (c) => c.auth.updateProfile({ display_name: 'Owner' }),
    },
  ];

  test('attaches X-CSRF-Token when getCsrfToken returns a token', async () => {
    for (const tc of mutationCases) {
      const { stubFetch, calls } = makeStubFetch({ ok: true, step_up_active: false });
      const client = createApiClient({
        fetch: stubFetch,
        getCsrfToken: () => 'csrf-double-submit-abc',
      });

      await tc.invoke(client);

      assert.equal(calls.length, 1, `${tc.name} should issue 1 request`);
      assert.equal(calls[0].method, tc.expectedMethod, `${tc.name} method`);
      assert.equal(calls[0].url, tc.expectedPath, `${tc.name} path`);
      assert.equal(calls[0].credentials, 'include', `${tc.name} credentials`);
      assert.equal(
        calls[0].headers.get('X-CSRF-Token'),
        'csrf-double-submit-abc',
        `${tc.name} must send X-CSRF-Token`,
      );
    }
  });

  test('never invents X-CSRF-Token when getCsrfToken returns undefined', async () => {
    for (const tc of mutationCases) {
      const { stubFetch, calls } = makeStubFetch({ ok: true, step_up_active: false });
      const client = createApiClient({
        fetch: stubFetch,
        getCsrfToken: () => undefined,
      });

      await tc.invoke(client);

      assert.equal(calls.length, 1, `${tc.name} should issue 1 request`);
      assert.equal(
        calls[0].headers.has('X-CSRF-Token'),
        false,
        `${tc.name} must NOT invent X-CSRF-Token when cookie is absent`,
      );
    }
  });

  test('GET requests do not attach X-CSRF-Token', async () => {
    const { stubFetch, calls } = makeStubFetch({
      status: 'ok',
      checked_at: '2026-12-15T08:00:00Z',
      components: [],
    });
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-token-present',
    });

    await client.admin.health();
    assert.equal(calls.length, 1);
    assert.equal(calls[0].method, 'GET');
    assert.equal(calls[0].headers.has('X-CSRF-Token'), false);
  });

  test('readCsrfCookie prefers __Host-geo_csrf over geo_csrf and handles empty fallback', () => {
    const g = globalThis as unknown as { document?: { cookie: string } };
    const prevDoc = g.document;
    try {
      g.document = { cookie: 'geo_csrf=dev-tok; __Host-geo_csrf=prod-tok' };
      assert.equal(readCsrfCookie(), 'prod-tok');

      g.document = { cookie: '__Host-geo_csrf=; geo_csrf=dev-fallback' };
      assert.equal(readCsrfCookie(), 'dev-fallback');

      g.document = { cookie: 'other=value' };
      assert.equal(readCsrfCookie(), undefined);
    } finally {
      if (prevDoc === undefined) {
        delete g.document;
      } else {
        g.document = prevDoc;
      }
    }
  });
});

describe('UXP-21 & WP-13 step-up clear and admin health fields', () => {
  test('auth.clearStepUp posts to /api/v1/auth/step-up/clear and returns { ok, step_up_active }', async () => {
    const { stubFetch, calls } = makeStubFetch({ ok: true, step_up_active: false });
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-clear',
    });

    const res = await client.auth.clearStepUp();
    assert.deepEqual(res, { ok: true, step_up_active: false });
    assert.equal(calls[0].url, '/api/v1/auth/step-up/clear');
    assert.equal(calls[0].method, 'POST');
    assert.equal(calls[0].headers.get('X-CSRF-Token'), 'csrf-clear');
  });

  test('admin.health preserves additive AdminHealthComponent fields (latency_ms, checked_at, simulated, detail)', async () => {
    const component: AdminHealthComponent = {
      name: 'camara-upstream',
      status: 'degraded',
      latency_ms: 42,
      checked_at: '2026-12-15T08:30:00Z',
      simulated: true,
      detail: 'simulator mode active',
    };
    const payload: AdminHealth = {
      status: 'degraded',
      checked_at: '2026-12-15T08:30:00Z',
      components: [component],
      version: '0.1.0',
    };
    const { stubFetch } = makeStubFetch(payload);
    const client = createApiClient({ fetch: stubFetch });

    const res = await client.admin.health();
    assert.equal(res.components[0].latency_ms, 42);
    assert.equal(res.components[0].checked_at, '2026-12-15T08:30:00Z');
    assert.equal(res.components[0].simulated, true);
    assert.equal(res.components[0].detail, 'simulator mode active');
  });
});

describe('UXP-09 & UXP-11 error classifiers (consent_denied, 503, offline)', () => {
  test('isConsentDenied detects consent_denied and extractConsentPurpose extracts purpose', () => {
    const withDetails = new ApiClientError(403, 'consent_denied', 'Consent required', {
      details: { purpose: 'trip_recording' },
    });
    assert.equal(isConsentDenied(withDetails), true);
    assert.equal(extractConsentPurpose(withDetails), 'trip_recording');

    const coreApiWire = new ApiClientError(403, 'consent_denied', 'live_tracking consent required', {
      body: { error: { code: 'consent_denied', message: 'live_tracking consent required' } },
    });
    assert.equal(isConsentDenied(coreApiWire), true);
    assert.equal(extractConsentPurpose(coreApiWire), 'live_tracking');

    const genericConsentDenied = new ApiClientError(403, 'consent_denied', 'Consent denied');
    assert.equal(isConsentDenied(genericConsentDenied), true);
    assert.equal(extractConsentPurpose(genericConsentDenied), undefined);

    const stepUpErr = new ApiClientError(403, 'step_up_required', 'Step up required');
    assert.equal(isConsentDenied(stepUpErr), false);
    assert.equal(extractConsentPurpose(stepUpErr), undefined);

    assert.equal(isConsentDenied(new Error('consent_denied')), false);
  });

  test('isServiceUnavailable returns true for 503 and false for status 0', () => {
    const err503 = new ApiClientError(503, 'service_unavailable', 'Postgres down');
    const err503Generic = new ApiClientError(503, 'http_error', 'Service Unavailable');
    const errCodeOnly = new ApiClientError(502, 'service_unavailable', 'Upstream unavailable');
    const errOffline0 = new ApiClientError(0, 'network_error', 'Failed to fetch');
    const errZeroWithCode = new ApiClientError(0, 'service_unavailable', 'Offline');

    assert.equal(isServiceUnavailable(err503), true);
    assert.equal(isServiceUnavailable(err503Generic), true);
    assert.equal(isServiceUnavailable(errCodeOnly), true);
    assert.equal(isServiceUnavailable(errOffline0), false);
    assert.equal(isServiceUnavailable(errZeroWithCode), false);
    assert.equal(isServiceUnavailable(new TypeError('Failed to fetch')), false);
  });

  test('isOfflineError returns true ONLY for status 0 or network TypeError, NEVER for HTTP 503', async () => {
    const errOffline0 = new ApiClientError(0, 'network_error', 'Failed to fetch');
    const err503 = new ApiClientError(503, 'service_unavailable', 'Database unavailable');
    const err500 = new ApiClientError(500, 'internal_error', 'Internal error');

    assert.equal(isOfflineError(errOffline0), true);
    assert.equal(isOfflineError(err503), false);
    assert.equal(isOfflineError(err500), false);

    assert.equal(isOfflineError(new TypeError('Failed to fetch')), true);
    assert.equal(isOfflineError(new TypeError('fetch failed')), true);
    assert.equal(isOfflineError(new TypeError('NetworkError when attempting to fetch resource.')), true);
    assert.equal(isOfflineError(new TypeError('Load failed')), true);
    assert.equal(isOfflineError(new TypeError("Cannot read properties of undefined (reading 'x')")), false);
    assert.equal(isOfflineError(new Error('Failed to fetch')), false);

    // End-to-end through createApiClient: fetch rejection -> offline (true), 503 -> service unavailable (false for offline)
    const offlineClient = createApiClient({
      fetch: async () => {
        throw new TypeError('Failed to fetch');
      },
    });
    await assert.rejects(
      () => offlineClient.auth.me(),
      (err: unknown) => isOfflineError(err) && !isServiceUnavailable(err),
    );

    const unavailableClient = createApiClient({
      fetch: async () =>
        new Response(JSON.stringify({ error: { code: 'service_unavailable', message: 'DB down' } }), {
          status: 503,
          headers: { 'Content-Type': 'application/json' },
        }),
    });
    await assert.rejects(
      () => unavailableClient.auth.me(),
      (err: unknown) => isServiceUnavailable(err) && !isOfflineError(err),
    );

    const liveDown = createApiClient({
      fetch: async () =>
        new Response(
          JSON.stringify({ error: { code: 'service_unavailable', message: 'redis_unavailable' } }),
          { status: 503, headers: { 'Content-Type': 'application/json' } },
        ),
    });
    await assert.rejects(
      () => liveDown.locations.live(),
      (err: unknown) =>
        err instanceof ApiClientError &&
        err.status === 503 &&
        err.code === 'service_unavailable' &&
        err.message === 'redis_unavailable',
    );
  });
});

describe('UXP-10 live WebSocket frame parsing & URL resolution', () => {
  test('parseLiveSocketMessage parses live.hello', () => {
    const frame = parseLiveSocketMessage(
      JSON.stringify({
        type: 'live.hello',
        server_time: '2026-12-15T08:00:00Z',
        ttl_seconds: 90,
        owner_id: 'owner-1',
      }),
    );
    assert.deepEqual(frame, {
      type: 'live.hello',
      server_time: '2026-12-15T08:00:00Z',
      ttl_seconds: 90,
      owner_id: 'owner-1',
    });
  });

  test('parseLiveSocketMessage parses live.update and extracts coordinates', () => {
    const frame = parseLiveSocketMessage(
      JSON.stringify({
        type: 'live.update',
        device_id: 'dev-1',
        event: 'upsert',
        latitude: 23.8103,
        longitude: 90.4125,
        accuracy_m: 12,
        recorded_at: '2026-12-15T08:01:00Z',
      }),
    );
    assert.ok(frame && frame.type === 'live.update');
    assert.equal(frame.device_id, 'dev-1');
    assert.deepEqual(extractLiveCoordinates(frame), {
      latitude: 23.8103,
      longitude: 90.4125,
    });
  });

  test('parseLiveSocketMessage parses alert.event', () => {
    const frame = parseLiveSocketMessage(
      JSON.stringify({
        type: 'alert.event',
        alert_id: 'alt-99',
        kind: 'geofence_enter',
        severity: 'warning',
        title: 'Entered Home',
        device_id: 'dev-1',
        geofence_id: 'geo-1',
        created_at: '2026-12-15T08:02:00Z',
      }),
    );
    assert.ok(frame && frame.type === 'alert.event');
    assert.equal(frame.alert_id, 'alt-99');
    assert.equal(frame.kind, 'geofence_enter');
    assert.equal(frame.severity, 'warning');
    assert.equal(frame.title, 'Entered Home');
  });

  test('parseLiveSocketMessage returns null without throwing on unknown type or malformed frames', () => {
    assert.equal(parseLiveSocketMessage(JSON.stringify({ type: 'future.heartbeat', ts: 1 })), null);
    assert.equal(
      parseLiveSocketMessage({ type: 'unknown.event', device_id: 'dev-1', latitude: 1, longitude: 2 }),
      null,
    );
    assert.equal(
      parseLiveSocketMessage({ type: 42, device_id: 'dev-1', latitude: 1, longitude: 2 }),
      null,
    );
    assert.equal(parseLiveSocketMessage('{not valid json'), null);
    assert.equal(parseLiveSocketMessage(null), null);
    assert.equal(parseLiveSocketMessage(['live.hello']), null);
  });

  test('resolveLiveWebSocketURL never appends dev-live-token', () => {
    const nodeUrl = resolveLiveWebSocketURL();
    assert.equal(nodeUrl, '/ws/v1/live');
    assert.equal(nodeUrl.includes('dev-live-token'), false);

    const g = globalThis as unknown as {
      window?: { location: { protocol: string; host: string } };
    };
    const prevWindow = g.window;
    try {
      g.window = { location: { protocol: 'https:', host: 'sentinel.example.com' } };
      const wssUrl = resolveLiveWebSocketURL('/ws/v1/live');
      assert.equal(wssUrl, 'wss://sentinel.example.com/ws/v1/live');
      assert.equal(wssUrl.includes('dev-live-token'), false);
    } finally {
      if (prevWindow === undefined) {
        delete g.window;
      } else {
        g.window = prevWindow;
      }
    }
  });
});

describe('W4-B live admin endpoints & CSRF mutations', () => {
  test('admin.createSubscription sends POST with X-CSRF-Token and parses 201 AdminSubscription', async () => {
    const created: AdminSubscription = {
      id: 'sub-1',
      device_id: 'dev-1',
      provider: 'simulator',
      external_id: 'ext-1',
      event_type: 'org.camaraproject.geofencing.v0.area-entered',
      status: 'active',
      callback_url: 'https://example.invalid/webhooks/camara',
      simulated: true,
      created_at: '2026-12-15T09:00:00Z',
      updated_at: '2026-12-15T09:00:00Z',
    };
    const { stubFetch, calls } = makeStubFetch(created, 201);
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-admin-test',
    });

    const result = await client.admin.createSubscription({
      device_id: 'dev-1',
      event_type: 'org.camaraproject.geofencing.v0.area-entered',
      callback_url: 'https://example.invalid/webhooks/camara',
    });

    assert.deepEqual(result, created);
    assert.equal(calls.length, 1);
    assert.equal(calls[0].method, 'POST');
    assert.equal(calls[0].url, '/api/v1/admin/subscriptions');
    assert.equal(calls[0].credentials, 'include');
    assert.equal(calls[0].headers.get('X-CSRF-Token'), 'csrf-admin-test');
    assert.ok(calls[0].headers.get('Idempotency-Key'));
    assert.deepEqual(JSON.parse(calls[0].body ?? '{}'), {
      device_id: 'dev-1',
      event_type: 'org.camaraproject.geofencing.v0.area-entered',
      callback_url: 'https://example.invalid/webhooks/camara',
    });
  });

  test('admin.deleteSubscription sends DELETE with X-CSRF-Token and handles 204', async () => {
    const { stubFetch, calls } = makeStubFetch(null, 204);
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-admin-delete',
    });

    const res = await client.admin.deleteSubscription('sub-1');
    assert.equal(res, undefined);
    assert.equal(calls.length, 1);
    assert.equal(calls[0].method, 'DELETE');
    assert.equal(calls[0].url, '/api/v1/admin/subscriptions/sub-1');
    assert.equal(calls[0].credentials, 'include');
    assert.equal(calls[0].headers.get('X-CSRF-Token'), 'csrf-admin-delete');
  });

  test('admin.subscriptions and admin.events parse live contracts cleanly', async () => {
    const sub: AdminSubscription = {
      id: 'sub-2',
      device_id: null,
      provider: 'simulator',
      external_id: null,
      event_type: 'org.camaraproject.geofencing.v0.area-left',
      status: 'active',
      callback_url: null,
      simulated: true,
      created_at: '2026-12-15T09:05:00Z',
    };
    const { stubFetch: subFetch } = makeStubFetch({ subscriptions: [sub] });
    const subClient = createApiClient({ fetch: subFetch });
    const subRes = await subClient.admin.subscriptions();
    assert.deepEqual(subRes.subscriptions, [sub]);

    const evt: AdminCarrierEvent = {
      id: 'ev-row-1',
      event_id: 'evt-1',
      provider: 'simulator',
      event_type: 'org.camaraproject.geofencing.v0.area-entered',
      device_id: 'dev-1',
      simulated: true,
      accepted: false,
      reason: 'consent_denied',
      observed_at: '2026-12-15T09:10:00Z',
      created_at: '2026-12-15T09:10:01Z',
    };
    const { stubFetch: evtFetch, calls: evtCalls } = makeStubFetch({ events: [evt] });
    const evtClient = createApiClient({ fetch: evtFetch });
    const evtRes = await evtClient.admin.events();
    assert.deepEqual(evtRes.events, [evt]);
    assert.equal(evtCalls[0].url, '/api/v1/admin/events');
    assert.equal(evtCalls[0].headers.has('X-CSRF-Token'), false);
  });

  test('admin.metrics, admin.backups, admin.config, and admin.carriers parse cleanly', async () => {
    const metricsPayload: AdminMetrics = {
      window_start: '2026-12-15T08:00:00Z',
      window_end: '2026-12-15T09:00:00Z',
      ingest_points_per_sec: 1.5,
      live_ws_clients: 2,
      live_devices_active: 1,
      enrolled_devices_total: 3,
      active_trips_total: 1,
      alert_rate_per_hour: 4,
      webhook_events_accepted: 10,
      webhook_failures: 0,
      uptime_seconds: 3660,
    };
    const metricsRes = await createApiClient({ fetch: makeStubFetch(metricsPayload).stubFetch }).admin.metrics();
    assert.deepEqual(metricsRes, metricsPayload);

    const backupsPayload: AdminBackupsResponse = {
      backup_dir_configured: true,
      retention_days: 7,
      backups: [
        {
          name: 'geo-2026-12-15.dump.age',
          size_bytes: 1048576,
          modified_at: '2026-12-15T02:00:00Z',
        },
      ],
    };
    const backupsRes = await createApiClient({ fetch: makeStubFetch(backupsPayload).stubFetch }).admin.backups();
    assert.deepEqual(backupsRes, backupsPayload);

    const configPayload: AdminConfigResponse = {
      live_location_ttl_seconds: 90,
      trip_retention_days: 7,
      audit_retention_days: 90,
      backup_retention_days: 7,
      camara_mode: 'simulator',
      field_encryption_configured: false,
      field_encryption_active: false,
      secrets_configured: {
        GEO_OWNER_BOOTSTRAP_TOKEN: true,
        CAMARA_WEBHOOK_SECRET: false,
      },
    };
    const configRes = await createApiClient({ fetch: makeStubFetch(configPayload).stubFetch }).admin.config();
    assert.deepEqual(configRes, configPayload);

    const carriersPayload: AdminCarriers = {
      mode: 'simulator',
      label_policy: 'Simulated vs Provider labeling is mandatory',
      upstream_status: 'ok',
      simulated: true,
      checked_at: '2026-12-15T09:15:00Z',
    };
    const carriersRes = await createApiClient({ fetch: makeStubFetch(carriersPayload).stubFetch }).admin.carriers();
    assert.deepEqual(carriersRes, carriersPayload);
  });

  test('loginFinish forwards step_up flag and preserves step_up_expires_at', async () => {
    const { stubFetch, calls } = makeStubFetch({
      sessionId: 'sess-step',
      expiresAt: '2026-12-16T12:00:00Z',
      stepUp: true,
      step_up_expires_at: '2026-12-16T00:15:00Z',
    });
    const client = createApiClient({
      fetch: stubFetch,
      getCsrfToken: () => 'csrf-step-up',
    });

    const result = await client.auth.loginFinish({
      ceremonyId: 'cer-step-1',
      assertion: SAMPLE_ASSERTION,
      sessionId: 'sess-step',
      step_up: true,
    });

    assert.equal(result.stepUp, true);
    assert.equal(result.step_up_expires_at, '2026-12-16T00:15:00Z');
    const body = JSON.parse(calls[0].body ?? '{}') as Record<string, unknown>;
    assert.equal(body.step_up, true);
    assert.equal(body.sessionId, 'sess-step');
  });

  test('isSetupRequiredError matches 409 setup_required conflict errors only', () => {
    assert.equal(
      isSetupRequiredError(new ApiClientError(409, 'setup_required', 'setup_required')),
      true,
    );
    assert.equal(
      isSetupRequiredError(new ApiClientError(409, 'conflict', 'setup_required')),
      true,
    );
    assert.equal(
      isSetupRequiredError(new ApiClientError(409, 'conflict', 'duplicate_credential')),
      false,
    );
    assert.equal(
      isSetupRequiredError(new ApiClientError(401, 'unauthorized', 'unauthorized')),
      false,
    );
  });
});

