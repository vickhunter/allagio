import assert from 'node:assert/strict'
import { copyFileSync, existsSync, mkdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import { PNG } from 'pngjs'
import jsQR from 'jsqr'
import { feedbackHref, feedbackLabel, tryPosts } from './copy.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const releasePng = join(root, 'public/brand/release-card/release-card.png')
const chrome = ['/usr/local/bin/google-chrome', '/usr/bin/google-chrome', '/home/ubuntu/.local/bin/google-chrome'].find((path) => existsSync(path))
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
  const cleanUrl = url.split('?')[0]
  const dropOffer = url.includes('drop-offer=1')
  if (cleanUrl === fable.url) {
    return xBody(url, {
      author: 'Victor Motricala',
      handle: 'VictorMotricala',
      text: '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.',
      offer: dropOffer ? null : { id: 'elevenlabs', name: 'ElevenLabs', blurb: 'Voice generation for creators.', listing_trust: 'joined', apply_url: 'https://elevenlabs.io/' },
    })
  }
  if (cleanUrl === mcp.url) {
    return {
      channel: 'blog',
      demo: true,
      url,
      author: 'Victor Motricala',
      title: 'MCP server: cos\'è, come funziona e come usarlo davvero',
      text: 'Un MCP server collega Claude, Cursor o Grok a Gmail, Drive e al tuo CMS.',
      image_url: 'https://www.victormotricala.it/og.png',
      image: 'https://www.victormotricala.it/og.png',
      offer: dropOffer ? null : { id: 'instapage', name: 'Instapage', blurb: 'Landing pages that convert.', listing_trust: 'joined', apply_url: 'https://instapage.com/' },
    }
  }
  if (cleanUrl === none.url) {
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

test('a curated post with no live offer gets a labelled public-info example', { timeout: 120_000 }, async () => {
  const { context, page } = await openTry(390, 844)
  const section = page.locator('#try')
  await section.locator('#try-url').fill(`${fable.url}?drop-offer=1`)
  await section.locator('#try-url').press('Enter')
  await section.locator('[data-x-card]').waitFor()
  await painted(page)
  assert.match(await section.innerText(), /ElevenLabs/)
  assert.match(await section.innerText(), /Example sponsor card from public program info/)
  assert.match(await section.locator('[data-try-example-offer]').innerText(), /No live affiliate link is attached yet/)
  assert.equal(await section.locator('[data-x-offer] a').getAttribute('href'), 'https://elevenlabs.io/affiliates')
  assert.equal(await section.locator('[data-try-empty-offer]').count(), 0)
  await page.screenshot({ path: join(artifacts, 'd185-try-390-example-offer.png') })
  await context.close()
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

const shareDir = join(root, 'public/share')
const painLine = "I post every day and nobody pays me for it. I don't have a week to chase sponsors."
const yesLine = 'Nothing goes live until you say yes. Test mode, no money moves.'
const ctaLine = 'Paste a public post. See what your agent would offer.'

function decodeQr(name) {
  const png = PNG.sync.read(readFileSync(join(shareDir, name)))
  const code = jsQR(new Uint8ClampedArray(png.data), png.width, png.height)
  return { width: png.width, height: png.height, data: code ? code.data : '' }
}

test('try is one-handed at 390', { timeout: 180_000 }, async () => {
  const { context, page } = await openTry(390, 844)
  const input = page.locator('#try-url')
  const submit = page.locator('#try button[type=submit]')
  const inputBox = await input.boundingBox()
  const submitBox = await submit.boundingBox()
  assert.ok(inputBox && submitBox)
  assert.equal(await page.evaluate(() => window.scrollY), 0)
  assert.ok(inputBox.y + inputBox.height <= 844, `input bottom ${inputBox.y + inputBox.height}`)
  assert.ok(submitBox.y + submitBox.height <= 844, `submit bottom ${submitBox.y + submitBox.height}`)
  const fontSize = await input.evaluate((el) => parseFloat(getComputedStyle(el).fontSize))
  assert.ok(fontSize >= 16, `input font ${fontSize}`)
  assert.ok(inputBox.height >= 44, `input height ${inputBox.height}`)
  assert.ok(submitBox.height >= 44, `submit height ${submitBox.height}`)
  await page.screenshot({ path: join(artifacts, 'd185-try-390-empty.png') })
  await page.locator('[data-try-chip="fable"]').click()
  await page.locator('[data-try-card]').waitFor()
  await painted(page)
  const fit = await page.evaluate(() => ({
    scroll: document.documentElement.scrollHeight,
    view: document.documentElement.clientHeight,
    y: window.scrollY,
  }))
  assert.equal(fit.y, 0)
  assert.ok(fit.scroll <= fit.view + 1, `result scroll ${fit.scroll} view ${fit.view}`)
  const card = await page.locator('[data-try-card]').boundingBox()
  assert.ok(card && card.y + card.height <= fit.view + 1, `card bottom ${card && card.y + card.height}`)
  await page.screenshot({ path: join(artifacts, 'd185-try-390-result.png') })
  await context.close()

  const wide = await openTry(1440, 900)
  await wide.page.screenshot({ path: join(artifacts, 'd185-try-1440-empty.png') })
  await wide.page.locator('[data-try-chip="fable"]').click()
  await wide.page.locator('[data-try-card]').waitFor()
  await painted(wide.page)
  await wide.page.locator('#try').screenshot({ path: join(artifacts, 'd185-try-1440-result.png') })
  await wide.context.close()
})

test('padova share link or QR opens /try?ref=padova', { timeout: 120_000 }, async () => {
  for (const name of ['padova-square.png', 'padova-story.png']) {
    const qr = decodeQr(name)
    assert.equal(qr.data, 'https://allagio.dev/try?ref=padova', name)
    if (name.endsWith('square.png')) assert.deepEqual([qr.width, qr.height], [1080, 1080])
    if (name.endsWith('story.png')) assert.deepEqual([qr.width, qr.height], [1080, 1920])
    const html = readFileSync(join(shareDir, name.replace(/\.png$/, '.html')), 'utf8')
    assert.ok(html.includes(painLine) && html.includes(yesLine) && html.includes(ctaLine))
    assert.ok(html.includes('What your followers would see.'))
    assert.ok(html.includes('ElevenLabs') && html.includes('Voice generation for creators.') && html.includes('Sponsored') && html.includes('See the offer'))
    assert.equal(/\bExample\b/.test(html), false)
    copyFileSync(join(shareDir, name), join(artifacts, name))
  }
  const { context, page } = await openTry(390, 844)
  await page.goto(base + 'try/?ref=padova', { waitUntil: 'networkidle' })
  await page.locator('#try-h').waitFor()
  const url = new URL(page.url())
  assert.equal(url.searchParams.get('ref'), 'padova')
  assert.equal(await page.locator('#try-url').isVisible(), true)
  assert.equal(await page.locator('#try button[type=submit]').isVisible(), true)
  assert.equal(await page.evaluate(() => sessionStorage.getItem('or_source')), 'padova')
  await context.close()
})

test('ambassador 9:16 and A5 use ref=amb', { timeout: 60_000 }, async () => {
  for (const name of ['amb-story.png', 'amb-a5.png']) {
    const qr = decodeQr(name)
    assert.equal(qr.data, 'https://allagio.dev/try?ref=amb', name)
    copyFileSync(join(shareDir, name), join(artifacts, name))
  }
  const story = decodeQr('amb-story.png')
  assert.deepEqual([story.width, story.height], [1080, 1920])
  const storyHtml = readFileSync(join(shareDir, 'amb-story.html'), 'utf8')
  const a5Html = readFileSync(join(shareDir, 'amb-a5.html'), 'utf8')
  for (const html of [storyHtml, a5Html]) {
    assert.ok(html.includes(painLine) && html.includes(yesLine) && html.includes(ctaLine))
    assert.ok(html.includes('https://allagio.dev/try?ref=amb'))
    assert.ok(html.includes('What your followers would see.'))
    assert.equal(/\bExample\b/.test(html), false)
  }
  const pdf = readFileSync(join(shareDir, 'amb-a5.pdf'))
  const box = pdf.toString('latin1').match(/\/MediaBox \[([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)\]/)
  assert.ok(box, 'A5 page box')
  const widthPt = Number(box[3]) - Number(box[1])
  const heightPt = Number(box[4]) - Number(box[2])
  assert.ok(Math.abs(widthPt - (148 / 25.4) * 72) < 2, `A5 width ${widthPt}`)
  assert.ok(Math.abs(heightPt - (210 / 25.4) * 72) < 2, `A5 height ${heightPt}`)
  const { context, page } = await openTry(390, 844)
  await page.goto(base + 'try/?ref=amb', { waitUntil: 'networkidle' })
  await page.locator('#try-h').waitFor()
  assert.equal(new URL(page.url()).searchParams.get('ref'), 'amb')
  assert.equal(await page.locator('#try-url').isVisible(), true)
  assert.equal(await page.evaluate(() => sessionStorage.getItem('or_source')), 'amb')
  await context.close()
})

test('feedback link collects no email', { timeout: 60_000 }, async () => {
  const { context, page } = await openTry(1440)
  const link = page.locator('[data-try-feedback]')
  assert.equal((await link.innerText()).trim(), feedbackLabel)
  const href = await link.getAttribute('href')
  assert.equal(href, feedbackHref)
  assert.equal(/mailto:/i.test(href || ''), false)
  assert.equal(await page.locator('input[type="email"]').count(), 0)
  assert.equal(await page.locator('form').evaluateAll((nodes) => nodes.some((node) => /mailto:/i.test(node.getAttribute('action') || ''))), false)
  const yml = readFileSync(resolve(root, '../../.github/ISSUE_TEMPLATE/try-feedback.yml'), 'utf8')
  assert.match(yml, /What you pasted/)
  assert.match(yml, /What you expected/)
  assert.match(yml, /What happened/)
  assert.match(yml, /\bDevice\b/)
  assert.equal(/type:\s*email|id:\s*email/i.test(yml), false)
  const readme = readFileSync(join(shareDir, 'README.md'), 'utf8')
  assert.ok(readme.includes(feedbackHref))
  assert.equal(/mailto:/i.test(readme), false)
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
