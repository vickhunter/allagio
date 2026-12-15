import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, writeFile, readFile, readdir, symlink, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { validateAPI, detectProject, checkServer, mergeMCP, installSkills, skillNames } from '../lib/setup.mjs';
import { offerRailsSkillBodies } from '../lib/offer-rails-skills.mjs';
import { preRenameSkillBodies } from '../lib/pre-rename-skills.mjs';
import { previousSkillBodies } from '../lib/previous-skills.mjs';

const execute = promisify(execFile);
async function fixture(t) {
  const root = await mkdtemp(resolve(tmpdir(), 'distributoor-setup-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  return root;
}

test('rejects credential-bearing or non-HTTPS remote API URLs', () => {
  assert.equal(validateAPI('https://pilot.example/v1'), 'https://pilot.example');
  assert.equal(validateAPI('http://127.0.0.1:8086'), 'http://127.0.0.1:8086');
  for (const value of ['http://remote.example', 'https://user:secret@pilot.example', 'https://pilot.example?token=secret', 'https://pilot.example/other']) assert.throws(() => validateAPI(value));
});

test('detects dependencies without reading source files or env', async t => {
  const root = await fixture(t);
  await writeFile(resolve(root, 'package.json'), JSON.stringify({ dependencies: { next: '16', stripe: '18' } }));
  await writeFile(resolve(root, '.env'), 'SECRET=never-read');
  assert.deepEqual(await detectProject(root), { frameworks: ['next'], providers: ['stripe'] });
});

test('MCP configuration preserves other servers and reruns unchanged', async t => {
  const root = await fixture(t);
  await mkdir(resolve(root, '.cursor'));
  const file = resolve(root, '.cursor/mcp.json');
  const other = { command: 'tool', env: { API_KEY: '${EXISTING}' } };
  await writeFile(file, JSON.stringify({ setting: true, mcpServers: { other } }));
  await mergeMCP(root, 'cursor', 'https://pilot.example/mcp');
  const first = await readFile(file, 'utf8');
  await mergeMCP(root, 'cursor', 'https://pilot.example/mcp');
  assert.equal(await readFile(file, 'utf8'), first);
  assert.deepEqual(JSON.parse(first).mcpServers.other, other);
  assert.equal(JSON.parse(first).setting, true);
  await assert.rejects(mergeMCP(root, 'cursor', 'https://different.example/mcp'), /preserved/);
  assert.equal(await readFile(file, 'utf8'), first);
});

test('refuses malformed configs and paths redirected outside the project', async t => {
  const root = await fixture(t);
  await writeFile(resolve(root, '.mcp.json'), 'invalid');
  await assert.rejects(mergeMCP(root, 'claude', 'https://pilot.example/mcp'));
  assert.equal(await readFile(resolve(root, '.mcp.json'), 'utf8'), 'invalid');
  const external = await fixture(t);
  await symlink(external, resolve(root, '.cursor'));
  await assert.rejects(mergeMCP(root, 'cursor', 'https://pilot.example/mcp'), /symbolic link/);
});

test('installs all four skills, including allagio-revenue', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: [], providers: [] } };
  assert.deepEqual([...skillNames], [
    'allagio-onboard',
    'allagio-instrument',
    'allagio-launch',
    'allagio-revenue',
  ]);
  const paths = await installSkills(root, 'skill', context);
  const names = paths.map(path => path.split('/').at(-2));
  assert.deepEqual(names, [...skillNames]);
  const listed = (await readdir(resolve(root, '.agents/skills'))).sort();
  assert.deepEqual(listed, [...skillNames].sort());
  for (const name of skillNames) {
    const body = await readFile(resolve(root, '.agents/skills', name, 'SKILL.md'), 'utf8');
    assert.match(body, new RegExp(`name: ${name}`));
    assert.match(body, /Hosted API: https:\/\/pilot\.example/);
  }
});

test('skills carry setup context and preserve custom changes', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: ['next'], providers: ['stripe'] } };
  const paths = await installSkills(root, 'skill', context);
  const content = await readFile(paths[0], 'utf8');
  assert.match(content, /Hosted API: https:\/\/pilot.example/);
  await installSkills(root, 'skill', context);
  await writeFile(paths[0], `${content}\nUser edits\n`);
  await assert.rejects(installSkills(root, 'skill', context), /preserved/);
  assert.match(await readFile(paths[0], 'utf8'), /User edits/);
});

async function seedLegacySkills(root, skillsDirectory, bodies) {
  const marker = '\n\n<!-- distributoor-setup-context -->\n';
  const oldContext = '## This installation\n\nHosted API: https://old.example\n\nDetected dependencies (hints to verify): {"frameworks":["go"],"providers":[]}\n\nRequested product URL: "https://old.example"\n';
  const paths = [];
  for (const [name, body] of Object.entries(bodies)) {
    const dir = resolve(root, skillsDirectory, name);
    await mkdir(dir, { recursive: true });
    const path = resolve(dir, 'SKILL.md');
    await writeFile(path, `${body}${marker}${oldContext}`);
    paths.push(path);
  }
  return paths;
}

test('re-running setup upgrades the previous canonical skill text', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: ['next'], providers: ['stripe'] } };
  const titles = {
    'distributoor-onboard': ['# Distributoor setup', '# Allagio setup'],
    'distributoor-instrument': ['# Distributoor attribution instrumentation', '# Allagio attribution instrumentation'],
    'distributoor-launch': ['# Distributoor offer launch', '# Allagio offer launch'],
  };
  const legacy = await seedLegacySkills(root, '.agents/skills', previousSkillBodies);
  assert.equal(legacy.length, 4);
  assert.ok(legacy.some(path => path.endsWith('/distributoor-revenue/SKILL.md')));
  for (const path of legacy) {
    const name = path.split('/').at(-2);
    const previous = previousSkillBodies[name];
    assert.match(previous, new RegExp(`name: ${name}`));
    if (titles[name]) {
      assert.ok(previous.includes(titles[name][0]));
    }
  }
  const paths = await installSkills(root, 'skill', { ...context, website: 'https://product.example' });
  assert.deepEqual((await readdir(resolve(root, '.agents/skills'))).sort(), [...skillNames].sort());
  for (const path of paths) {
    const name = path.split('/').at(-2);
    const upgraded = await readFile(path, 'utf8');
    const legacyTitles = titles[name.replace(/^allagio-/, 'distributoor-')];
    if (legacyTitles) {
      assert.ok(upgraded.includes(legacyTitles[1]));
      assert.equal(upgraded.includes(legacyTitles[0]), false);
    }
    assert.match(upgraded, new RegExp(`name: ${name}`));
    assert.match(upgraded, /Hosted API: https:\/\/pilot\.example/);
    assert.match(upgraded, /https:\/\/product\.example/);
  }
  const [editedPath] = await seedLegacySkills(root, '.agents/skills', {
    'distributoor-onboard': `${previousSkillBodies['distributoor-onboard']}\n\nEdited by the owner.`,
  });
  await assert.rejects(installSkills(root, 'skill', context), /preserved/);
  assert.match(await readFile(editedPath, 'utf8'), /Edited by the owner/);
});

test('re-running setup upgrades the Offer Rails skill text from main', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: ['next'], providers: ['stripe'] } };
  const titles = {
    'distributoor-onboard': ['# Offer Rails setup', '# Allagio setup'],
    'distributoor-instrument': ['# Offer Rails attribution instrumentation', '# Allagio attribution instrumentation'],
    'distributoor-launch': ['# Offer Rails offer launch', '# Allagio offer launch'],
  };
  const legacy = await seedLegacySkills(root, '.agents/skills', offerRailsSkillBodies);
  assert.equal(legacy.length, 4);
  assert.equal(Object.keys(offerRailsSkillBodies).length, 4);
  for (const path of legacy) {
    const name = path.split('/').at(-2);
    const previous = offerRailsSkillBodies[name];
    assert.equal(typeof previous, 'string');
    if (titles[name]) assert.ok(previous.includes(titles[name][0]));
  }
  const paths = await installSkills(root, 'skill', { ...context, website: 'https://product.example' });
  assert.deepEqual((await readdir(resolve(root, '.agents/skills'))).sort(), [...skillNames].sort());
  for (const path of paths) {
    const name = path.split('/').at(-2);
    const upgraded = await readFile(path, 'utf8');
    const legacyTitles = titles[name.replace(/^allagio-/, 'distributoor-')];
    if (legacyTitles) {
      assert.ok(upgraded.includes(legacyTitles[1]));
      assert.equal(upgraded.includes(legacyTitles[0]), false);
    }
    if (name === 'allagio-revenue') {
      assert.match(upgraded, /MCP connection \(`allagio`\)/);
      assert.equal(upgraded.includes('Offer Rails MCP connection'), false);
    }
    assert.match(upgraded, /Hosted API: https:\/\/pilot\.example/);
    assert.match(upgraded, /https:\/\/product\.example/);
  }
});

test('Claude setup migrates the pre-rename skills without removing other files', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: [], providers: [] } };
  const legacy = await seedLegacySkills(root, '.claude/skills', preRenameSkillBodies);
  const notes = resolve(root, '.claude/skills/distributoor-onboard/notes.md');
  await writeFile(notes, 'Owner notes');
  const paths = await installSkills(root, 'claude', context);
  assert.deepEqual(paths, skillNames.map(name => resolve(root, '.claude/skills', name, 'SKILL.md')));
  for (const path of legacy) await assert.rejects(readFile(path), { code: 'ENOENT' });
  assert.deepEqual((await readdir(resolve(root, '.claude/skills'))).sort(), [...skillNames, 'distributoor-onboard'].sort());
  assert.equal(await readFile(notes, 'utf8'), 'Owner notes');
  assert.deepEqual(await installSkills(root, 'claude', context), paths);
});

test('setup upgrades old skills written from a CRLF (Windows) checkout', async t => {
  const context = { api: 'https://pilot.example', project: { frameworks: [], providers: [] } };
  for (const [label, bodies] of [['pre-rename', preRenameSkillBodies], ['previous', previousSkillBodies], ['Offer Rails', offerRailsSkillBodies]]) {
    const root = await fixture(t);
    const crlf = Object.fromEntries(Object.entries(bodies).map(([name, body]) => [name, body.replace(/\n/g, '\r\n')]));
    const legacy = await seedLegacySkills(root, '.agents/skills', crlf);
    assert.ok((await readFile(legacy[0], 'utf8')).includes('\r\n'), label);
    const paths = await installSkills(root, 'skill', context);
    assert.deepEqual((await readdir(resolve(root, '.agents/skills'))).sort(), [...skillNames].sort(), label);
    for (const path of legacy) await assert.rejects(readFile(path), { code: 'ENOENT' });
    for (const path of paths) assert.match(await readFile(path, 'utf8'), /Hosted API: https:\/\/pilot\.example/);
  }
});

test('a fully CRLF skill file, including marker and context, is still the installer copy', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: [], providers: [] } };
  const [legacyPath] = await seedLegacySkills(root, '.agents/skills', { 'distributoor-onboard': preRenameSkillBodies['distributoor-onboard'] });
  await writeFile(legacyPath, (await readFile(legacyPath, 'utf8')).replace(/\n/g, '\r\n'));
  const paths = await installSkills(root, 'skill', context);
  await assert.rejects(readFile(legacyPath), { code: 'ENOENT' });
  await writeFile(paths[0], (await readFile(paths[0], 'utf8')).replace(/\n/g, '\r\n'));
  assert.deepEqual(await installSkills(root, 'skill', context), paths);
  assert.equal((await readFile(paths[0], 'utf8')).includes('\r'), false);
});

test('setup upgrades old skills with lone CR line endings', async t => {
  const root = await fixture(t);
  const context = { api: 'https://pilot.example', project: { frameworks: [], providers: [] } };
  const cr = Object.fromEntries(Object.entries(preRenameSkillBodies).map(([name, body]) => [name, body.replace(/\n/g, '\r')]));
  const legacy = await seedLegacySkills(root, '.agents/skills', cr);
  await installSkills(root, 'skill', context);
  assert.deepEqual((await readdir(resolve(root, '.agents/skills'))).sort(), [...skillNames].sort());
  for (const path of legacy) await assert.rejects(readFile(path), { code: 'ENOENT' });
});

test('a CRLF skill with a real edit is still custom and is preserved', async t => {
  const context = { api: 'https://pilot.example', project: { frameworks: [], providers: [] } };
  const edits = {
    appended: body => `${body}\r\n\r\nEdited by the owner.`,
    changed: body => body.replace('\r\n', '\r\nEdited by the owner.\r\n'),
    'spaces only': body => body.replace('\r\n', ' \r\n'),
  };
  for (const [label, edit] of Object.entries(edits)) {
    const root = await fixture(t);
    const body = edit(preRenameSkillBodies['distributoor-onboard'].replace(/\n/g, '\r\n'));
    const [editedPath] = await seedLegacySkills(root, '.agents/skills', { 'distributoor-onboard': body });
    const before = await readFile(editedPath, 'utf8');
    await assert.rejects(installSkills(root, 'skill', context), /preserved/, label);
    assert.equal(await readFile(editedPath, 'utf8'), before, label);
    await assert.rejects(readdir(resolve(root, '.agents/skills/allagio-onboard')), { code: 'ENOENT' }, label);
  }
  const root = await fixture(t);
  const paths = await installSkills(root, 'skill', context);
  const edited = `${(await readFile(paths[0], 'utf8')).replace(/\n/g, '\r\n')}User edits\r\n`;
  await writeFile(paths[0], edited);
  await assert.rejects(installSkills(root, 'skill', context), /preserved/);
  assert.equal(await readFile(paths[0], 'utf8'), edited);
});

test('a compatible distributoor connection is moved to allagio', async t => {
  const root = await fixture(t);
  await mkdir(resolve(root, '.cursor'));
  const file = resolve(root, '.cursor/mcp.json');
  await writeFile(file, `${JSON.stringify({ mcpServers: { distributoor: { url: 'https://pilot.example/mcp' }, other: { command: 'tool' } } }, null, 2)}\n`);
  await mergeMCP(root, 'cursor', 'https://pilot.example/mcp');
  const saved = JSON.parse(await readFile(file, 'utf8'));
  assert.equal(saved.mcpServers.distributoor, undefined);
  assert.deepEqual(saved.mcpServers.allagio, { url: 'https://pilot.example/mcp' });
  assert.deepEqual(saved.mcpServers.other, { command: 'tool' });
  const kept = `${JSON.stringify({ mcpServers: { distributoor: { url: 'https://other.example/mcp', command: 'old' } } })}\n`;
  await writeFile(file, kept);
  await assert.rejects(mergeMCP(root, 'cursor', 'https://pilot.example/mcp'), /preserved/);
  assert.equal(await readFile(file, 'utf8'), kept);
});

test('connection preflight rejects unavailable or mismatched OAuth without redirecting', async () => {
  await assert.rejects(checkServer('https://pilot.example', async () => ({ ok: false })), /not available/);
  await assert.rejects(checkServer('https://pilot.example', async () => ({ ok: true, json: async () => ({}) })), /expected maker/);
  const calls = [];
  const metadata = [{ resource: 'https://pilot.example/mcp', authorization_servers: ['https://pilot.example'] }, { issuer: 'https://pilot.example', scopes_supported: ['maker'], code_challenge_methods_supported: ['S256'] }];
  assert.equal(await checkServer('https://pilot.example', async (url, options) => {
    calls.push({ url, options });
    return { ok: true, json: async () => metadata.shift() };
  }), 'https://pilot.example/mcp');
  assert.ok(calls.every(call => call.options.redirect === 'error'));
});

test('offline CLI prepares a real project without invoking or claiming a connected agent', async t => {
  const root = await fixture(t);
  const cli = resolve(import.meta.dirname, '../bin/setup.mjs');
  const { stdout } = await execute(process.execPath, [cli, '--project', root, '--client', 'cursor', '--api-url', 'http://127.0.0.1:8086', '--offline']);
  assert.match(stdout, /connection has not been verified/);
  assert.match(stdout, /integration and paid conversion verification are still pending/);
  assert.equal(JSON.parse(await readFile(resolve(root, '.cursor/mcp.json'), 'utf8')).mcpServers.allagio.url, 'http://127.0.0.1:8086/mcp');
  assert.deepEqual((await readdir(resolve(root, '.agents/skills'))).sort(), [...skillNames].sort());
});

test('package command is allagio and keeps the old names', async () => {
  const pkg = JSON.parse(await readFile(new URL('../package.json', import.meta.url), 'utf8'));
  assert.equal(pkg.name, 'allagio');
  assert.notEqual(pkg.version, '0.1.0', 'npx caches an installer by its URL; a changed installer needs a new version and tarball name');
  assert.equal(pkg.version, '0.1.1');
  for (const name of ['allagio', 'offer-rails', 'affilio', 'distributoor', 'distributoor-setup']) {
    assert.equal(pkg.bin[name], 'bin/setup.mjs');
  }
});
