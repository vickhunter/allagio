import assert from 'node:assert/strict';
import test from 'node:test';
import { SKIP, run } from '../../../docs/protocol/conformance/probe.mjs';

// CI does not set ORP_CONFORMANCE_LIVE, so this does not call allagio.dev there.
test('https://allagio.dev is read-only', {
  skip: process.env.ORP_CONFORMANCE_LIVE !== '1',
  timeout: 60000,
}, async () => {
  let report;
  let lastError;
  for (let attempt = 0; attempt < 2; attempt += 1) {
    try {
      report = await run('https://allagio.dev');
      lastError = undefined;
      break;
    } catch (error) {
      lastError = error;
    }
  }
  if (lastError) throw lastError;
  assert.equal(report.allowWrites, false);
  for (const row of report.checks) {
    if (row.id === 'L1-POLICIES') continue;
    assert.equal(row.result, SKIP, row.id);
  }
});
