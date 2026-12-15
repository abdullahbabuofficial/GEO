import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createApiClient } from './index.ts';

type Posted = { url: string; json: Record<string, unknown> };

function clientCapturing(posted: Posted[]) {
  return createApiClient({
    fetch: async (input, init) => {
      posted.push({
        url: String(input),
        json: JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>,
      });
      return new Response(
        JSON.stringify({
          sessionId: 'session-1',
          expiresAt: '2026-12-15T00:00:00Z',
          stepUp: false,
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      );
    },
  });
}

test('loginFinish serializes the assertion and omits the scaffold id', async () => {
  const posted: Posted[] = [];
  const api = clientCapturing(posted);
  await api.auth.loginFinish({
    ceremonyId: 'ceremony-1',
    credentialId: 'scaffold',
    assertion: {
      id: 'cred+id=',
      rawId: 'raw/id=',
      type: 'public-key',
      scaffold: true,
      response: {
        clientDataJSON: 'client+data=',
        authenticatorData: 'auth+data=',
        signature: 'sig/nature=',
        userHandle: 'user+handle=',
      },
    },
  });

  assert.equal(posted.length, 1);
  assert.equal(posted[0]?.url, '/api/v1/auth/login/verify');
  const body = posted[0]?.json ?? {};
  assert.equal(body.ceremonyId, 'ceremony-1');
  assert.equal(body.credentialId, undefined);
  assert.equal('scaffold' in body, false);

  const assertion = body.assertion as Record<string, string>;
  assert.equal(assertion.id, 'cred-id');
  assert.equal(assertion.rawId, 'raw_id');
  assert.equal(assertion.type, 'public-key');
  assert.equal(assertion.clientDataJSON, 'client-data');
  assert.equal(assertion.authenticatorData, 'auth-data');
  assert.equal(assertion.signature, 'sig_nature');
  assert.equal(assertion.userHandle, 'user-handle');
  assert.equal('scaffold' in assertion, false);
  assert.equal(JSON.stringify(body).includes('scaffold'), false);
});

test('loginFinish does not invent a scaffold credential when the assertion has no signature', async () => {
  const posted: Posted[] = [];
  const api = clientCapturing(posted);
  await api.auth.loginFinish({
    ceremonyId: 'ceremony-2',
    credentialId: 'scaffold',
    assertion: { scaffold: true, type: 'public-key' },
  });

  const body = posted[0]?.json ?? {};
  assert.equal(body.ceremonyId, 'ceremony-2');
  assert.equal(body.assertion, undefined);
  assert.equal(body.credentialId, undefined);
  assert.equal(JSON.stringify(body).includes('scaffold'), false);
});
