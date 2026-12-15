import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { test } from 'node:test';

const root = resolve(import.meta.dirname, '../../..');
const marketplacePath = join(root, '.claude-plugin/marketplace.json');
const expectedSkills = ['allagio-instrument', 'allagio-launch', 'allagio-onboard', 'allagio-revenue'];
const legacyMCPVariables = ['OFFERRAILS_API_URL', 'OFFERRAILS_API_KEY', 'OFFERRAILS_SITE_KEY'];

test('Claude Code marketplace ships four Allagio skills and has no legacy branding', () => {
  const marketplace = JSON.parse(readFileSync(marketplacePath, 'utf8'));
  assert.equal(marketplace.name, 'allagio');
  assert.ok(marketplace.owner.name);
  assert.equal(marketplace.plugins.length, 1);
  const [entry] = marketplace.plugins;
  assert.equal(entry.name, 'allagio');
  assert.equal(entry.source, './allagio-plugin');

  const plugin = resolve(root, entry.source);
  const skills = join(plugin, 'skills');
  const manifest = JSON.parse(readFileSync(join(plugin, '.claude-plugin/plugin.json'), 'utf8'));
  assert.equal(manifest.name, 'allagio');
  assert.ok(manifest.description);
  assert.ok(manifest.version);
  assert.deepEqual(readdirSync(skills).sort(), expectedSkills);
  for (const name of expectedSkills) {
    const skill = readFileSync(join(skills, name, 'SKILL.md'), 'utf8');
    const frontmatter = /^---\r?\n([\s\S]*?)\r?\n---/.exec(skill)?.[1];
    assert.match(frontmatter ?? '', new RegExp(`^name: ${name}$`, 'm'));
  }

  const mcpPath = join(plugin, 'mcp.json');
  const mcpEnv = JSON.parse(readFileSync(mcpPath, 'utf8')).mcpServers.allagio.env;
  assert.deepEqual(Object.keys(mcpEnv), ['ALLAGIO_API_URL', 'ALLAGIO_API_KEY', 'ALLAGIO_SITE_KEY', ...legacyMCPVariables]);
  const files = readdirSync(plugin, { recursive: true, withFileTypes: true })
    .filter(dirent => dirent.isFile())
    .map(dirent => join(dirent.parentPath, dirent.name));
  for (const path of [marketplacePath, ...files]) {
    for (const line of readFileSync(path, 'utf8').split('\n')) {
      if (path === mcpPath && legacyMCPVariables.some(name =>
        line.trim().replace(/,$/, '') === `"${name}": "\${${name}}"`
      )) continue;
      assert.doesNotMatch(line, /distributoor|affilio|offer ?rails/i, path);
    }
  }
});
