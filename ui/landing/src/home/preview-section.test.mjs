import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { channelUnsupported, displayOfferLine, sectionCopy, sectionFailsCopyLint, showcaseCopy } from './preview-section.mjs'

const srcRoot = join(dirname(fileURLToPath(import.meta.url)), '..')
const bannedPlaceholders = [
  'The post text sits here.',
  'The caption sits here.',
  'The pin text sits here.',
  'The description sits here.',
  'The issue text sits here.',
  'Pin title',
  'Video title',
  'Post title',
  'Issue title',
  'Episode title',
  "'Author'",
  '"Author"',
]

function sourceFiles(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist') continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) sourceFiles(path, out)
    else if (/\.(mjs|ts|tsx)$/.test(name) && !name.endsWith('.test.mjs')) out.push(path)
  }
  return out
}

test('preview section copy allows the disclosure and fails partner, official, open source, and Victor', () => {
  const text = sectionCopy()
  assert.match(text, /This is a preview\. Allagio is in test mode and moves no money\./)
  assert.match(text, /Paste a public post link/)
  assert.equal(text.includes('example.com'), false)
  assert.equal(sectionFailsCopyLint(text), false)
  for (const extra of ['a partner', 'our partners', 'an official post', 'open source', 'open-source', 'Victor']) {
    assert.equal(sectionFailsCopyLint(`${text}\n${extra}`), true, extra)
  }
})

test('a generic partner sentence becomes the empty slot, and a named offer keeps its name', () => {
  assert.equal(displayOfferLine(''), 'The offer sits here.')
  assert.equal(displayOfferLine('Sponsored — a partner whose product fits this post would take this line.'), 'The offer sits here.')
  assert.equal(displayOfferLine('Sponsored — Field Notes: a pocket notebook.'), 'Field Notes: a pocket notebook.')
})

test('placeholder authors, captions, and titles do not return', () => {
  assert.match(sectionCopy(), /Paste a link above to see your post here/)
  for (const platform of showcaseCopy.platforms) {
    assert.equal(platform.mock.author, '')
    assert.equal(platform.mock.handle, '')
    assert.equal(platform.mock.title, '')
    assert.equal(platform.mock.body, '')
    assert.equal(platform.mock.meta, '')
    assert.equal(platform.mock.offer, 'The offer sits here.')
  }
  for (const path of sourceFiles(srcRoot)) {
    const text = readFileSync(path, 'utf8')
    for (const phrase of bannedPlaceholders) {
      assert.equal(text.includes(phrase), false, `${path} still has ${phrase}`)
    }
  }
})

test('instagram, pinterest, tiktok, and linkedin are not read', () => {
  assert.equal(channelUnsupported('instagram', 'https://www.victormotricala.it/ai/post'), true)
  assert.equal(channelUnsupported('pinterest', 'https://x.com/VictorMotricala/status/1'), true)
  assert.equal(channelUnsupported('tiktok', 'https://example.test/post'), true)
  assert.equal(channelUnsupported('blog', 'https://www.linkedin.com/feed/update/1'), true)
  assert.equal(channelUnsupported('x', 'https://x.com/VictorMotricala/status/1'), false)
  assert.equal(channelUnsupported('blog', 'https://www.victormotricala.it/ai/connettori-plugin-claude'), false)
})
