import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { defaultFeed, feedFor, feedOffer, parseDefaultOffers } from './default-feed.mjs'

const landing = join(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = join(landing, '../..')
const build = join(repo, 'affilio-wp/admin/build')

const applyLiterals = [
  'https://www.brevo.com/partners/affiliates/',
  'https://later.com/affiliate-program/',
  'https://ap.leadpages.com/',
  'https://instapage.com/affiliate',
  'https://elevenlabs.io/affiliates',
]
const bannedPosts = [
  '2122427873642332320',
  'codice-sconto-grok-bot',
]

function walk(dir, accept, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist' || name === 'generated') continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) walk(path, accept, out)
    else if (accept(name, path)) out.push(path)
  }
  return out
}

test('the proposed feed lists the five posts and leaves the offer pairing to the server', () => {
  const source = readFileSync(new URL('./default-feed.mjs', import.meta.url), 'utf8')
  assert.equal(source.includes('offerKey'), false)
  assert.equal(source.includes('offerName'), false)
  assert.deepEqual(feedFor('blog').map((item) => item.url), [
    'https://www.victormotricala.it/ai/connettori-plugin-claude',
    'https://www.victormotricala.it/ai/cursor-meetup-h-farm',
    'https://www.victormotricala.it/ai/qwen-4-max',
    'https://www.victormotricala.it/ai/mcp-server',
  ])
  assert.deepEqual(feedFor('x').map((item) => item.url), [
    'https://x.com/VictorMotricala/status/2120200364754432397',
  ])
  for (const channel of ['instagram', 'pinterest', 'tiktok', 'linkedin', 'youtube', 'newsletter', 'podcast']) {
    assert.deepEqual(feedFor(channel), [], channel)
  }
  for (const item of defaultFeed) {
    assert.equal(item.title.length > 0, true)
    assert.equal(item.author, 'Victor Motricala')
    assert.match(item.dateLabel, /^\d{1,2} Nov 2026$/)
    for (const banned of bannedPosts) assert.equal(item.url.includes(banned), false, banned)
    assert.equal(JSON.stringify(item).includes('apply_url'), false)
    assert.equal(JSON.stringify(item).includes('applyUrl'), false)
  }
})

test('a default offer keeps the post and hides the link unless the server joined it', () => {
  const post = defaultFeed[0]
  const pairings = [{ url: post.url + '?utm_source=x', key: 'brevo' }]
  assert.equal(feedOffer(post, {}, pairings), null)
  assert.equal(feedOffer(post, { brevo: { name: '', blurb: 'Email.', applyUrl: '' } }, pairings), null)
  assert.equal(feedOffer(post, { brevo: { name: 'Brevo', blurb: 'Email.', applyUrl: 'https://programs.test/brevo' } }, pairings).applyUrl, 'https://programs.test/brevo')
  assert.equal(feedOffer(post, parseDefaultOffers({ offers: [{ key: 'brevo', name: 'Brevo', listing_trust: 'unverified', apply_url: 'https://programs.test/brevo' }] }), pairings), null)
  const parsed = parseDefaultOffers({
    offers: [{ key: 'brevo', name: 'Brevo', listing_trust: 'joined', blurb: 'Email.', apply_url: 'javascript:alert(1)' }],
  })
  assert.equal(feedOffer(post, parsed, pairings).applyUrl, '')
  assert.equal(feedOffer(post, parsed, pairings).name, 'Brevo')
  const named = parseDefaultOffers({
    offers: [{ key: 'brevo', name: 'Brevo Mail', listing_trust: 'joined', blurb: 'Email.', apply_url: '' }],
  })
  assert.equal(feedOffer(post, named, pairings).name, 'Brevo Mail')
  assert.equal(feedOffer(post, named, pairings).applyUrl, '')
  assert.equal(feedOffer(post, named, []), null)
})

const labelledOfferSentences = [
  'Example sponsor card from public program info',
  'Example offer, not a real listing',
]

function feedLiteralHits(body) {
  const labelled = labelledOfferSentences.some((sentence) => body.includes(sentence))
  const watched = labelled ? bannedPosts : [...applyLiterals, ...bannedPosts]
  return watched.filter((literal) => body.includes(literal))
}

test('built landing output has no affiliate apply URL literal and neither banned post', () => {
  const files = [
    ...walk(join(landing, 'src'), (name) => /\.(mjs|ts|tsx)$/.test(name) && !name.endsWith('.test.mjs')),
    ...walk(build, (name) => /\.(html|js|mjs)$/.test(name)),
  ]
  const failures = []
  for (const path of files) {
    const body = readFileSync(path, 'utf8')
    for (const literal of feedLiteralHits(body)) failures.push(`${relative(repo, path)}: ${literal}`)
  }
  assert.deepEqual(failures, [])
})

test('an unlabelled program URL fails and a labelled public-info card does not', () => {
  const url = 'https://elevenlabs.io/affiliates'
  assert.deepEqual(feedLiteralHits(url), [url])
  assert.deepEqual(feedLiteralHits(`${url}\nExample sponsor card from public program info`), [])
  assert.deepEqual(feedLiteralHits(`${url}\nExample offer, not a real listing`), [])
  assert.deepEqual(feedLiteralHits(`Example sponsor card from public program info\n2122427873642332320`), ['2122427873642332320'])
  assert.deepEqual(feedLiteralHits(`https://later.com/affiliate-program/`), ['https://later.com/affiliate-program/'])
})
