import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const artifacts = '/opt/cursor/artifacts'
const chrome = ['/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => existsSync(path))
const fableUrl = 'https://x.com/VictorMotricala/status/2120200364754432397'
const fableText = '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.'
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAYAAACNMs+9AAAAFUlEQVR42mP8z8BQz0AEYBxVSF+FABJADveWkH6oAAAAAElFTkSuQmCC', 'base64')
const fixtureDir = resolve(dirname(fileURLToPath(import.meta.url)), 'fixtures')
const fableAvatar = readFileSync(join(fixtureDir, 'fable-avatar.jpg'))
const fablePoster = readFileSync(join(fixtureDir, 'fable-poster.jpg'))
const jackAvatar = readFileSync(join(fixtureDir, 'jack-avatar.jpg'))
const fableAvatarPath = '/api/preview/img?u=' + encodeURIComponent('https://pbs.twimg.com/profile_images/2053128582281531400/H6sLwFSx_normal.jpg')
const fablePosterPath = '/api/preview/img?u=' + encodeURIComponent('https://pbs.twimg.com/ext_tw_video_thumb/2120200300304699392/pu/img/5QDijbX2JDzqi9cU.jpg')
const jackAvatarPath = '/api/preview/img?u=' + encodeURIComponent('https://pbs.twimg.com/profile_images/1661201415899951105/azNjKOSH_normal.jpg')
const jackUrl = 'https://x.com/jack/status/20'

function xBody(overrides) {
  return {
    channel: 'x',
    demo: true,
    url: fableUrl,
    title: '',
    text: fableText,
    image_url: '',
    image: '',
    offer: null,
    author: 'Victor Motricala',
    card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: '/api/preview/img?u=avatar' },
    media: [{ type: 'image', url: '/api/preview/img?u=fable', width: 1080, height: 1920 }],
    post_url: fableUrl,
    card_source: 'syndication',
    ...overrides,
  }
}

function payloadFor(url) {
  if (url.includes('/status/no-avatar')) {
    return xBody({
      url,
      post_url: url,
      author: 'Victor Motricala',
      card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: null },
      media: [],
      card_source: 'og',
    })
  }
  if (url.includes('/status/all-null')) {
    return xBody({
      url,
      text: null,
      title: null,
      author: null,
      card_author: null,
      media: [],
      post_url: null,
      card_source: null,
      offer: null,
    })
  }
  if (url.includes('/status/landscape')) {
    return xBody({
      url,
      post_url: url,
      media: [{ type: 'image', url: '/api/preview/img?u=wide', width: 1600, height: 900 }],
    })
  }
  if (url.includes('/status/verified')) {
    return xBody({
      url,
      post_url: url,
      text: 'Shipped the check. See @bot and #Lean.',
      created_at: new Date(Date.now() - 2 * 60 * 60 * 1000).toISOString(),
      card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: '/api/preview/img?u=avatar', verified: true },
      metrics: { replies: 12, reposts: 1200, likes: 3400000, views: 51 },
      media: [{ type: 'image', kind: 'image', url: '/api/preview/img?u=verified', width: 1200, height: 675 }],
      offer: { id: 'field', name: 'Field Notes', blurb: 'A pocket notebook.', listing_trust: 'joined', apply_url: 'https://apply.example/field' },
    })
  }
  if (url.includes('/status/unverified')) {
    return xBody({
      url,
      post_url: url,
      card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: '/api/preview/img?u=avatar', verified: false },
      metrics: { replies: 3, reposts: 0, likes: 4, views: 20 },
      media: [],
    })
  }
  if (url.includes('/status/null-metrics')) {
    return xBody({
      url,
      post_url: url,
      created_at: null,
      card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: null, verified: null },
      metrics: { replies: null, reposts: null, likes: null, views: null },
      media: [],
    })
  }
  if (url.includes('/status/video')) {
    return xBody({
      url,
      post_url: url,
      text: 'A short video for @bot.',
      created_at: '2026-11-10T17:02:13.000Z',
      card_author: { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: '/api/preview/img?u=avatar', verified: true },
      metrics: { replies: null, reposts: null, likes: null, views: null },
      media: [{ type: 'video', kind: 'video', url: '/api/preview/img?u=poster', width: 1080, height: 1920, duration_s: 55 }],
    })
  }
  if (url.includes('/status/x-no-match')) {
    return xBody({ url, post_url: url, offer: null, media: [], text: 'No listed program on this one.' })
  }
  if (url.includes('journal.test')) {
    return {
      channel: 'blog',
      demo: true,
      url,
      author: 'Post author',
      title: 'Sourdough timing',
      text: 'A crumb and a starter.',
      image_url: '',
      image: '',
      offer: null,
    }
  }
  return xBody({ url, post_url: url })
}

let server
let browser
let base

test.before(async () => {
  assert.ok(chrome, 'chrome is required')
  mkdirSync(artifacts, { recursive: true })
  server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0, hmr: false },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  base = `http://127.0.0.1:${address.port}/landing-v9/`
  browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu', '--no-sandbox'] })
})

test.after(async () => {
  await browser?.close()
  await server?.close()
})

async function openWidth(width) {
  const context = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: 'reduce' })
  const page = await context.newPage()
  const hotlinks = []
  page.on('request', (request) => {
    if (request.url().includes('twimg.com')) hotlinks.push(request.url())
  })
  await page.route('**/api/preview/img**', (route) => route.fulfill({ status: 200, contentType: 'image/png', body: png }))
  await page.route('**/api/preview', async (route) => {
    const body = JSON.parse(route.request().postData() || '{}')
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(payloadFor(String(body.url || ''))),
    })
  })
  await page.goto(base, { waitUntil: 'networkidle' })
  await page.addStyleTag({ content: 'header{display:none !important}' })
  const section = page.locator('#post-preview')
  await section.scrollIntoViewIfNeeded()
  return { context, page, section, hotlinks }
}

async function imagesLoaded(page) {
  const widths = await page.locator('#post-preview img:visible').evaluateAll((nodes) => nodes.map((node) => node.naturalWidth))
  for (const width of widths) assert.ok(width > 0, `naturalWidth ${width}`)
}

function jpegFor(requestUrl) {
  if (requestUrl.includes('H6sLwFSx')) return fableAvatar
  if (requestUrl.includes('5QDijbX2JDzqi9cU')) return fablePoster
  if (requestUrl.includes('azNjKOSH')) return jackAvatar
  return null
}

async function openPainted(width) {
  const context = await browser.newContext({ viewport: { width, height: 1400 }, reducedMotion: 'reduce' })
  const page = await context.newPage()
  await page.route('**/api/preview/img**', (route) => {
    const body = jpegFor(route.request().url())
    if (!body) return route.fulfill({ status: 404, contentType: 'application/json', body: '{"code":"image_unavailable"}' })
    return route.fulfill({
      status: 200,
      contentType: 'image/jpeg',
      headers: {
        'cache-control': 'public, max-age=45',
        'content-length': String(body.length),
        'content-security-policy': "default-src 'none'; sandbox",
        'x-content-type-options': 'nosniff',
      },
      body,
    })
  })
  await page.route('**/api/preview', async (route) => {
    const posted = JSON.parse(route.request().postData() || '{}')
    const url = String(posted.url || '')
    const jack = url.includes('/jack/status/20')
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(xBody({
        url,
        post_url: url,
        text: jack ? 'just setting up my twttr' : fableText,
        author: jack ? 'jack' : 'Victor Motricala',
        card_author: jack
          ? { name: 'jack', handle: 'jack', avatar_url: jackAvatarPath }
          : { name: 'Victor Motricala', handle: 'VictorMotricala', avatar_url: fableAvatarPath },
        media: jack ? [] : [{ type: 'image', url: fablePosterPath, width: 1080, height: 1920 }],
        offer: jack ? null : {
          id: 'eleven',
          name: 'ElevenLabs Creator Affiliate Program',
          blurb: 'A program that fits this post.',
          listing_trust: 'joined',
          apply_url: 'https://programs.test/eleven',
        },
      })),
    })
  })
  await page.goto(base, { waitUntil: 'networkidle' })
  await page.addStyleTag({ content: 'header{display:none !important}' })
  const section = page.locator('#post-preview')
  await section.scrollIntoViewIfNeeded()
  return { context, page, section }
}

async function decodedImages(page, count) {
  const card = page.locator('[data-x-card]')
  await page.waitForFunction((expected) => document.querySelectorAll('[data-x-card] img').length === expected, count)
  const imgs = card.locator('img')
  assert.equal(await imgs.count(), count)
  for (let i = 0; i < count; i++) {
    const img = imgs.nth(i)
    await img.evaluate((el) => el.decode())
    const naturalWidth = await img.evaluate((el) => el.naturalWidth)
    assert.ok(naturalWidth > 0, `naturalWidth ${naturalWidth}`)
    assert.equal(await img.isVisible(), true)
  }
}

async function axeClean(page) {
  const result = await new AxeBuilder({ page }).include('#post-preview').analyze()
  assert.deepEqual(result.violations.map((item) => item.id), [])
}

test('no paste shows example', { timeout: 180_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page } = await openWidth(width)
    try {
      const example = page.locator('[data-priya-card]')
      await example.waitFor()
      assert.equal(await example.locator('[data-priya-label]').innerText(), 'Example')
      assert.match(await example.innerText(), /Priya/)
      assert.match(await example.innerText(), /@priya_ships/)
      assert.match(await example.innerText(), /agent negotiation/i)
      assert.equal(await example.locator('a, button').count(), 0)
      assert.equal(await example.locator('[data-sponsored-placement]').count(), 0)
      assert.equal(await page.locator('[data-pasted-card]').count(), 0)
      assert.equal(await page.locator('[data-default-feed-slot]').count(), 1)
      await axeClean(page)
    } finally {
      await context.close()
    }
  }
})

test('X post with image', { timeout: 180_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page, section, hotlinks } = await openWidth(width)
    try {
      await page.getByLabel('Paste a post URL').fill(fableUrl)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const xCard = page.locator('[data-x-card]')
      await xCard.waitFor()
      await xCard.locator('img[alt="Image from this post"]').waitFor()
      await imagesLoaded(page)
      const xText = await xCard.innerText()
      assert.match(xText, /Victor Motricala/)
      assert.match(xText, /@VictorMotricala/)
      assert.match(xText, /Fermat/)
      assert.equal(await xCard.locator(`a[href="${fableUrl}"]`).getAttribute('rel'), 'noopener noreferrer')
      assert.equal(await page.locator('[data-priya-card]').count(), 0)
      assert.equal(await page.locator('[data-default-feed]:visible').count(), 0)
      const frame = xCard.locator('[data-x-media]')
      const box = await frame.boundingBox()
      const cap = width === 390 ? 420 : 510
      assert.ok(box && box.height <= cap + 1, `portrait media height ${box && box.height} at ${width}`)
      assert.ok(box.height > 160)
      assert.equal(await frame.locator('img').evaluate((img) => getComputedStyle(img).objectFit), 'cover')
      assert.equal(await frame.locator('img').evaluate((img) => getComputedStyle(img).objectPosition), '50% 0%')
      assert.equal(hotlinks.length, 0)
      await axeClean(page)
      await section.screenshot({ path: `${artifacts}/d169-x-image-${width}.png` })

      await page.getByLabel('Paste a post URL').fill('https://x.com/VictorMotricala/status/landscape')
      await page.getByRole('button', { name: 'Preview this post' }).click()
      await xCard.locator('[data-x-media] img[src*="u=wide"]').waitFor()
      const wide = await xCard.locator('[data-x-media]').boundingBox()
      assert.ok(wide && Math.abs(wide.width / wide.height - 16 / 9) < 0.2, `landscape ratio at ${width}`)
      assert.ok(wide.height <= cap + 1)
    } finally {
      await context.close()
    }
  }
})

test('X post with no avatar', { timeout: 180_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page, hotlinks } = await openWidth(width)
    try {
      const noAvatarUrl = 'https://x.com/VictorMotricala/status/no-avatar'
      await page.getByLabel('Paste a post URL').fill(noAvatarUrl)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const xCard = page.locator('[data-x-card]')
      await xCard.getByText('VM', { exact: true }).waitFor()
      assert.equal(await xCard.locator('img').count(), 0)
      assert.match(await xCard.innerText(), /@VictorMotricala/)
      assert.equal(hotlinks.length, 0)

      await page.getByLabel('Paste a post URL').fill('https://x.com/VictorMotricala/status/all-null')
      await page.getByRole('button', { name: 'Preview this post' }).click()
      await xCard.waitFor()
      assert.equal(await xCard.locator('a').count(), 0)
      assert.equal(await xCard.locator('img').count(), 0)
      assert.equal(await xCard.locator('[data-labelled-offer-label]').innerText(), 'Example offer, not a real listing')
      await axeClean(page)
    } finally {
      await context.close()
    }
  }
})

test('Fable and jack images paint at both widths', { timeout: 180_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page, section } = await openPainted(width)
    try {
      await page.getByLabel('Paste a post URL').fill(fableUrl)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const card = page.locator('[data-x-card]')
      await card.waitFor()
      await decodedImages(page, 2)
      await section.screenshot({ path: `${artifacts}/fable-paste-${width}.png` })
      await page.getByLabel('Paste a post URL').fill(jackUrl)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      await card.getByText('just setting up my twttr').waitFor()
      await decodedImages(page, 1)
    } finally {
      await context.close()
    }
  }
})

test('no match shows labelled example offer with no CTA', { timeout: 180_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page, section } = await openWidth(width)
    try {
      await page.getByRole('tab', { name: 'Blog' }).click()
      await page.getByLabel('Paste a post URL').fill('https://journal.test/no-match')
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const blog = page.locator('[data-pasted-card][data-channel-card="blog"]')
      await blog.waitFor()
      const offer = blog.locator('[data-labelled-offer]')
      const offerText = await offer.innerText()
      assert.match(offerText, /^Example offer, not a real listing/)
      assert.equal(await offer.locator('[data-labelled-offer-name]').textContent(), 'Acme Deploy')
      assert.equal(await offer.locator('[data-labelled-offer-line]').textContent(), 'Deploy previews in one click')
      assert.equal(await offer.locator('[data-labelled-offer-terms]').textContent(), '20% recurring on paid plans')
      assert.equal(await offer.locator('[data-labelled-offer-chip]').textContent(), 'Sponsored')
      assert.equal(await offer.locator('a, button, [href], [tabindex]').count(), 0)
      assert.equal(await blog.locator('[data-sponsored-placement]').count(), 0)
      const html = await offer.innerHTML()
      assert.equal(html.includes('apply_url'), false)
      assert.equal(html.includes('http'), false)
      await axeClean(page)
      await section.screenshot({ path: `${artifacts}/d169-no-match-${width}.png` })
    } finally {
      await context.close()
    }
  }
})

async function pasteX(page, url) {
  await page.getByRole('tab', { name: 'X' }).click()
  await page.getByLabel('Paste a post URL').fill(url)
  await page.getByRole('button', { name: 'Preview this post' }).click()
  const card = page.locator('[data-x-card]')
  await card.waitFor()
  return card
}

test('verified post', { timeout: 180_000 }, async () => {
  const { context, page } = await openWidth(390)
  try {
    const card = await pasteX(page, 'https://x.com/VictorMotricala/status/verified')
    await card.locator('[data-x-verified]').waitFor()
    assert.match(await card.innerText(), /Victor Motricala/)
    assert.match(await card.innerText(), /2h/)
    assert.equal(await card.locator('[data-x-token="mention"]').innerText(), '@bot')
    assert.equal(await card.locator('[data-x-token="hash"]').innerText(), '#Lean')
    assert.equal(await card.locator('[data-x-token="mention"]').evaluate((node) => node.tagName), 'SPAN')
    assert.equal(await card.locator('[data-x-metric="replies"] .sr-only').innerText(), '12 replies')
    assert.equal(await card.locator('[data-x-metric="reposts"] [aria-hidden="true"]').last().innerText(), '1.2K')
    assert.equal(await card.locator('[data-x-metric="likes"] [aria-hidden="true"]').last().innerText(), '3.4M')
    assert.equal(await card.locator(`a[href="https://apply.example/field"]`).count(), 1)
    assert.equal(await card.locator('[data-x-preview-label]').innerText(), 'Preview on Allagio')
    assert.equal(await card.innerText().then((text) => text.includes('𝕏')), false)
    await imagesLoaded(page)
    await axeClean(page)
  } finally {
    await context.close()
  }
})

test('unverified post', { timeout: 180_000 }, async () => {
  const { context, page } = await openWidth(390)
  try {
    const card = await pasteX(page, 'https://x.com/VictorMotricala/status/unverified')
    await card.getByText('@VictorMotricala').waitFor()
    assert.equal(await card.locator('[data-x-verified]').count(), 0)
    await imagesLoaded(page)
  } finally {
    await context.close()
  }
})

test('metrics null shows icons only', { timeout: 180_000 }, async () => {
  const { context, page } = await openWidth(390)
  try {
    const card = await pasteX(page, 'https://x.com/VictorMotricala/status/null-metrics')
    const row = card.locator('[data-x-actions]')
    await row.waitFor()
    assert.equal(await row.locator('[data-x-metric]').count(), 4)
    assert.equal(/\d/.test(await row.innerText()), false)
    assert.equal(await card.locator('time').count(), 0)
    await imagesLoaded(page)
    await axeClean(page)
  } finally {
    await context.close()
  }
})

test('video post', { timeout: 180_000 }, async () => {
  const { context, page } = await openWidth(1440)
  try {
    const card = await pasteX(page, 'https://x.com/VictorMotricala/status/video')
    await card.locator('[data-x-play]').waitFor()
    assert.equal(await card.locator('[data-x-duration]').innerText(), '0:55')
    assert.equal(await card.locator('[data-x-media]').evaluate((node) => getComputedStyle(node).borderTopWidth), '1px')
    assert.match(await card.locator('time').innerText(), /10 Nov/)
    const frame = card.locator('[data-x-media]')
    const box = await frame.boundingBox()
    assert.ok(box && box.height <= 511 && box.height > 160)
    assert.equal(await frame.locator('img').evaluate((img) => getComputedStyle(img).objectPosition), '50% 0%')
    await imagesLoaded(page)
    await axeClean(page)
  } finally {
    await context.close()
  }
})

test('no match', { timeout: 180_000 }, async () => {
  const { context, page } = await openWidth(390)
  try {
    const card = await pasteX(page, 'https://x.com/VictorMotricala/status/x-no-match')
    const offer = card.locator('[data-labelled-offer]')
    await offer.waitFor()
    assert.match(await offer.innerText(), /Example offer, not a real listing/)
    assert.equal(await offer.locator('a, button').count(), 0)
    assert.equal(await offer.locator('[data-labelled-offer-name]').innerText(), 'Acme Deploy')
    await axeClean(page)
  } finally {
    await context.close()
  }
})
