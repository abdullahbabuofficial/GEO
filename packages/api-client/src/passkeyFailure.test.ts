import assert from 'node:assert/strict';
import { test } from 'node:test';
import { CEREMONY_RATE_LIMIT_MESSAGE, ceremonyRateLimitMessage } from './passkeyFailure.ts';

test('a 429 rate_limited ceremony maps to a retry message', () => {
  const err = { status: 429, code: 'rate_limited', message: 'too many ceremonies' };
  assert.equal(ceremonyRateLimitMessage(err), CEREMONY_RATE_LIMIT_MESSAGE);
  assert.equal(CEREMONY_RATE_LIMIT_MESSAGE, 'Too many attempts. Wait a moment and try again.');
});

test('status 429 without the code still asks the owner to retry', () => {
  assert.equal(
    ceremonyRateLimitMessage({ status: 429, code: 'http_error', message: 'Too Many Requests' }),
    CEREMONY_RATE_LIMIT_MESSAGE,
  );
});

test('other API errors are left for the page to describe', () => {
  assert.equal(ceremonyRateLimitMessage({ status: 401, code: 'unauthorized', message: 'no' }), undefined);
  assert.equal(ceremonyRateLimitMessage(new Error('cancelled')), undefined);
});
