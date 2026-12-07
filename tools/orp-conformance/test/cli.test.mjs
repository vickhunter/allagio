import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { SKIP, isLoopback, run } from '../../../docs/protocol/conformance/probe.mjs';
import { parseTap } from '../local.mjs';
import { boot } from '../../../docs/protocol/conformance/test/helpers.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const cli = join(here, '..', 'cli.mjs');
const repo = join(here, '..', '..', '..');

function runCli(args) {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [cli, ...args], { cwd: repo });
    let stdout = '';
    let stderr = '';
    child.stdout.on('data', (chunk) => { stdout += chunk; });
    child.stderr.on('data', (chunk) => { stderr += chunk; });
    child.on('error', reject);
    child.on('close', (code) => resolve({ code, stdout, stderr }));
  });
}

function listen(handler) {
  return new Promise((resolve) => {
    const server = createServer(handler);
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address();
      resolve({ server, origin: `http://127.0.0.1:${port}` });
    });
  });
}

test('loopback is the only host that may receive writes', () => {
  assert.equal(isLoopback('http://127.0.0.1:8080'), true);
  assert.equal(isLoopback('http://localhost/orp'), true);
  assert.equal(isLoopback('http://[::1]:9'), true);
  assert.equal(isLoopback('https://allagio.dev'), false);
  assert.equal(isLoopback('http://10.0.0.8:8080'), false);
  assert.equal(isLoopback('not a url'), false);
});

test('a non-loopback policy does not post, even to a loopback socket', async () => {
  const hits = [];
  const { server, origin } = await listen((req, res) => {
    hits.push(`${req.method} ${req.url}`);
    res.writeHead(200, {
      'content-type': 'application/json',
      'access-control-allow-origin': '*',
    });
    res.end(JSON.stringify({
      orp: ['0.4', '0.3'],
      host: 'orp:ref.example/host',
    }));
  });
  try {
    const report = await run(origin, { allowWrites: false });
    assert.equal(report.allowWrites, false);
    assert.deepEqual(hits, ['GET /.well-known/orp.json']);
    assert.equal(report.checks.find((row) => row.id === 'L0-SCHEMA').result, SKIP);
    assert.equal(report.checks.find((row) => row.id === 'L3-PAYOUT').result, SKIP);
    assert.equal(report.level, 'none');
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});

test('tap rows keep a failed check and its message', () => {
  const parsed = parseTap(`# Subtest: L0-SCHEMA
ok 1 - L0-SCHEMA
# Subtest: L0-HASH
not ok 2 - L0-HASH
  ---
  error: |-
    Expected values to be strictly equal:

    1 !== 2
  code: 'ERR_ASSERTION'
`);
  assert.equal(parsed.get('L0-SCHEMA').result, 'pass');
  assert.equal(parsed.get('L0-HASH').result, 'fail');
  assert.match(parsed.get('L0-HASH').detail, /1 !== 2/);
});

test('the command against the local reference host runs every L0-L3 check', { timeout: 180000 }, async () => {
  const report = await runCli(['--local', '--level', 'L3']);
  assert.equal(report.code, 0, report.stderr + report.stdout);
  assert.match(report.stdout, /L0-SCHEMA\s+L0\s+pass/);
  assert.match(report.stdout, /L1-POLICIES\s+L1\s+pass/);
  assert.match(report.stdout, /L2-RECHECK\s+L2\s+pass/);
  assert.match(report.stdout, /L3-PAYOUT\s+L3\s+pass/);
  assert.match(report.stdout, /level reached\s+L3/);
  assert.equal(report.stdout.includes('fail'), false, report.stdout);
});

test('the command against the reference host prints the level table', { timeout: 180000 }, async () => {
  const host = await boot();
  try {
    const below = await runCli([host.origin, '--level', 'L2']);
    assert.match(below.stdout, /L0-SCHEMA\s+L0\s+pass/);
    assert.match(below.stdout, /L1-POLICIES\s+L1\s+pass/);
    assert.match(below.stdout, /L2-RECHECK\s+L2\s+skipped \(needs auth\/test host\)/);
    assert.match(below.stdout, /L3-PAYOUT\s+L3\s+skipped \(needs auth\/test host\)/);
    assert.match(below.stdout, /level reached\s+L1/);
    assert.equal(below.code, 1, below.stderr + below.stdout);

    const met = await runCli([host.origin, '--level', 'L0']);
    assert.match(met.stdout, /level reached\s+L1/);
    assert.equal(met.code, 0, met.stderr + met.stdout);
  } finally {
    await host.close();
  }
});
