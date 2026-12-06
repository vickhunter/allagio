import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import { tryPosts } from './copy.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const artifacts = '/opt/cursor/artifacts'
const releasePng = join(root, 'public/brand/release-card/release-card.png')
const chrome = ['/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => existsSync(path))
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAYAAACNMs+9AAAAFUlEQVR42mP8z8BQz0AEYBxVSF+FABJADveWkH6oAAAAAElFTkSuQmCC', 'base64')
const fixtureDir = resolve(dirname(fileURLToPath(import.meta.url)), '../home/fixtures')
const fableAvatar = readFileSync(join(fixtureDir, 'fable-avatar.jpg'))
const fablePoster = readFileSync(join(fixtureDir, 'fable-poster.jpg'))
const jackAvatar = readFileSync(join(fixtureDir, 'jack-avatar.jpg'))
const fable = tryPosts.find((post) => post.id === 'fable')
const mcp = tryPosts.find((post) => post.id === 'mcp')
const none = tryPosts.find((post) => post.id === 'none')

function xBody(url, extra) {
  return {
    channel: 'x',
    demo: true,
    url,
    title: '',
    text: extra.text,
    image_url: '',
    image: '',
    author: extra.author,
    card_author: { name: extra.author, handle: extra.handle, avatar_url: extra.avatar || '/api/preview/img?u=avatar' },
    media: extra.media || [{ type: 'image', url: '/api/preview/img?u=poster', width: 1080, height: 1920 }],
    post_url: url,
    card_source: 'syndication',
    offer: extra.offer ?? null,
  }
}

function bodyFor(url) {
  if (url === fable.url) {
    return xBody(url, {
      author: 'Victor Motricala',
      handle: 'VictorMotricala',
      text: '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.',
      offer: { id: 'elevenlabs', name: 'ElevenLabs', blurb: 'Voice generation for creators.', listing_trust: 'joined', apply_url: 'https://elevenlabs.io/' },
    })
  }
  if (url === mcp.url) {
    return {
      channel: 'blog',
      demo: true,
      url,
      author: 'Victor Motricala',
      title: 'MCP server: cos\'è, come funziona e come usarlo davvero',
      text: 'Un MCP server collega Claude, Cursor o Grok a Gmail, Drive e al tuo CMS.',
      image_url: 'https://www.victormotricala.it/og.png',
      image: 'https://www.victormotricala.it/og.png',
      offer: { id: 'instapage', name: 'Instapage', blurb: 'Landing pages that convert.', listing_trust: 'joined', apply_url: 'https://instapage.com/' },
    }
  }
  if (url === none.url) {
    return xBody(url, {
      author: 'jack',
      handle: 'jack',
      avatar: '/api/preview/img?u=jack',
      text: 'just setting up my twttr',
      media: [],
      offer: null,
    })
  }
  if (url.includes('private.test')) return null
  return xBody(url, { author: 'Ada', handle: 'ada', text: 'A public note.', offer: null, media: [] })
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

async function openTry(width, height = 900) {
  const context = await browser.newContext({ viewport: { width, height }, reducedMotion: 'reduce' })
  const page = await context.newPage()
  let resume = () => {}
  page.route('**/api/preview/img**', (route) => {
    const target = route.request().url()
    const body = target.includes('jack') ? jackAvatar : target.includes('avatar') ? fableAvatar : fablePoster
    return route.fulfill({ status: 200, contentType: 'image/jpeg', body })
  })
  page.route('**/og.png', (route) => route.fulfill({ status: 200, contentType: 'image/png', body: png }))
  page.route('**/api/preview', async (route) => {
    const body = JSON.parse(route.request().postData() || '{}')
    const url = String(body.url || '')
    if (url.includes('private.test')) {
      await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ code: 'blocked_url', error: 'that address is not public' }) })
      return
    }
    if (url.includes('unread.test')) {
      await route.fulfill({ status: 422, contentType: 'application/json', body: JSON.stringify({ code: 'unreadable', error: 'that page could not be read' }) })
      return
    }
    if (url.includes('slow.test')) {
      await new Promise((resolve) => { resume = resolve })
    }
    const payload = bodyFor(url)
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payload) })
  })
  await page.goto(base + 'try/', { waitUntil: 'networkidle' })
  await page.locator('#try-h').waitFor()
  return { context, page, resume() { resume() } }
}

async function painted(page) {
  await page.waitForFunction(() => {
    const images = [...document.querySelectorAll('#try img')]
    return images.length > 0 && images.every((image) => image.complete && image.naturalWidth > 0)
  })
  const widths = await page.locator('#try img').evaluateAll((nodes) => nodes.map((node) => node.naturalWidth))
  assert.ok(widths.every((width) => width > 0))
}

test('the paste box, three chips, and both widths stay clear', { timeout: 180_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page } = await openTry(width, width === 390 ? 844 : 900)
    const section = page.locator('#try')
    assert.equal(await section.getByText('Test mode, no money moves.').count(), 1)
    assert.equal(await section.locator('[data-try-chip]').count(), 3)
    assert.equal(await section.locator('[data-x-card], [data-pasted-card]').count(), 0)
    assert.match(await section.locator('[data-try-next]').innerText(), /Paste a public post link and press Enter/)
    assert.equal(await section.getByText('Acme').count(), 0)
    assert.equal(await section.getByText('Example offer, not a real listing').count(), 0)
    const axe = await new AxeBuilder({ page }).include('#try').analyze()
    assert.deepEqual(axe.violations, [])
    const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
    assert.ok(scrollWidth <= width + 1, `scroll ${scrollWidth} at ${width}`)
    await context.close()
  }
})

test('Enter and the three chips draw the card, the second post, and the no-offer state', { timeout: 180_000 }, async () => {
  const { context, page } = await openTry(1440)
  const section = page.locator('#try')
  await section.locator('#try-url').fill(fable.url)
  await section.locator('#try-url').press('Enter')
  await section.locator('[data-x-card]').waitFor()
  await painted(page)
  assert.match(await section.innerText(), /ElevenLabs/)
  assert.match(await section.innerText(), /Fermat/)
  assert.equal(await section.locator('[data-x-offer] a').getAttribute('href'), 'https://elevenlabs.io/')
  assert.equal(await section.locator('details').count(), 1)
  assert.equal(/(^|[^h])ref=/.test(await section.innerHTML()), false)
  await page.locator('#try').screenshot({ path: join(artifacts, 'd178-try-1440.png') })

  await section.locator('[data-try-chip="mcp"]').click()
  await section.locator('[data-pasted-card]').waitFor()
  await painted(page)
  assert.match(await section.innerText(), /come funziona/)
  assert.match(await section.innerText(), /Instapage/)
  assert.equal(await section.locator('#try-url').inputValue(), mcp.url)

  await section.locator('[data-try-chip="none"]').click()
  await section.locator('[data-try-empty-offer]').waitFor()
  await painted(page)
  assert.match(await section.locator('[data-try-empty-offer]').innerText(), /No offer for this post yet/)
  assert.match(await section.locator('[data-try-next]').innerText(), /Paste another public post/)
  assert.equal(await section.locator('[data-labelled-offer], [data-sponsored-placement]').count(), 0)
  assert.equal(await section.getByText('Acme').count(), 0)
  assert.equal(await section.locator('[data-x-card]').count(), 1)
  await page.locator('#try').screenshot({ path: join(artifacts, 'd178-try-nomatch-1440.png') })
  await context.close()

  const narrow = await openTry(390, 844)
  await narrow.page.locator('[data-try-chip="fable"]').click()
  await narrow.page.locator('[data-x-card]').waitFor()
  await painted(narrow.page)
  const narrowAxe = await new AxeBuilder({ page: narrow.page }).include('#try').analyze()
  assert.deepEqual(narrowAxe.violations, [])
  await narrow.page.locator('#try').screenshot({ path: join(artifacts, 'd178-try-390.png') })
  await narrow.page.locator('[data-try-chip="none"]').click()
  await narrow.page.locator('[data-try-empty-offer]').waitFor()
  await painted(narrow.page)
  await narrow.page.locator('#try').screenshot({ path: join(artifacts, 'd178-try-nomatch-390.png') })
  const nomatchAxe = await new AxeBuilder({ page: narrow.page }).include('#try').analyze()
  assert.deepEqual(nomatchAxe.violations, [])
  await narrow.context.close()
})

test('a private or unreadable post names the next step and draws no card', { timeout: 120_000 }, async () => {
  const { context, page } = await openTry(390, 844)
  const section = page.locator('#try')
  await section.locator('#try-url').fill('https://private.test/post')
  await section.locator('#try-url').press('Enter')
  await section.locator('[data-try-issue]').waitFor()
  assert.match(await section.locator('[data-try-issue]').innerText(), /not public/)
  assert.match(await section.locator('[data-try-next]').innerText(), /Paste a public post link/)
  assert.equal(await section.locator('[data-x-card], [data-pasted-card]').count(), 0)

  await section.locator('#try-url').fill('https://unread.test/post')
  await section.locator('button[type="submit"]').click()
  await section.locator('[data-try-issue]').waitFor()
  assert.match(await section.innerText(), /could not be read/)
  assert.match(await section.locator('[data-try-next]').innerText(), /Paste a different public post/)
  assert.equal(await section.locator('[data-x-card], [data-pasted-card]').count(), 0)

  const slow = await openTry(390, 844)
  await slow.page.locator('#try-url').fill('https://slow.test/post')
  await slow.page.locator('#try-url').press('Enter')
  await slow.page.getByText('Reading that post.').waitFor()
  assert.match(await slow.page.locator('[data-try-next]').innerText(), /when the read finishes/)
  slow.resume()
  await slow.context.close()
  await context.close()
})

test('the release card is 1200 by 675', { timeout: 60_000 }, async () => {
  const context = await browser.newContext({ viewport: { width: 1200, height: 675 }, deviceScaleFactor: 1 })
  const page = await context.newPage()
  await page.goto(base + 'brand/release-card/card.html', { waitUntil: 'networkidle' })
  const box = await page.locator('#release-card').boundingBox()
  assert.equal(Math.round(box.width), 1200)
  assert.equal(Math.round(box.height), 675)
  assert.equal(await page.locator('[data-slot="bullet"]').count(), 3)
  assert.match(await page.locator('[data-slot="promise"]').innerText(), /native card/)
  const lines = await page.locator('[data-slot="promise"]').evaluate((el) => {
    const height = el.getBoundingClientRect().height
    const line = parseFloat(getComputedStyle(el).lineHeight)
    return height / line
  })
  assert.ok(lines <= 3.05, `promise wraps to ${lines} lines`)
  const widths = await page.locator('#release-card > div').evaluateAll((nodes) => nodes.map((node) => node.getBoundingClientRect().width))
  const share = widths[0] / (widths[0] + widths[1])
  assert.ok(share > 0.52 && share < 0.58, `left column share ${share}`)
  await page.locator('#release-card').screenshot({ path: join(artifacts, 'd178-release-card.png') })
  await page.locator('#release-card').screenshot({ path: releasePng })
  await context.close()
})
