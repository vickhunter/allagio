import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const cliRoot = fileURLToPath(new URL('..', import.meta.url));

function speak(child) {
  let buf = '';
  const pending = new Map();
  child.stdout.on('data', (chunk) => {
    buf += chunk.toString('utf8');
    let nl = buf.indexOf('\n');
    while (nl >= 0) {
      const line = buf.slice(0, nl).trim();
      buf = buf.slice(nl + 1);
      nl = buf.indexOf('\n');
      if (!line.startsWith('{')) continue;
      const msg = JSON.parse(line);
      if (msg.id !== undefined && pending.has(msg.id)) {
        pending.get(msg.id)(msg);
        pending.delete(msg.id);
      }
    }
  });
  return (id, method, params) => new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(`timed out waiting for ${method}`)), 20000);
    pending.set(id, (msg) => {
      clearTimeout(timer);
      resolve(msg);
    });
    child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', id, method, params })}\n`);
  });
}

test('the packed tarball starts an MCP server that lists its tools', async () => {
  const pkg = JSON.parse(fs.readFileSync(path.join(cliRoot, 'package.json'), 'utf8'));
  assert.equal(pkg.name, 'allagio');
  assert.equal(pkg.mcpName, 'dev.allagio/allagio');
  assert.equal(pkg.license, 'Apache-2.0');
  assert.deepEqual(pkg.repository, {
    type: 'git',
    url: 'git+https://github.com/vickhunter/allagio.git',
    directory: 'cli',
  });
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'allagio-pack-'));
  const packed = execFileSync('npm', ['pack', '--pack-destination', dir, '--json'], {
    cwd: cliRoot,
    encoding: 'utf8',
  });
  const info = JSON.parse(packed)[0];
  const tarball = path.join(dir, info.filename);
  assert.match(info.filename, /^allagio-.*\.tgz$/);
  assert.equal(path.isAbsolute(tarball), true);
  assert.equal(fs.existsSync(tarball), true);
  const packedLicense = execFileSync('tar', ['-xOf', tarball, 'package/LICENSE']);
  const repoLicense = fs.readFileSync(path.join(cliRoot, '..', 'LICENSE'));
  assert.equal(
    createHash('sha256').update(packedLicense).digest('hex'),
    createHash('sha256').update(repoLicense).digest('hex'),
  );
  const stderr = [];
  // npm 11 resolves `npx ./pkg.tgz` to `/pkg.tgz` and exits ENOENT. An absolute file: package does not.
  const child = spawn('npx', ['--yes', `--package=file:${tarball}`, 'allagio', 'mcp'], {
    cwd: dir,
    stdio: ['pipe', 'pipe', 'pipe'],
  });
  child.stderr.on('data', (chunk) => stderr.push(chunk.toString('utf8')));
  const request = speak(child);
  const exited = new Promise((resolve) => child.on('exit', resolve));
  try {
    const init = await request(1, 'initialize', {
      protocolVersion: '2025-06-18',
      capabilities: {},
      clientInfo: { name: 'pack-test', version: '0' },
    });
    assert.equal(init.result.serverInfo.name, 'allagio');
    child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' })}\n`);
    const listed = await request(2, 'tools/list', {});
    const names = listed.result.tools.map((tool) => tool.name);
    for (const name of ['login', 'scan', 'list', 'status', 'digest', 'undo', 'kill']) {
      assert.ok(names.includes(name), `missing ${name}: ${names.join(', ')}`);
    }
  } finally {
    child.stdin.end();
    await exited;
  }
  assert.equal(stderr.join('').includes('npm ERR'), false, stderr.join(''));
});
