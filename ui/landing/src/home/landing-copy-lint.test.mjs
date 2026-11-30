import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const landing = join(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = join(landing, '../..')
const build = join(repo, 'affilio-wp/admin/build')

const phrases = [
  [/illustrative/i, 'Illustrative'],
  [/example\.com/i, 'example.com'],
  [/\bexample\b/i, 'Example'],
  [/\bdemo\b/i, 'Demo'],
  [/\bsample\b/i, 'Sample'],
  [/\bAuthor\b/, 'Author'],
  [/The offer sits here/i, 'The offer sits here'],
  [/The post text sits here/i, 'The post text sits here'],
  [/The caption sits here/i, 'The caption sits here'],
  [/The pin text sits here/i, 'The pin text sits here'],
  [/The description sits here/i, 'The description sits here'],
  [/The issue text sits here/i, 'The issue text sits here'],
  [/Pin title/, 'Pin title'],
  [/Video title/, 'Video title'],
  [/Post title/, 'Post title'],
  [/Issue title/, 'Issue title'],
  [/Episode title/, 'Episode title'],
  [/would sit/i, 'would sit'],
  [/highlighted line/i, 'highlighted line'],
]

const literals = /`(?:\\.|[^`\\])*`|'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"/gs

function stringsOf(source) {
  const found = []
  for (const match of source.matchAll(literals)) {
    const visible = match[0].replace(/\$\{[^}]*\}/g, '').replace(/\.example\b/gi, '')
    found.push(visible)
  }
  return found
}

function hits(source) {
  const bad = []
  for (const text of stringsOf(source)) {
    for (const [pattern, label] of phrases) {
      if (pattern.test(text)) bad.push(label)
    }
  }
  return [...new Set(bad)]
}

function walk(dir, accept, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist' || name === 'generated') continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) walk(path, accept, out)
    else if (accept(name, path)) out.push(path)
  }
  return out
}

const stampedPages = new Set([
  'home.html',
  'makers.html',
  'publishers.html',
  'publishers-setup.html',
  'protocol.html',
  'you.html',
  'use-cases.html',
  'marketplace.html',
])

function publicTwin(name, path) {
  if (name === 'NOTICES.md' || path.includes('/fonts/')) return false
  return /\.(md|txt)$/.test(name)
}

function landingBuild(name, path) {
  const rel = relative(build, path)
  if (stampedPages.has(rel)) return true
  if (!rel.startsWith('landing-v9/') || name.startsWith('protocol-')) return false
  return /\.(html|js)$/.test(name)
}

function scrub(source) {
  return source
    .replace(/\.example\b/gi, '')
    .replace(/\bdemo\s*:/g, '')
    .replace(/\.demo\b/g, '')
    .replace(/\band demo\b/g, 'and flag')
    .replace(/\bsample\s*\(/g, 'tick(')
}

function rawHits(source) {
  const bad = []
  for (const [pattern, label] of phrases) {
    pattern.lastIndex = 0
    if (pattern.test(source)) bad.push(label)
  }
  return [...new Set(bad)]
}

test('landing copy has no illustrative, example, demo, sample, or placeholder strings', () => {
  const source = [
    ...walk(join(landing, 'src'), (name) => /\.(mjs|ts|tsx)$/.test(name) && !name.endsWith('.test.mjs')),
    ...walk(join(landing, 'public'), (name, path) => !path.includes('/fonts/') && name !== 'NOTICES.md' && /\.(html|js|mjs|md|txt)$/.test(name)),
  ]
  const built = [
    ...walk(build, landingBuild),
    ...walk(join(build, 'landing-v9'), publicTwin),
  ]
  const failures = []
  for (const path of source) {
    const body = readFileSync(path, 'utf8')
    const labels = /\.(html|md|txt)$/.test(path) ? rawHits(scrub(body)) : hits(body)
    if (labels.length) failures.push(`${relative(repo, path)}: ${labels.join(', ')}`)
  }
  for (const path of built) {
    const labels = rawHits(scrub(readFileSync(path, 'utf8')))
    if (labels.length) failures.push(`${relative(repo, path)}: ${labels.join(', ')}`)
  }
  assert.deepEqual(failures, [])
})

test('the unused preview.demo key stays deleted', () => {
  for (const name of ['messages.ts', 'en.ts', 'es.ts', 'fr.ts', 'hi.ts', 'zh.ts']) {
    const text = readFileSync(join(landing, 'src/i18n', name), 'utf8')
    assert.equal(/\n\s*demo\s*:/.test(text), false, name)
  }
})
