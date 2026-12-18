import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { execFile } from 'node:child_process';
import { mkdtemp, mkdir, readdir, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { promisify } from 'node:util';
import { skillNames } from '../lib/setup.mjs';

const execute = promisify(execFile);
const packageRoot = resolve(import.meta.dirname, '..');
const npm = process.platform === 'win32' ? 'npm.cmd' : 'npm';

// The pre-rename 0.1.0 installer, packed from 54024ca1. It installs the four
// distributoor-* skills. It is what an npx cache holds for anyone who ran the
// hosted setup command before the skill rename shipped.
const cachedRelease = resolve(packageRoot, 'test/fixtures/allagio-0.1.0-pre-rename.tgz');

async function serve(t, files) {
  const requests = [];
  const server = createServer(async (req, res) => {
    requests.push(`${req.method} ${req.url}`);
    const file = files[req.url];
    if (!file) { res.writeHead(404).end(); return; }
    const body = await readFile(file);
    res.writeHead(200, { 'Content-Type': 'application/octet-stream', 'Content-Length': body.length }).end(body);
  });
  await new Promise(done => server.listen(0, '127.0.0.1', done));
  t.after(() => new Promise(done => server.close(done)));
  return { origin: `http://127.0.0.1:${server.address().port}`, requests };
}

test('a cached 0.1.0 npx install upgrades through the advertised install command', { timeout: 180_000 }, async t => {
  const pkg = JSON.parse(await readFile(resolve(packageRoot, 'package.json'), 'utf8'));
  const tarball = `allagio-${pkg.version}.tgz`;
  assert.notEqual(tarball, 'allagio-0.1.0.tgz');

  const work = await mkdtemp(resolve(tmpdir(), 'allagio-upgrade-'));
  t.after(() => rm(work, { recursive: true, force: true }));
  const packed = resolve(work, 'packed');
  const home = resolve(work, 'home');
  const project = resolve(work, 'project');
  await Promise.all([packed, home, project].map(dir => mkdir(dir, { recursive: true })));
  await execute(npm, ['pack', '--silent', '--pack-destination', packed], { cwd: packageRoot });
  assert.deepEqual(await readdir(packed), [tarball]);

  const { origin, requests } = await serve(t, {
    '/downloads/allagio-0.1.0.tgz': cachedRelease,
    [`/downloads/${tarball}`]: resolve(packed, tarball),
  });
  // Isolated HOME and npm cache. The registry is unreachable on purpose: the
  // only network the run may use is the local fixture server.
  const env = {
    ...process.env,
    HOME: home,
    USERPROFILE: home,
    npm_config_cache: resolve(home, '.npm'),
    npm_config_userconfig: resolve(home, '.npmrc'),
    npm_config_registry: 'http://127.0.0.1:9/',
    npm_config_update_notifier: 'false',
    npm_config_audit: 'false',
    npm_config_fund: 'false',
  };
  const setup = url => execute(npm, ['exec', '--yes', `--package=${url}`, '--', 'allagio', '--api-url', origin, '--client', 'skill', '--project', project, '--offline', '--install-only'], { cwd: work, env });
  const skillsDir = resolve(project, '.agents/skills');

  await setup(`${origin}/downloads/allagio-0.1.0.tgz`);
  assert.deepEqual((await readdir(skillsDir)).sort(), skillNames.map(name => name.replace(/^allagio-/, 'distributoor-')).sort());
  assert.ok(requests.includes('GET /downloads/allagio-0.1.0.tgz'));
  assert.ok((await readdir(resolve(home, '.npm/_npx'))).length > 0, 'the npx cache is primed');

  const readme = await readFile(resolve(packageRoot, 'README.md'), 'utf8');
  assert.ok(readme.includes(`npx --yes --package=<origin>/downloads/${tarball} allagio --api-url <origin>`), 'README advertises the current tarball');
  requests.length = 0;
  const { stdout } = await setup(`${origin}/downloads/${tarball}`);
  assert.ok(requests.includes(`GET /downloads/${tarball}`), `the new command fetched ${tarball}: ${requests.join(', ')}`);
  assert.equal(requests.some(request => request.includes('0.1.0')), false);
  assert.deepEqual((await readdir(skillsDir)).sort(), [...skillNames].sort());
  for (const name of skillNames) {
    const skill = await readFile(resolve(skillsDir, name, 'SKILL.md'), 'utf8');
    assert.match(skill, new RegExp(`name: ${name}`));
    assert.match(skill, /<!-- allagio-setup-context -->/);
  }
  assert.match(stdout, /connection has not been verified/);
});
