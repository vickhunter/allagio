import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { test } from 'node:test';

const root = resolve(import.meta.dirname, '../../..');
const marketplacePath = join(root, '.claude-plugin/marketplace.json');
const expectedSkills = ['allagio-instrument', 'allagio-launch', 'allagio-onboard', 'allagio-revenue'];
const formerNames = /affilio|offer[ _-]?rails|distributoor/i;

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
  assert.deepEqual(Object.keys(mcpEnv), ['ALLAGIO_API_URL', 'ALLAGIO_API_KEY', 'ALLAGIO_SITE_KEY']);
  for (const [name, value] of Object.entries(mcpEnv)) assert.equal(value, `\${${name}}`, name);
  const files = readdirSync(plugin, { recursive: true, withFileTypes: true })
    .filter(dirent => dirent.isFile())
    .map(dirent => join(dirent.parentPath, dirent.name));
  for (const path of [marketplacePath, ...files]) {
    for (const line of readFileSync(path, 'utf8').split('\n')) {
      assert.doesNotMatch(line, formerNames, path);
    }
  }
});

test('plugin mcp.json forwards only the ALLAGIO_* names and names no former product', () => {
  const text = readFileSync(join(root, 'allagio-plugin/mcp.json'), 'utf8');
  assert.doesNotMatch(text, formerNames);
  const env = JSON.parse(text).mcpServers.allagio.env;
  assert.deepEqual(Object.keys(env), ['ALLAGIO_API_URL', 'ALLAGIO_API_KEY', 'ALLAGIO_SITE_KEY']);
});
