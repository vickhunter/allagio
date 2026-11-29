import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { unverifiedTag } from './trust.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const fixed = unverifiedTag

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
  assert.doesNotMatch(tagline[1], /\bpartners?\b/i)
  assert.match(tagline[1], /agrees the terms and places the offer/)
})

test('marketplace source has no open source, partner, official, or Victor outside the fixed tag', () => {
  const hits = []
  const page = resolve(here, '../../marketplace/index.html')
  for (const path of [...filesUnder(here), page]) {
    const stripped = readFileSync(path, 'utf8').split(fixed).join(' ')
    if (/open[\s-]?source/i.test(stripped)) hits.push(`${relative(here, path)} open source`)
    if (/\bpartners?\b/i.test(stripped)) hits.push(`${relative(here, path)} partner`)
    if (/\bofficial\b/i.test(stripped)) hits.push(`${relative(here, path)} official`)
    if (/Victor/.test(stripped)) hits.push(`${relative(here, path)} Victor`)
  }
  assert.deepEqual(hits, [])
})
