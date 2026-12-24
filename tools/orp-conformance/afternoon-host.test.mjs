import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const example = join(root, 'examples', 'orp-host-min', 'host.mjs');
const command = 'node examples/orp-host-min/host.mjs';

test('fresh clone, one command, host starts', async () => {
  const names = readdirSync(join(root, 'examples', 'orp-host-min'));
  assert.deepEqual(names, ['host.mjs']);
  const source = readFileSync(example, 'utf8');
  const lines = source.split('\n');
  if (lines.at(-1) === '') lines.pop();
  assert.ok(lines.length <= 300, `example is ${lines.length} lines`);
  assert.ok(source.includes(`//   ${command}`));
  const { child, origin } = await startHost();
  try {
    const res = await fetch(`${origin}/.well-known/orp.json`);
    assert.equal(res.status, 200);
    const doc = await res.json();
    assert.deepEqual(doc.orp, ['0.4', '0.3']);
    assert.equal(doc.endpoint, `${origin}/orp`);
  } finally {
    child.kill();
  }
});

test('conformance L0 and L1 pass', async () => {
  const { child, origin } = await startHost();
  try {
    for (const level of ['L0', 'L1']) {
      const result = spawnSync('npx', ['--yes', './tools/orp-conformance', origin, '--level', level], {
        cwd: root,
        encoding: 'utf8',
        timeout: 180000,
      });
      assert.equal(result.status, 0, `${level}\n${result.stdout}\n${result.stderr}`);
      assert.match(result.stdout, /level reached\s+L1|level reached\s+L2|level reached\s+L3/);
    }
  } finally {
    child.kill();
  }
});

function startHost() {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, ['examples/orp-host-min/host.mjs'], {
      cwd: root,
      env: { ...process.env, PORT: '0' },
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    let out = '';
    let err = '';
    const timer = setTimeout(() => {
      child.kill();
      reject(new Error(`host did not start\n${out}\n${err}`));
    }, 120000);
    child.stdout.on('data', (chunk) => {
      out += chunk;
      const origin = out.split('\n').map((line) => line.trim()).find((line) => line.startsWith('http://127.0.0.1:'));
      if (!origin) return;
      clearTimeout(timer);
      resolve({ child, origin });
    });
    child.stderr.on('data', (chunk) => {
      err += chunk;
    });
    child.on('exit', (code) => {
      clearTimeout(timer);
      reject(new Error(`host exited ${code}\n${out}\n${err}`));
    });
  });
}
