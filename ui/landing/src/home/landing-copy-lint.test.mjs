import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import * as ts from 'typescript'

const landing = join(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = join(landing, '../..')
const build = join(repo, 'affilio-wp/admin/build')

const placeholderPhrases = [
  [/illustrative/i, 'Illustrative'],
  [/example\.com/i, 'example.com'],
  [/\bexample\b/i, 'Example'],
  [/(?<!\/api\/funnel\/)\bdemo\b/i, 'Demo'],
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
  [/2122427873642332320/, 'Allagio launch post'],
  [/codice-sconto-grok-bot/, 'Grok Bot discount post'],
]

const phrases = placeholderPhrases

function sourceFileFor(path, source) {
  const kind = path.endsWith('.tsx') ? ts.ScriptKind.TSX : path.endsWith('.ts') ? ts.ScriptKind.TS : ts.ScriptKind.JS
  return ts.createSourceFile(path, source, ts.ScriptTarget.Latest, true, kind)
}

function subtractRange(ranges, cut) {
  const kept = []
  for (const [start, end] of ranges) {
    if (cut[1] <= start || cut[0] >= end) {
      kept.push([start, end])
      continue
    }
    if (cut[0] > start) kept.push([start, cut[0]])
    if (cut[1] < end) kept.push([cut[1], end])
  }
  return kept
}

function expressionMasks(expression, file) {
  let ranges = [[expression.getStart(file) + 1, expression.end - 1]]
  const nestedExpressions = []
  function visit(node) {
    if (ts.isJsxElement(node) || ts.isJsxFragment(node)) {
      ranges = subtractRange(ranges, [node.getStart(file), node.end])
    }
    if (ts.isJsxExpression(node)) nestedExpressions.push(node)
    ts.forEachChild(node, visit)
  }
  ts.forEachChild(expression, visit)
  for (const nested of nestedExpressions) ranges.push(...expressionMasks(nested, file))
  return ranges
}

function maskJsxExpressions(source, file) {
  const ranges = []
  function visit(node) {
    if (ts.isJsxExpression(node)) ranges.push(...expressionMasks(node, file))
    ts.forEachChild(node, visit)
  }
  visit(file)
  const chars = [...source]
  for (const [start, end] of ranges) {
    for (let i = start; i < end; i += 1) {
      if (chars[i] !== '\n') chars[i] = ' '
    }
  }
  return chars.join('')
}

function stringsOf(source, path) {
  const file = sourceFileFor(path, source)
  const found = []
  function visit(node) {
    if (ts.isStringLiteralLike(node) || ts.isTemplateExpression(node)) {
      const visible = source.slice(node.getStart(file), node.end).replace(/\$\{[^}]*\}/g, '').replace(/\.example\b/gi, '')
      found.push(visible)
    }
    ts.forEachChild(node, visit)
  }
  visit(file)
  if (path.endsWith('.tsx')) {
    for (const match of maskJsxExpressions(source, file).matchAll(/>([^<>{}]+)</g)) {
      found.push(match[1])
    }
  }
  return found
}

const labelledExampleSentences = [
  'Example offer, not a real listing',
  'Example sponsor card from public program info',
]

function allowLabelledExample(text) {
  let stripped = text
  for (const sentence of labelledExampleSentences) stripped = stripped.replaceAll(sentence, '')
  const bare = stripped.replace(/^['"`]|['"`]$/g, '').trim()
  return bare === 'Example' ? '' : stripped
}

function hits(source, path) {
  const bad = []
  for (const text of stringsOf(source, path)) {
    const visible = allowLabelledExample(text)
    for (const [pattern, label] of phrases) {
      pattern.lastIndex = 0
      if (pattern.test(visible)) bad.push(label)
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

// Main's editorial homepage uses these phrases on purpose. The preview section
// stays under the placeholder ban; these lines are removed before that scan.
const homepagePhrases = [
  'An example deal, hour by hour',
  'Example answers. If nobody fits, your agent tells you that.',
  'Example app and example creators.',
  'Example app and example blog.',
  'The choices here are an example and change nothing.',
  'hero-example-h',
  'Example marketing deal',
  'Illustrative setup. No token is issued on this page.',
  'Illustrative example',
  'notebook example',
  'Example sale',
  'Worked example · illustrative',
  'Example wording. Not a live agreement.',
  'An example offer',
  'Example check',
  'An example article. The yellow part is what the deal added.',
  'Example posts, offers and scores. The score is out of 100.',
]

function withoutHomepage(source) {
  let text = source
  for (const phrase of homepagePhrases) text = text.replaceAll(phrase, '')
  return text
}

function scrub(source) {
  let text = withoutHomepage(source)
  for (const sentence of labelledExampleSentences) text = text.replaceAll(sentence, '')
  return text
    .replace(/(['"`])Example\1/g, '$1$1')
    .replace(/\.example\b/gi, '')
    .replace(/\bdemo\s*:/g, '')
    .replace(/\.demo\b/g, '')
    .replace(/\band demo\b/g, 'and flag')
    .replace(/\bsample\s*\(/g, 'tick(')
}

function rawHits(source, rules = phrases) {
  const bad = []
  for (const [pattern, label] of rules) {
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
    const body = withoutHomepage(readFileSync(path, 'utf8'))
    const labels = /\.(html|md|txt)$/.test(path) ? rawHits(scrub(body)) : hits(body, path)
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

test('the copy lint scans JSX text nodes', () => {
  const labels = hits('<p>Illustrative example</p>', 'selftest.tsx')
  assert.ok(labels.includes('Illustrative'))
  assert.ok(labels.includes('Example'))
})


test('the copy lint ignores comparison operators in non-TSX sources', () => {
  assert.deepEqual(hits('if (a > 0 && body.demo !== true && b < 2)', 'selftest.mjs'), [])
})

test('the copy lint ignores comparison operators inside JSX expressions', () => {
  assert.deepEqual(hits('<div>{a > 0 && body.demo !== true && b < 2}</div>', 'selftest.tsx'), [])
})

test('an unlabelled example offer still fails the copy lint', () => {
  assert.ok(hits('<p>This example shows a sponsor card.</p>', 'selftest.tsx').includes('Example'))
  assert.ok(hits('const id = `example-${name}`', 'selftest.mjs').includes('Example'))
  assert.ok(rawHits(scrub('const offer = { example: true }')).includes('Example'))
  assert.deepEqual(hits('<p>Example sponsor card from public program info</p>', 'selftest.tsx'), [])
  assert.deepEqual(hits('<p>Example offer, not a real listing</p>', 'selftest.tsx'), [])
  assert.deepEqual(rawHits(scrub('Example sponsor card from public program info')), [])
  assert.ok(rawHits(scrub('Example sponsor card from public program info. This example shows more.')).includes('Example'))
})
