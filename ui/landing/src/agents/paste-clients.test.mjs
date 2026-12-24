import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { AGENT_BLOCK_MESSAGE, isLibraryAgentBlock, tryCommand } from '../../../../cli/lib/try.mjs'

const root = new URL('../../../../', import.meta.url)
const read = (path) => readFileSync(new URL(path, root), 'utf8')
const record = JSON.parse(read('docs/internal/d186/clients.json'))
const dated = read('docs/mcp.md')

const copyPaths = [
  'docs/mcp.md',
  'ui/landing/src/agents/facts.mjs',
  'ui/landing/src/content.ts',
  'ui/landing/src/makers/App.tsx',
  'ui/landing/src/directory/prompt.mjs',
  'ui/landing/src/directory/Directory.tsx',
  'ui/landing/src/components/join-prompt.mjs',
  'affilio-api/internal/handlers/llms_archive.go',
  'affilio-wp/admin/build/landing-v9/llms-full.txt',
  'cli/README.md',
]

function namedIn(text, name) {
  const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return new RegExp(`\\b${escaped}\\b`, 'i').test(text)
}

test('each named client: snippet from official docs, tools/list succeeds or marked untested', () => {
  const copy = copyPaths.map(read).join('\n')
  const named = record.clients.filter((client) => namedIn(copy, client.name))
  assert.equal(named.some((client) => client.name === 'Claude Code'), true)
  assert.equal(named.some((client) => client.name === 'Cursor'), true)
  for (const client of named) {
    assert.match(client.snippet_url, /^https:\/\//)
    assert.match(client.snippet, /\S/)
    assert.equal(client.result === 'tools/list succeeded' || client.result === 'untested', true)
    assert.match(client.version, /\d/)
  }
  for (const name of ['Claude Code', 'Cursor']) {
    const client = record.clients.find((item) => item.name === name)
    assert.equal(client.result, 'tools/list succeeded')
  }
})

test('untested clients not named in copy', () => {
  const untested = record.clients.filter((client) => client.result === 'untested')
  assert.equal(untested.length > 0, true)
  for (const client of untested) {
    assert.match(client.reason, /\S/)
    for (const path of copyPaths) {
      assert.equal(namedIn(read(path), client.name), false, `${client.name} is named in ${path}`)
    }
  }
})

test('docs/mcp.md has a dated list', () => {
  assert.equal(dated, read('affilio-api/internal/handlers/mcp_tested_clients.md'))
  assert.match(dated, /## Tested clients/)
  assert.match(dated, /\| date \| client \| version \| snippet source \| result \| tool count seen \|/)
  for (const client of record.clients.filter((item) => item.result === 'tools/list succeeded')) {
    assert.equal(dated.includes(record.date), true)
    assert.equal(dated.includes(client.version), true)
    assert.equal(dated.includes(client.snippet_url), true)
  }
  assert.match(dated, /\| 2026-12-08 \| Claude Code \| 2\.1\.337 \| https:\/\/code\.claude\.com\/docs\/en\/mcp \|/)
  assert.match(dated, /\| 2026-12-08 \| Cursor CLI \| 2026\.12\.04-3564be9 \| https:\/\/cursor\.com\/docs\/mcp \|/)
  assert.match(dated, /39/)
  const script = read('docs/internal/d186/paste-clients.sh')
  assert.match(script, /sudo docker run --rm/)
  assert.match(script, /claude mcp add --transport http allagio/)
  assert.match(script, /agent mcp list-tools allagio/)
  assert.match(script, /codex mcp add allagio --url/)
  assert.match(script, /\/v1\/agent-tokens\/revoke/)
})

test('missing user-agent points to the fix', async () => {
  assert.equal(isLibraryAgentBlock(403, 'error code: 1010'), true)
  let printed = ''
  const result = await tryCommand('https://example.com/post/1', {
    env: {},
    stdout() {},
    stderr(line) { printed += line },
    async fetch() {
      return { status: 403, async text() { return 'error code: 1010' } }
    },
  })
  assert.equal(result.exitCode, 1)
  assert.equal(printed, `${AGENT_BLOCK_MESSAGE}\n`)
  assert.match(printed, /named User-Agent/)
  assert.match(printed, /AllagioCLI\/0\.1\.0 \(\+https:\/\/allagio\.dev\)/)
  assert.match(printed, /Cloudflare error 1010/)
  assert.match(printed, /Send a named User-Agent/)
  assert.match(dated, /error code: 1010/)
  assert.match(dated, /Send a named User-Agent/)
  assert.match(dated, /allagio try` prints that fix/)
})
