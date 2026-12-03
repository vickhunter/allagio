import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { unverifiedTag } from './trust.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const fixed = unverifiedTag
const partnerWord = /\bpartners?\b/i

function outsideFixedTag(text) {
  return text.split(fixed).join(' ')
}

function filesUnder(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name.includes('.test.')) continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) {
      filesUnder(path, out)
      continue
    }
    if (/\.(mjs|tsx|ts|html)$/.test(name)) out.push(path)
  }
  return out
}

test('footer sign-off has no partner or partners', () => {
  const en = readFileSync(resolve(here, '../i18n/en.ts'), 'utf8')
  const tagline = en.match(/tagline: '([^']+)'/)
  assert.ok(tagline)
  assert.doesNotMatch(tagline[1], partnerWord)
  assert.match(tagline[1], /Allagio is the marketing-deals implementation built on open agent rails\. Made in Padova\./)
})

test('the fixed tag passes the partner lint and every other partner sentence fails', () => {
  assert.equal(fixed, 'Listed by Allagio from public program info. Not a partner of Allagio.')
  assert.match(fixed, partnerWord)
  assert.doesNotMatch(outsideFixedTag(fixed), partnerWord)
  const others = [
    'We find partners for you.',
    'A partner of Allagio.',
    'Verified partners.',
    'Not a partner of Allagio.',
  ]
  for (const extra of others) {
    assert.match(outsideFixedTag(extra), partnerWord, extra)
    assert.match(outsideFixedTag(`${fixed}\n${extra}`), partnerWord, extra)
  }
})

test('marketplace source has no open source, partner, official, or Victor outside the fixed tag', () => {
  const hits = []
  const page = resolve(here, '../../marketplace/index.html')
  for (const path of [...filesUnder(here), page]) {
    const stripped = outsideFixedTag(readFileSync(path, 'utf8'))
    if (/open[\s-]?source/i.test(stripped)) hits.push(`${relative(here, path)} open source`)
    if (partnerWord.test(stripped)) hits.push(`${relative(here, path)} partner`)
    if (/\bofficial\b/i.test(stripped)) hits.push(`${relative(here, path)} official`)
    if (/Victor/.test(stripped)) hits.push(`${relative(here, path)} Victor`)
  }
  assert.deepEqual(hits, [])
})
