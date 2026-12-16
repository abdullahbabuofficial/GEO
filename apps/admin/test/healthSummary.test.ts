import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import { summarizeServiceHealth } from '../src/lib/healthSummary.ts';

describe('summarizeServiceHealth', () => {
  test('all-ok probes override a contradictory degraded aggregate', () => {
    const summary = summarizeServiceHealth('degraded', [
      { name: 'postgres', status: 'ok' },
      { name: 'redis', status: 'ok' },
      { name: 'camara-upstream', status: 'ok', detail: 'simulator' },
    ]);
    assert.equal(summary.status, 'ok');
    assert.equal(summary.detail, '3/3 probes ok');
    assert.equal(summary.okCount, 3);
    assert.equal(summary.total, 3);
  });

  test('a non-ok probe keeps degraded and names the reason', () => {
    const summary = summarizeServiceHealth('degraded', [
      { name: 'postgres', status: 'ok' },
      { name: 'redis', status: 'ok' },
      { name: 'camara-bridge', status: 'degraded', detail: 'Elevated latency' },
      { name: 'camara-upstream', status: 'ok' },
    ]);
    assert.equal(summary.status, 'degraded');
    assert.equal(summary.okCount, 3);
    assert.equal(summary.total, 4);
    assert.equal(summary.detail, '3/4 probes ok · camara-bridge: Elevated latency');
  });

  test('any down probe wins over a degraded aggregate', () => {
    const summary = summarizeServiceHealth('degraded', [
      { name: 'postgres', status: 'down', detail: 'database unavailable' },
      { name: 'redis', status: 'degraded' },
    ]);
    assert.equal(summary.status, 'down');
    assert.match(summary.detail, /postgres: database unavailable/);
    assert.match(summary.detail, /redis degraded/);
  });

  test('an aggregate with no probes says that no probes were reported', () => {
    const summary = summarizeServiceHealth('degraded', []);
    assert.equal(summary.status, 'degraded');
    assert.equal(summary.detail, 'No probes reported');
  });
});
