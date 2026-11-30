import assert from 'node:assert/strict'
import test from 'node:test'
import { channelUnsupported, displayOfferLine, sectionCopy, sectionFailsCopyLint } from './preview-section.mjs'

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

test('instagram, pinterest, tiktok, and linkedin are not read', () => {
  assert.equal(channelUnsupported('instagram', 'https://www.victormotricala.it/ai/post'), true)
  assert.equal(channelUnsupported('pinterest', 'https://x.com/VictorMotricala/status/1'), true)
  assert.equal(channelUnsupported('tiktok', 'https://example.test/post'), true)
  assert.equal(channelUnsupported('blog', 'https://www.linkedin.com/feed/update/1'), true)
  assert.equal(channelUnsupported('x', 'https://x.com/VictorMotricala/status/1'), false)
  assert.equal(channelUnsupported('blog', 'https://www.victormotricala.it/ai/connettori-plugin-claude'), false)
})
