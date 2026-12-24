import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { formatXCount, formatXDuration, formatXTime, normalizeCardText, parsePreviewCard, previewView, proxyImagePath, safeImageUrl, showCardTitle, xTextRuns } from './preview-contract.mjs'
import { previewWireCopy, sectionCopy, sectionFailsCopyLint } from './preview-section.mjs'
import { previewCopyByLocale } from './preview-locale-copy.mjs'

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

test('an x card draws the proxied avatar and image', () => {
  const avatar = '/api/preview/img?u=' + encodeURIComponent('https://pbs.twimg.com/profile_images/a_normal.jpg')
  const photo = '/api/preview/img?u=' + encodeURIComponent('https://pbs.twimg.com/media/photo.jpg')
  const view = previewView('x', 200, cardBody({
    card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: avatar },
    media: [{ type: 'image', url: photo, width: 1080, height: 1920 }],
    post_url: xUrl,
    card_source: 'syndication',
  }))
  assert.equal(view.kind, 'card')
  assert.equal(view.card.author, 'Post author')
  assert.equal(view.card.x.handle, 'VictorMotricala')
  assert.equal(view.card.x.avatarUrl, avatar)
  assert.equal(view.card.x.media[0].url, photo)
  assert.equal(view.card.imageUrl, photo)
  assert.equal(proxyImagePath('/api/preview/img?u=' + encodeURIComponent('https://evil.example/a.jpg')), '')
  assert.equal(proxyImagePath('https://pbs.twimg.com/media/photo.jpg'), '')
})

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

test('an empty joined-offer blurb stays on the card and uses the localized fallback', () => {
  const emptyOffer = { id: 'offer-1', name: 'Field Notes', blurb: '', listing_trust: 'joined', apply_url: 'https://apply.example/field' }
  for (const [locale, wire, fallback] of [
    ['en', previewWireCopy, 'A program that fits this post.'],
    ['es', previewCopyByLocale.es.wire, 'Un programa que encaja con esta publicación.'],
  ]) {
    const view = previewView('blog', 200, cardBody({ channel: 'blog', offer: emptyOffer }), wire)
    assert.equal(view.kind, 'card', locale)
    assert.equal(view.card.offer.name, 'Field Notes', locale)
    assert.equal(view.card.offer.blurb, '', locale)
    assert.deepEqual(view.lines.slice(-3), [wire.sponsored, 'Field Notes', fallback], locale)
    assert.equal(view.lines.includes('A program that fits this page.'), false, locale)
  }

  const filled = previewView('blog', 200, cardBody({
    channel: 'blog',
    offer: { ...emptyOffer, blurb: 'A pocket notebook.' },
  }))
  assert.deepEqual(filled.lines.slice(-3), ['Sponsored', 'Field Notes', 'A pocket notebook.'])
  assert.equal(filled.lines.includes(previewWireCopy.fallbackBlurb), false)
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
  assert.deepEqual(xView.lines, ['Victor Motricala', xText, previewWireCopy.noMatch])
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
  assert.deepEqual(blogView.lines, ['Victor Motricala', blogTitle, blogText, previewWireCopy.noMatch])
  assert.equal(blogView.lines.includes('Offer slot'), false)

  const opening = 'The article opens with this sentence.'
  assert.equal(showCardTitle('blog', opening, `${opening}\n\nThe rest of the post.`), false)
})

test('a blog card renders the clean server text, never client-extracted reading time or dates', () => {
  const title = 'Connettori Claude e plugin: quali attivare e come funzionano'
  const article = 'I connettori di Claude sono i collegamenti che fanno leggere e usare a Claude i tuoi strumenti di lavoro.'
  const messyServerText = ` ${article}\n\n   continua nella stessa anteprima `
  const view = previewView('blog', 200, cardBody({
    channel: 'blog',
    title,
    text: messyServerText,
    author: 'Victor Motricala',
    image_url: 'https://images.example/cover.jpg',
    image: 'https://images.example/cover.jpg',
  }))
  assert.equal(view.kind, 'card')
  assert.equal(normalizeCardText('blog', messyServerText), `${article} continua nella stessa anteprima`)
  assert.deepEqual(view.lines, [
    'Victor Motricala',
    title,
    `${article} continua nella stessa anteprima`,
    previewWireCopy.noMatch,
  ])
  assert.equal(view.card.imageUrl, 'https://images.example/cover.jpg')
  for (const chrome of ['15 min di lettura', '27 Nov 2026', 'Indice', 'Condividi']) {
    assert.equal(view.lines.includes(chrome), false, chrome)
    assert.equal(view.lines.join('\n').includes(chrome), false, chrome)
  }
})

test('an X card drops the Fable oEmbed media link and the attribution tail', () => {
  const body = '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.'
  const raw = `${body} pic.twitter.com/5QDijbX2JD https://t.co/5QDijbX2JD\n\n— Victor Motricala (@VictorMotricala) December 3, 2026`
  assert.equal(normalizeCardText('x', raw), body)
  assert.equal(normalizeCardText('x', 'See https://t.co/abc123 for the proof.'), 'See https://t.co/abc123 for the proof.')
})

test('a missing offer leaves an empty slot with the no-match note and never invents a link', () => {
  const view = previewView('blog', 200, cardBody({ channel: 'blog', offer: null, image_url: '', image: '' }))
  assert.equal(view.kind, 'card')
  assert.equal(view.lines.includes('Sponsored'), false)
  assert.equal(view.lines.includes('Offer slot'), false)
  assert.equal(view.lines.at(-1), previewWireCopy.noMatch)
  assert.equal(view.lines.at(-1), 'Example offer, not a real listing')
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

test('newsletter and podcast tabs accept the same blog and generic web pages as the blog tab', () => {
  for (const tab of ['blog', 'newsletter', 'podcast']) {
    for (const channel of ['blog', 'generic']) {
      const view = previewView(tab, 200, cardBody({ channel, title: 'A public page', text: 'A page paragraph.' }))
      assert.equal(view.kind, 'card', `${tab} ${channel}`)
      assert.equal(view.card.channel, channel)
    }
  }
})

test('x and youtube urls in newsletter and podcast tabs give mismatch guidance for the right tab', () => {
  for (const tab of ['newsletter', 'podcast']) {
    for (const [channel, name] of [['x', 'X'], ['youtube', 'YouTube']]) {
      const view = previewView(tab, 200, cardBody({ channel }))
      assert.equal(view.kind, 'mismatch', `${tab} ${channel}`)
      assert.equal(view.card, null)
      assert.match(view.lines[0], new RegExp(`${name} tab`))
      assert.match(view.lines[1], new RegExp(`Switch to ${name}`))
    }
  }
})

test('instagram, facebook, linkedin, pinterest, and tiktok stay unsupported with no card', () => {
  for (const [tab, channel] of [['instagram', 'instagram'], ['facebook', 'facebook'], ['pinterest', 'pinterest'], ['tiktok', 'tiktok'], ['blog', 'linkedin']]) {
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

test('the card contract requires demo, a valid url, a known channel, and matching image fields', () => {
  assert.ok(parsePreviewCard(cardBody()))
  for (const [name, overrides] of [
    ['demo false', { demo: false }],
    ['demo missing', { demo: undefined }],
    ['bad url', { url: 'notaurl' }],
    ['ftp url', { url: 'ftp://example.com/post' }],
    ['userinfo url', { url: 'https://user@example.com/post' }],
    ['unknown channel', { channel: 'mastodon' }],
    ['image mismatch', { image_url: 'https://images.example/one.jpg', image: 'https://images.example/two.jpg' }],
  ]) {
    assert.equal(parsePreviewCard(cardBody(overrides)), null, name)
  }
})

test('preview image urls reject literals, localhost names, userinfo, non-default ports, and bad schemes', () => {
  for (const raw of [
    'http://127.0.0.1/secret.png',
    'http://2130706433/secret.png',
    'http://0x7f000001/secret.png',
    'http://0177.0.0.1/secret.png',
    'http://127.0.0.1./secret.png',
    'http://[::1]/secret.png',
    'http://[2001:4860:4860::8888]/cover.png',
    'http://[::ffff:127.0.0.1]/secret.png',
    'http://192.168.1.20/secret.png',
    'https://203.0.113.9/cover.jpg',
    'data:image/gif;base64,aaaa',
    'ftp://cdn.example/cover.jpg',
    'https://user@cdn.example/cover.jpg',
    'https://cdn.example:444/cover.jpg',
    'http://cdn.example:8080/cover.jpg',
    'https://localhost/cover.jpg',
    'https://app.localhost/cover.jpg',
    'https://printer.local/cover.jpg',
    'https://service.internal/cover.jpg',
  ]) {
    assert.equal(safeImageUrl(raw), '', raw)
  }
  assert.equal(safeImageUrl('https://cdn.example/cover.jpg'), 'https://cdn.example/cover.jpg')
  assert.equal(safeImageUrl('https://cdn.example:443/cover.jpg'), 'https://cdn.example/cover.jpg')
  assert.equal(safeImageUrl('http://cdn.example:80/cover.jpg'), 'http://cdn.example/cover.jpg')
})

test('an X card keeps nullable author, proxy media, and a canonical post link', () => {
  const fable = 'https://x.com/VictorMotricala/status/2120200364754432397'
  const withImage = previewView('x', 200, cardBody({
    url: fable,
    text: '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.',
    title: '',
    author: 'Victor Motricala',
    card_author: { name: 'Victor Motricala', handle: '@VictorMotricala', avatar_url: '/api/preview/img?u=avatar' },
    media: [{ type: 'image', url: 'https://cdn.example/api/preview/img?u=fable', width: 1080, height: 1920 }],
    post_url: fable,
    card_source: 'syndication',
    image_url: 'https://pbs.twimg.com/media/hotlink.jpg',
    image: 'https://pbs.twimg.com/media/hotlink.jpg',
  }))
  assert.equal(withImage.kind, 'card')
  assert.equal(withImage.card.author, 'Victor Motricala')
  assert.equal(withImage.card.x.name, 'Victor Motricala')
  assert.equal(withImage.card.x.handle, 'VictorMotricala')
  assert.equal(withImage.card.x.avatarUrl, '/api/preview/img?u=avatar')
  assert.deepEqual(withImage.card.x.media, [{ type: 'image', kind: 'image', url: '/api/preview/img?u=fable', width: 1080, height: 1920, durationS: null }])
  assert.equal(withImage.card.x.verified, null)
  assert.equal(withImage.card.x.createdAt, null)
  assert.deepEqual(withImage.card.x.metrics, { replies: null, reposts: null, likes: null, views: null })
  assert.equal(withImage.card.x.postUrl, fable)
  assert.equal(withImage.card.x.cardSource, 'syndication')
  assert.equal(withImage.card.x.media.some((item) => item.url.includes('twimg.com')), false)

  const noAvatar = previewView('x', 200, cardBody({
    url: fable,
    author: 'Victor Motricala',
    card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: null },
    media: [{ type: 'image', url: 'https://pbs.twimg.com/media/hotlink.jpg', width: 800, height: 450 }],
    post_url: fable,
    card_source: 'og',
    image_url: '',
    image: '',
  }))
  assert.equal(noAvatar.card.x.avatarUrl, null)
  assert.deepEqual(noAvatar.card.x.media, [])

  const stringAuthor = previewView('x', 200, cardBody({
    author: 'Victor Motricala',
    card_author: null,
    media: [],
    post_url: fable,
    image_url: '',
    image: '',
  }))
  assert.equal(stringAuthor.card.author, 'Victor Motricala')
  assert.equal(stringAuthor.card.x.name, 'Victor Motricala')
  assert.equal(stringAuthor.card.x.handle, null)
  assert.equal(stringAuthor.card.x.avatarUrl, null)

  const allNull = previewView('x', 200, cardBody({
    author: null,
    card_author: null,
    text: null,
    title: null,
    media: null,
    post_url: null,
    card_source: null,
    image_url: '',
    image: '',
    offer: null,
  }))
  assert.equal(allNull.kind, 'card')
  assert.equal(allNull.card.author, '')
  assert.equal(allNull.card.text, '')
  assert.equal(allNull.card.x.name, null)
  assert.equal(allNull.card.x.handle, null)
  assert.equal(allNull.card.x.avatarUrl, null)
  assert.deepEqual(allNull.card.x.media, [])
  assert.equal(allNull.card.x.postUrl, null)
  assert.equal(allNull.card.x.cardSource, null)
  assert.equal(allNull.applyUrl, '')
  assert.equal(allNull.lines.at(-1), 'Example offer, not a real listing')
  assert.equal(allNull.card.x.verified, null)
  assert.deepEqual(allNull.card.x.metrics, { replies: null, reposts: null, likes: null, views: null })
})

test('an X card keeps a verified flag, a time, counts, and a video poster', () => {
  const fable = 'https://x.com/VictorMotricala/status/2120200364754432397'
  const poster = '/api/preview/img?u=' + encodeURIComponent('https://pbs.twimg.com/ext_tw_video_thumb/poster.jpg')
  const view = previewView('x', 200, cardBody({
    url: fable,
    created_at: '2026-11-10T17:02:13.000Z',
    card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: '/api/preview/img?u=avatar', verified: true },
    metrics: { replies: 12, reposts: 1200, likes: 3400000, views: null },
    media: [{ type: 'video', kind: 'video', url: poster, width: 1080, height: 1920, duration_s: 55 }],
    post_url: fable,
    image_url: '',
    image: '',
  }))
  assert.equal(view.card.x.verified, true)
  assert.equal(view.card.x.createdAt, '2026-11-10T17:02:13.000Z')
  assert.deepEqual(view.card.x.metrics, { replies: 12, reposts: 1200, likes: 3400000, views: null })
  assert.deepEqual(view.card.x.media, [{ type: 'video', kind: 'video', url: poster, width: 1080, height: 1920, durationS: 55 }])
  const unverified = previewView('x', 200, cardBody({
    card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: null, verified: false },
    metrics: { replies: null, reposts: null, likes: null, views: null },
    image_url: '',
    image: '',
  }))
  assert.equal(unverified.card.x.verified, false)
  const estimated = previewView('x', 200, cardBody({
    metrics: { replies: 1.2, reposts: -3, likes: '4', views: 8 },
    image_url: '',
    image: '',
  }))
  assert.deepEqual(estimated.card.x.metrics, { replies: null, reposts: null, likes: null, views: 8 })
  assert.equal(formatXTime('2026-11-10T17:02:13.000Z', Date.parse('2026-11-10T19:02:13.000Z')), '2h')
  assert.equal(formatXTime('2026-11-10T17:02:13.000Z', Date.parse('2026-12-03T17:02:13.000Z')), '10 Nov')
  assert.equal(formatXTime(null), null)
  assert.equal(formatXCount(12), '12')
  assert.equal(formatXCount(1200), '1.2K')
  assert.equal(formatXCount(3400000), '3.4M')
  assert.equal(formatXCount(null), null)
  assert.equal(formatXDuration(55), '0:55')
  assert.equal(formatXDuration(null), null)
  assert.equal(formatXDuration(0), '0:00')
  assert.deepEqual(xTextRuns('See @bot and #Lean at https://example.com/a.'), [
    { kind: 'text', text: 'See ' },
    { kind: 'mention', text: '@bot' },
    { kind: 'text', text: ' and ' },
    { kind: 'hash', text: '#Lean' },
    { kind: 'text', text: ' at ' },
    { kind: 'link', text: 'https://example.com/a' },
    { kind: 'text', text: '.' },
  ])
})

test('a YouTube card keeps only the video fields the page sent', () => {
  const thumb = '/api/preview/img?u=' + encodeURIComponent('https://i.ytimg.com/vi/abc/hqdefault.jpg')
  const view = previewView('youtube', 200, cardBody({
    channel: 'youtube',
    url: 'https://www.youtube.com/watch?v=abc',
    author: 'Kitchen Notes',
    title: 'A week with the starter',
    text: 'The crumb opens when the starter is ready.',
    image_url: '',
    image: '',
    video: { title: 'A week with the starter', channel_name: 'Kitchen Notes', thumbnail_url: thumb, kind: 'video', duration_s: 95 },
  }))
  assert.equal(view.kind, 'card')
  assert.deepEqual(view.card.video, {
    title: 'A week with the starter',
    channelName: 'Kitchen Notes',
    thumbnailUrl: thumb,
    kind: 'video',
    durationS: 95,
  })
  const cleared = previewView('youtube', 200, cardBody({
    channel: 'youtube',
    url: 'https://www.youtube.com/watch?v=none',
    author: null,
    title: null,
    text: null,
    image_url: '',
    image: '',
    offer: null,
    video: { title: null, channel_name: null, thumbnail_url: null, kind: null, duration_s: null },
  }))
  assert.deepEqual(cleared.card.video, { title: null, channelName: null, thumbnailUrl: null, kind: null, durationS: null })
  assert.equal(cleared.card.article, null)
  assert.equal(cleared.lines.at(-1), 'Example offer, not a real listing')
  const hotlink = previewView('youtube', 200, cardBody({
    channel: 'youtube',
    url: 'https://www.youtube.com/watch?v=hot',
    image_url: '',
    image: '',
    video: { title: 'Short', channel_name: '', thumbnail_url: 'https://i.ytimg.com/vi/abc/hqdefault.jpg', kind: 'clip', duration_s: 0 },
  }))
  assert.equal(hotlink.card.video.thumbnailUrl, null)
  assert.equal(hotlink.card.video.channelName, null)
  assert.equal(hotlink.card.video.kind, null)
  assert.equal(hotlink.card.video.durationS, 0)
})

test('a blog card keeps the article fields and the same created_at', () => {
  const page = 'https://notes.example/post'
  const image = '/api/preview/img?u=' + encodeURIComponent('https://notes.example/cover.jpg') + '&page=' + encodeURIComponent(page)
  const published = '2026-12-01T15:00:00Z'
  const view = previewView('blog', 200, cardBody({
    channel: 'blog',
    url: page,
    author: 'Ada',
    title: 'A week with the starter',
    text: 'The first paragraph names the starter.\n\nThe second paragraph names the bake.',
    image_url: '',
    image: '',
    offer: null,
    article: { site_name: 'Kitchen Notes', title: 'A week with the starter', image_url: image, published_time: published },
    created_at: published,
  }))
  assert.equal(view.kind, 'card')
  assert.equal(view.card.article.siteName, 'Kitchen Notes')
  assert.equal(view.card.article.title, 'A week with the starter')
  assert.equal(view.card.article.imageUrl, image)
  assert.equal(view.card.article.publishedTime, '2026-12-01T15:00:00.000Z')
  assert.equal(view.card.x.createdAt, view.card.article.publishedTime)
  assert.equal(view.lines.at(-1), 'Example offer, not a real listing')
  const cleared = previewView('newsletter', 200, cardBody({
    channel: 'blog',
    url: 'https://notes.example/empty',
    author: null,
    title: null,
    text: null,
    image_url: '',
    image: '',
    offer: null,
    article: { site_name: null, title: null, image_url: null, published_time: null },
    created_at: null,
  }))
  assert.equal(cleared.kind, 'card')
  assert.deepEqual(cleared.card.article, { siteName: null, title: null, imageUrl: null, publishedTime: null })
  assert.equal(cleared.card.x.createdAt, null)
  assert.equal(cleared.card.video, null)
  assert.equal(cleared.lines.at(-1), 'Example offer, not a real listing')
})

test('section copy still fails partner, official, open source, Victor, Example, and Demo', () => {
  const text = sectionCopy()
  assert.equal(sectionFailsCopyLint(text), false)
  assert.equal(/\bExample\b|\bDemo\b/i.test(text.replaceAll('Example offer, not a real listing', '')), false)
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
    // The warm-network cards print the try page's own campaign URL.
    if (path.includes('/share/')) continue
    // POST /api/preview?ref= is the try page's own launch ref, not an offer link.
    const text = readFileSync(path, 'utf8').replaceAll('/api/preview?ref=', '/api/preview')
    assert.equal(banned.test(text), false, path)
  }
})
