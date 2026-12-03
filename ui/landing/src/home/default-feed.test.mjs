import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { approvedOfferNames, defaultFeed, feedFor, feedOffer, parseDefaultOffers } from './default-feed.mjs'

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

test('the proposed feed pairs only the approved posts with joined program names', () => {
  assert.deepEqual(defaultFeed.map((item) => item.offerName), ['Brevo', 'Later', 'Leadpages', 'Instapage', 'ElevenLabs'])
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
    assert.equal(approvedOfferNames.includes(item.offerName), true, item.offerName)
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
  assert.equal(feedOffer(post, {}), null)
  assert.equal(feedOffer(post, { brevo: { blurb: 'Email.', applyUrl: '' } }).applyUrl, '')
  assert.equal(feedOffer(post, { brevo: { blurb: 'Email.', applyUrl: 'https://programs.test/brevo' } }).applyUrl, 'https://programs.test/brevo')
  assert.equal(feedOffer(post, parseDefaultOffers({ offers: [{ key: 'brevo', listing_trust: 'unverified', apply_url: 'https://programs.test/brevo' }] })), null)
  const parsed = parseDefaultOffers({
    offers: [{ key: 'brevo', listing_trust: 'joined', blurb: 'Email.', apply_url: 'javascript:alert(1)' }],
  })
  assert.equal(feedOffer(post, parsed).applyUrl, '')
  assert.equal(feedOffer(post, parsed).name, 'Brevo')
  const named = parseDefaultOffers({
    offers: [{ key: 'brevo', name: 'Brevo Mail', listing_trust: 'joined', blurb: 'Email.', apply_url: '' }],
  })
  assert.equal(feedOffer(post, named).name, 'Brevo Mail')
  assert.equal(feedOffer(post, named).applyUrl, '')
})

test('built landing output has no affiliate apply URL literal and neither banned post', () => {
  const files = [
    ...walk(join(landing, 'src'), (name) => /\.(mjs|ts|tsx)$/.test(name) && !name.endsWith('.test.mjs')),
    ...walk(build, (name) => /\.(html|js|mjs)$/.test(name)),
  ]
  const failures = []
  for (const path of files) {
    const body = readFileSync(path, 'utf8')
    for (const literal of [...applyLiterals, ...bannedPosts]) {
      if (body.includes(literal)) failures.push(`${relative(repo, path)}: ${literal}`)
    }
  }
  assert.deepEqual(failures, [])
})
