import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { blogCardLines, previewView, showCardTitle } from './preview-contract.mjs'
import { sectionCopy, sectionFailsCopyLint } from './preview-section.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../../..')
const xUrl = 'https://x.com/VictorMotricala/status/2122427873642332320'

function cardBody(overrides = {}) {
  return {
    channel: 'x',
    author: 'Post author',
    text: 'The public post text.',
    title: 'The public post text.',
    image_url: 'https://images.example/post.jpg',
    image: 'https://images.example/post.jpg',
    url: xUrl,
    demo: true,
    offer: null,
    ...overrides,
  }
}

test('a joined offer is the only sponsored line, and the CTA is the server apply url', () => {
  const view = previewView('x', 200, cardBody({
    offer: { id: 'offer-1', name: 'Field Notes', blurb: 'A pocket notebook.', listing_trust: 'joined', apply_url: 'https://apply.example/field' },
  }))
  assert.equal(view.kind, 'card')
  assert.deepEqual(view.lines, ['Post author', 'The public post text.', 'Sponsored', 'Field Notes', 'A pocket notebook.'])
  assert.equal(view.applyUrl, 'https://apply.example/field')
  assert.equal(view.card.imageUrl, 'https://images.example/post.jpg')
  assert.equal(view.card.offer.applyUrl, 'https://apply.example/field')
})

test('a title that opens the text is not drawn, and a blog keeps its og title', () => {
  const xText = 'June: "stay tuned."\n\nNovember: it is live.'
  const xView = previewView('x', 200, cardBody({
    title: 'June: "stay tuned."',
    text: xText,
    author: 'Victor Motricala',
  }))
  assert.equal(showCardTitle('x', 'June: "stay tuned."', xText), false)
  assert.equal(showCardTitle('x', 'A different headline', xText), false)
  assert.deepEqual(xView.lines, ['Victor Motricala', xText])
  assert.equal(xView.lines.filter((line) => line === 'June: "stay tuned."').length, 0)
  assert.equal(xView.lines.includes('Offer slot'), false)

  const blogTitle = 'Connectors for Claude'
  const blogText = 'The article opens with a different sentence.'
  const blogView = previewView('blog', 200, cardBody({
    channel: 'blog',
    title: blogTitle,
    text: blogText,
    author: 'Victor Motricala',
  }))
  assert.equal(showCardTitle('blog', blogTitle, blogText), true)
  assert.deepEqual(blogView.lines, ['Victor Motricala', blogTitle, blogText])
  assert.equal(blogView.lines.includes('Offer slot'), false)

  const opening = 'The article opens with this sentence.'
  const repeated = previewView('blog', 200, cardBody({
    channel: 'blog',
    title: opening,
    text: `${opening}\n\nThe rest of the post.`,
    author: 'Victor Motricala',
  }))
  assert.equal(showCardTitle('blog', opening, `${opening}\n\nThe rest of the post.`), true)
  assert.equal(repeated.lines.filter((line) => line === opening).length, 1)
  assert.equal(repeated.lines.includes('The rest of the post.'), true)
})

const blogChromeTitle = 'Connettori Claude e plugin: quali attivare e come funzionano'
const blogChrome = `${blogChromeTitle}

Indice

░░░░░░░░░░░░░░░░░░░░ 0%

15 min di lettura

Condividi

ai

${blogChromeTitle}

Cosa sono i connettori e i plugin di Claude, come funzionano con MCP, quali attivare per il marketing e cosa include il piano Free.

Autore

Victor Motricala

Data

27 Nov 2026

Lettura

15 min

Indice

Aggiornato il 27 novembre 2026

I connettori di Claude sono i collegamenti che fanno leggere e usare a Claude i tuoi strumenti di lavoro.`

test('a blog card drops page chrome and keeps at most three lines', () => {
  const lines = blogCardLines(blogChromeTitle, blogChrome)
  assert.equal(lines.length <= 3, true)
  assert.deepEqual(lines, [
    '15 min di lettura',
    'Cosa sono i connettori e i plugin di Claude, come funzionano con MCP, quali attivare per il marketing e cosa include il piano Free.',
    '27 Nov 2026',
  ])
  for (const chrome of ['Indice', 'Condividi', 'ai', 'Autore', 'Victor Motricala', 'Data', 'Lettura', '15 min', '0%', blogChromeTitle]) {
    assert.equal(lines.includes(chrome), false, chrome)
  }
  const view = previewView('blog', 200, cardBody({
    channel: 'blog',
    title: blogChromeTitle,
    text: blogChrome,
    author: 'Victor Motricala',
    image_url: 'https://images.example/cover.jpg',
  }))
  assert.equal(view.card.imageUrl, 'https://images.example/cover.jpg')
  assert.equal(view.lines.includes(blogChromeTitle), true)
  assert.equal(view.lines.filter((line) => line === blogChromeTitle).length, 1)
  assert.equal(view.lines.includes('Offer slot'), false)
  assert.equal(view.lines.includes('Indice'), false)
})

test('a missing offer leaves the slot and never invents a link', () => {
  const view = previewView('blog', 200, cardBody({ channel: 'blog', offer: null, image_url: '', image: '' }))
  assert.equal(view.kind, 'card')
  assert.equal(view.lines.includes('Sponsored'), false)
  assert.equal(view.lines.includes('Offer slot'), false)
  assert.equal(view.applyUrl, '')
  assert.equal(view.card.imageUrl, '')
})

test('an offer that is not joined does not draw a sponsored line', () => {
  const view = previewView('x', 200, cardBody({
    offer: { id: 'offer-1', name: 'Field Notes', blurb: 'A pocket notebook.', listing_trust: 'unverified', apply_url: 'https://apply.example/field' },
  }))
  assert.equal(view.kind, 'card')
  assert.equal(view.card.offer, null)
  assert.equal(view.applyUrl, '')
  assert.equal(view.lines.includes('Sponsored'), false)
})

test('instagram, linkedin, pinterest, and tiktok stay unsupported with no card', () => {
  for (const [tab, channel] of [['instagram', 'instagram'], ['pinterest', 'pinterest'], ['tiktok', 'tiktok'], ['blog', 'linkedin']]) {
    const view = previewView(tab, 422, { code: 'channel_unsupported', error: 'that channel cannot be previewed', channel })
    assert.equal(view.kind, 'unsupported', tab)
    assert.match(view.lines[0], /can't be read yet/)
    assert.match(view.lines[1], /Paste a public post/)
    assert.equal(view.card, null)
  }
  const forced = previewView('instagram', 200, cardBody({ channel: 'instagram', title: 'Fake success card' }))
  assert.equal(forced.kind, 'unsupported')
  assert.equal(forced.card, null)
  assert.equal(forced.lines.join('\n').includes('Fake success card'), false)
})

test('a blog url on the x tab names the blog tab and draws no card', () => {
  const view = previewView('x', 200, cardBody({ channel: 'blog', text: 'A blog post.' }))
  assert.equal(view.kind, 'mismatch')
  assert.equal(view.card, null)
  assert.match(view.lines[0], /Blog tab/)
  assert.match(view.lines[1], /Switch to Blog/)
  assert.equal(view.lines.join('\n').includes('A blog post.'), false)
})

test('each preview error has its own next step', () => {
  const cases = [
    [400, { code: 'invalid_url' }, /post URL/, /http or https/],
    [400, { code: 'blocked_url' }, /not public/, /public post link/],
    [422, { code: 'unreadable' }, /could not be read/, /different public post/],
    [429, { code: 'rate_limited' }, /Too many tries/, /Wait a minute/],
    [500, { code: 'preview_failed' }, /did not load/, /Try the same link again/],
  ]
  for (const [status, body, message, next] of cases) {
    const view = previewView('x', status, body)
    assert.equal(view.kind, 'error', body.code)
    assert.equal(view.card, null)
    assert.match(view.lines[0], message, body.code)
    assert.match(view.lines[1], next, body.code)
  }
})

test('section copy still fails partner, official, open source, Victor, Example, and Demo', () => {
  const text = sectionCopy()
  assert.equal(sectionFailsCopyLint(text), false)
  assert.equal(/\bExample\b|\bDemo\b/i.test(text), false)
  for (const extra of ['a partner', 'our partners', 'an official post', 'open source', 'Victor', 'Example', 'Demo']) {
    assert.equal(sectionFailsCopyLint(`${text}\n${extra}`) || /\bExample\b|\bDemo\b/i.test(extra), true, extra)
  }
})

function filesUnder(dir, out = []) {
  if (!statSync(dir, { throwIfNoEntry: false })) return out
  for (const name of readdirSync(dir)) {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) filesUnder(path, out)
    else if (/\.(html|js|mjs|css)$/.test(name)) out.push(path)
  }
  return out
}

test('the hosted bundle and preview source have no referral or ref= link', () => {
  const paths = [
    ...filesUnder(join(root, 'affilio-wp/admin/build')),
    join(root, 'ui/landing/src/home/preview-contract.mjs'),
    join(root, 'ui/landing/src/home/preview-section.mjs'),
    join(root, 'ui/landing/src/components/PostPreview.tsx'),
    join(root, 'ui/landing/src/components/platform-frames.tsx'),
    join(root, 'ui/landing/src/components/PlatformShowcase.tsx'),
  ]
  const banned = /referral_link|(?:\?|&)ref=/i
  for (const path of paths) {
    const text = readFileSync(path, 'utf8')
    assert.equal(banned.test(text), false, path)
  }
})
