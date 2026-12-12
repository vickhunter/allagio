import assert from 'node:assert/strict'
import { existsSync, mkdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import AxeBuilder from '@axe-core/playwright'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const require = createRequire(resolve(root, 'package.json'))
const { chromium } = require('playwright-core')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAYAAACNMs+9AAAAFUlEQVR42mP8z8BQz0AEYBxVSF+FABJADveWkH6oAAAAAElFTkSuQmCC', 'base64')
const thumb = '/api/preview/img?u=' + encodeURIComponent('https://i.ytimg.com/vi/abc/hqdefault.jpg')
const cover = '/api/preview/img?u=' + encodeURIComponent('https://notes.example/cover.jpg') + '&page=' + encodeURIComponent('https://notes.example/post')
const published = '2026-12-01T15:00:00Z'
const joined = {
  id: 'kitchen',
  name: 'Kitchen Notes',
  blurb: 'A notebook for the long bake.',
  listing_trust: 'joined',
  apply_url: 'https://programs.example/kitchen',
}

function base(overrides) {
  return {
    demo: true,
    author: 'Ada',
    title: 'A week with the starter',
    text: 'The first paragraph names the starter.\n\nThe second paragraph names the bake.',
    image_url: '',
    image: '',
    offer: joined,
    ...overrides,
  }
}

function payloadFor(url) {
  if (url.includes('x.com') || url.includes('twitter.com')) {
    return base({
      channel: 'x',
      url,
      author: 'Priya',
      title: '',
      text: 'Shipped the new CI pipeline today. Build time went from 14 minutes to 4.',
      offer: joined,
      card_author: { name: 'Priya', handle: 'priya_ships', verified: false },
      created_at: published,
      metrics: { replies: 4, reposts: 2, likes: 18, views: 90 },
      media: [],
      post_url: url,
    })
  }
  if (url.includes('youtu')) {
    const empty = url.includes('empty')
    const none = url.includes('none')
    const zero = url.includes('zero')
    const broken = url.includes('broken')
    return base({
      channel: 'youtube',
      url,
      author: empty ? null : 'Kitchen Notes',
      title: empty ? null : 'A week with the starter',
      text: empty ? null : url.includes('repeat') ? 'A week with the starter\n\nKitchen Notes' : 'The crumb opens when the starter is ready.',
      offer: empty || none ? null : joined,
      video: {
        title: empty ? null : 'A week with the starter',
        channel_name: empty ? null : 'Kitchen Notes',
        thumbnail_url: empty ? null : broken ? '/api/preview/img?u=broken' : thumb,
        kind: empty ? null : 'video',
        duration_s: empty ? null : zero ? 0 : 95,
      },
    })
  }
  const empty = url.includes('empty')
  const none = url.includes('none')
  return base({
    channel: 'blog',
    url,
    author: empty ? null : 'Ada',
    title: empty ? null : 'A week with the starter',
    text: empty ? null : 'The first paragraph names the starter.\n\nThe second paragraph names the bake.',
    offer: empty || none ? null : joined,
    article: {
      site_name: empty ? null : 'Kitchen Notes',
      title: empty ? null : 'A week with the starter',
      image_url: empty ? null : cover,
      published_time: empty ? null : published,
    },
    created_at: empty ? null : published,
  })
}

let server
let browser

test.before(async () => {
  assert.ok(chrome, 'chrome is required')
  mkdirSync(artifacts, { recursive: true })
  server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0, hmr: false },
    plugins: [{
      name: 'social-fixture',
      configureServer(viteServer) {
        viteServer.middlewares.use('/landing-v9/social-fixture', (_req, res) => {
          res.setHeader('content-type', 'text/html; charset=utf-8')
          res.end('<!doctype html><html><body><div id="root"></div><script type="module" src="/landing-v9/src/home/social-fixture.tsx"></script></body></html>')
        })
      },
    }],
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu', '--no-sandbox'] })
  server.base = `http://127.0.0.1:${address.port}/landing-v9/`
})

test.after(async () => {
  await browser?.close()
  await server?.close()
})

async function open(width) {
  const context = await browser.newContext({ viewport: { width, height: 1200 }, reducedMotion: 'reduce' })
  const page = await context.newPage()
  await page.route('**/api/preview/img**', (route) => {
    if (route.request().url().includes('broken')) return route.fulfill({ status: 404, contentType: 'text/plain', body: '' })
    return route.fulfill({ status: 200, contentType: 'image/png', body: png })
  })
  await page.route('**/api/preview', async (route) => {
    const body = JSON.parse(route.request().postData() || '{}')
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payloadFor(String(body.url || ''))) })
  })
  await page.goto(server.base, { waitUntil: 'networkidle' })
  await page.addStyleTag({ content: 'header{display:none !important}' })
  const section = page.locator('#post-preview')
  await section.scrollIntoViewIfNeeded()
  return { context, page, section }
}

async function shot(locator, path) {
  let last
  for (let attempt = 0; attempt < 4; attempt++) {
    try {
      await locator.screenshot({ path })
      return
    } catch (error) {
      last = error
      if (!String(error).includes('EAGAIN')) throw error
      await new Promise((resolve) => setTimeout(resolve, 250 * (attempt + 1)))
    }
  }
  throw last
}

async function paste(page, tab, url) {
  await page.getByRole('tab', { name: tab }).click()
  await page.getByLabel('Paste a post URL').fill(url)
  await page.getByRole('button', { name: 'Preview this post' }).click()
}

async function axeClean(page) {
  const result = await new AxeBuilder({ page }).include('#post-preview').analyze()
  assert.deepEqual(result.violations.map((item) => item.id), [])
}

function noZeroMetric(text) {
  assert.equal(text.includes(' 0'), false, text)
  assert.equal(/\b0:00\b/.test(text), false, text)
}

async function assertNoMatch(card) {
  const offer = card.locator('[data-labelled-offer]')
  await offer.waitFor()
  assert.equal(await offer.locator('[data-labelled-offer-label]').innerText(), 'Example offer, not a real listing')
  assert.equal(await offer.locator('a, button, [href]').count(), 0)
  assert.equal(await card.locator('[data-sponsored-placement]').count(), 0)
  assert.match(await card.locator('[data-preview-label]').innerText(), /Preview on Allagio/)
}

async function assertAllNull(card) {
  await card.locator('[data-labelled-offer-label]').waitFor()
  assert.equal(await card.locator('[data-duration], [data-x-metric], [data-metric], time, [data-card-text]').count(), 0)
  assert.equal(await card.locator('[data-media-frame] img').count(), 0)
  assert.equal(await card.locator('[data-media-frame]').count() > 0 || await card.getAttribute('data-channel-card') === 'podcast', true)
  noZeroMetric(await card.innerText())
  await assertNoMatch(card)
}

test('example channels render a caption card with no link and no counts', { timeout: 60_000 }, async () => {
  const context = await browser.newContext({ reducedMotion: 'reduce' })
  const page = await context.newPage()
  try {
    const errors = []
    page.on('pageerror', (error) => errors.push(String(error)))
    page.on('console', (message) => { if (message.type() === 'error') errors.push(message.text()) })
    await page.goto(server.base + 'social-fixture', { waitUntil: 'networkidle' })
    if (await page.locator('[data-social-card]').count() === 0) {
      throw new Error(`${errors.join('\n')}\n${await page.content()}`)
    }
    for (const [surface, name] of [['instagram', 'Instagram'], ['facebook', 'Facebook'], ['pinterest', 'Pinterest'], ['tiktok', 'TikTok']]) {
      const card = page.locator(`[data-social-card][data-channel-card="${surface}"]`)
      await card.waitFor()
      const text = await card.innerText()
      assert.match(text, new RegExp(name))
      assert.match(text, /Preview on Allagio/)
      assert.match(text, /Example offer, not a real listing/)
      assert.match(text, /sponsored/i)
      assert.equal(await card.locator('a, button, [href]').count(), 0, surface)
      assert.equal(await card.locator('[data-duration], [data-x-metric], [data-metric]').count(), 0, surface)
      noZeroMetric(text)
    }
  } finally {
    await context.close()
  }
})

test('native cards follow the preview contract at 390 and 1440', { timeout: 300_000 }, async () => {
  for (const width of [390, 1440]) {
    const { context, page, section } = await open(width)
    try {
      const layouts = [
        ['X', 'x', '[data-x-negotiation]', 0, 0],
        ['YouTube', 'youtube', '[data-youtube-play]', 0, 0],
        ['Newsletter', 'newsletter', '[data-newsletter-head]', 0, 0],
        ['Podcast', 'podcast', '[data-podcast-head]', 0, 0],
        ['Instagram', 'instagram', '[data-ig-actions]', 1.25, 420],
        ['Facebook', 'facebook', '[data-fb-reactions]', 9 / 16, 500],
        ['Pinterest', 'pinterest', '[data-pin-creator]', 1.5, 420],
        ['TikTok', 'tiktok', '[data-tiktok-rail]', 16 / 9, 420],
      ]
      const markers = layouts.map((row) => row[2])
      for (const [name, id, marker, ratio, max] of layouts) {
        await page.getByRole('tab', { name }).click()
        const card = page.locator(`[data-layout="${id}"]`)
        await card.waitFor()
        const priya = page.locator('[data-priya-card]')
        assert.equal(await priya.locator(marker).count(), 1, `${id} marker`)
        for (const other of markers) {
          if (other === marker) continue
          assert.equal(await priya.locator(other).count(), 0, `${id} also has ${other}`)
        }
        assert.equal(await priya.locator('[data-priya-label]').innerText(), 'Example')
        assert.match(await priya.innerText(), /Priya/)
        assert.match(await priya.innerText(), /@priya_ships/)
        if (id === 'x') assert.match(await priya.innerText(), /agent negotiation/i)
        else {
          assert.equal(/agent negotiation/i.test(await priya.innerText()), false, id)
          assert.match(await priya.innerText(), /Preview on Allagio/)
          assert.match(await priya.innerText(), /sponsored/i)
        }
        if (ratio) {
          const box = await card.locator('[data-media-frame]').boundingBox()
          assert.ok(box && box.width > 40, id)
          const got = box.height / box.width
          assert.ok(Math.abs(got - ratio) < 0.12, `${id} ratio ${got.toFixed(3)} at ${width}`)
          if (width === 1440) assert.ok(box.width <= max + 1, `${id} media width ${box.width}`)
        }
        const file = ['instagram', 'facebook', 'pinterest', 'tiktok'].includes(id) ? `d173-${id}-${width}.png` : `d173-${id}-pre-${width}.png`
        await shot(priya, `${artifacts}/${file}`)
      }
      await page.getByRole('tab', { name: 'Blog' }).click()
      const blogExample = page.locator('[data-priya-card]')
      await blogExample.waitFor()
      assert.match(await blogExample.innerText(), /agent negotiation/i)
      await shot(blogExample, `${artifacts}/d173-blog-pre-${width}.png`)

      await paste(page, 'YouTube', 'https://www.youtube.com/watch?v=full')
      const youtube = page.locator('[data-youtube-card]')
      await youtube.locator('[data-duration]').waitFor()
      const youtubeText = await youtube.innerText()
      assert.match(youtubeText, /YouTube/)
      assert.match(youtubeText, /Kitchen Notes/)
      assert.match(youtubeText, /A week with the starter/)
      assert.match(youtubeText, /Preview on Allagio/)
      assert.equal(await youtube.locator('[data-duration]').innerText(), '1:35')
      assert.equal(await youtube.locator('[data-sponsored-label]').first().textContent(), 'Sponsored')
      assert.equal(await youtube.locator('a').getAttribute('rel'), 'sponsored nofollow noreferrer')
      assert.equal(await youtube.locator('a').getAttribute('href'), 'https://programs.example/kitchen')
      assert.equal(/(?:\?|&)ref=/.test(await youtube.innerHTML()), false)
      await youtube.locator('img').evaluate((img) => img.decode())
      await axeClean(page)
      await shot(youtube, `${artifacts}/d173-youtube-${width}.png`)

      await paste(page, 'YouTube', 'https://www.youtube.com/watch?v=empty')
      await assertAllNull(youtube)
      assert.equal(await youtube.locator('[data-platform-name]').innerText(), 'YouTube')
      await axeClean(page)
      await shot(youtube, `${artifacts}/d173-youtube-null-${width}.png`)

      await paste(page, 'YouTube', 'https://www.youtube.com/watch?v=none')
      await assertNoMatch(youtube)
      assert.match(await youtube.innerText(), /A week with the starter/)

      await paste(page, 'YouTube', 'https://www.youtube.com/watch?v=zero')
      await youtube.locator('[data-sponsored-placement] a').waitFor()
      assert.equal(await youtube.locator('[data-duration]').count(), 0)
      noZeroMetric(await youtube.locator('[data-media-frame]').innerText())

      await paste(page, 'YouTube', 'https://www.youtube.com/watch?v=repeat')
      await page.waitForFunction(() => {
        const card = document.querySelector('[data-youtube-card]')
        return card && card.querySelector('[data-video-title]') && !card.querySelector('[data-card-text]')
      })
      assert.equal((await youtube.innerText()).split('A week with the starter').length - 1, 1)
      assert.equal(await youtube.locator('[data-video-channel]').count(), 1)

      await paste(page, 'YouTube', 'https://www.youtube.com/watch?v=broken')
      await youtube.locator('[data-duration]').waitFor()
      await page.waitForFunction(() => document.querySelector('[data-youtube-card] [data-media-frame] img') === null)
      assert.equal(await youtube.locator('[data-media-frame]').getAttribute('role'), 'img')

      await paste(page, 'Blog', 'https://notes.example/post')
      const blog = page.locator('[data-blog-card]')
      await blog.locator('[data-card-rest]').waitFor()
      assert.equal(await blog.locator('[data-platform-name]').innerText(), 'Blog')
      assert.match(await blog.locator('[data-card-text]').innerText(), /first paragraph/)
      assert.match(await blog.locator('[data-card-rest]').innerText(), /second paragraph/)
      const order = await blog.evaluate((node) => [...node.querySelectorAll('[data-card-text], [data-sponsored-placement], [data-card-rest]')].map((el) => (
        el.hasAttribute('data-card-rest') ? 'rest' : el.hasAttribute('data-sponsored-placement') ? 'offer' : 'text'
      )))
      assert.deepEqual(order, ['text', 'offer', 'rest'])
      assert.equal(await blog.locator('time').getAttribute('dateTime'), '2026-12-01T15:00:00.000Z')
      assert.match(await blog.innerText(), /Kitchen Notes/)
      assert.equal(await blog.locator('[data-preview-label]').innerText(), 'Preview on Allagio')
      await blog.locator('img').evaluate((img) => img.decode())
      await axeClean(page)
      await shot(blog, `${artifacts}/d173-blog-${width}.png`)

      await paste(page, 'Blog', 'https://notes.example/empty')
      await assertAllNull(blog)

      await paste(page, 'Blog', 'https://notes.example/none')
      await blog.getByText('A week with the starter').waitFor()
      await assertNoMatch(blog)

      await paste(page, 'Newsletter', 'https://letters.example/issue')
      const newsletter = page.locator('[data-newsletter-card]')
      await newsletter.locator('[data-sponsored-placement]').waitFor()
      assert.equal(await newsletter.locator('[data-platform-name]').first().innerText(), 'Newsletter')
      assert.equal(await newsletter.locator('[data-sponsored-placement]').count(), 1)
      assert.match(await newsletter.innerText(), /sponsored/i)
      assert.match(await newsletter.locator('[data-card-text]').innerText(), /first paragraph/)
      await axeClean(page)
      await shot(newsletter, `${artifacts}/d173-newsletter-${width}.png`)

      await paste(page, 'Newsletter', 'https://letters.example/empty')
      await assertAllNull(newsletter)

      await paste(page, 'Newsletter', 'https://letters.example/none')
      await newsletter.getByText('A week with the starter').waitFor()
      await assertNoMatch(newsletter)

      await paste(page, 'Podcast', 'https://shows.example/episode')
      const podcast = page.locator('[data-podcast-card]')
      await podcast.locator('[data-episode-line]').waitFor()
      assert.equal(await podcast.locator('[data-platform-name]').first().innerText(), 'Podcast')
      assert.match(await podcast.locator('[data-episode-line]').innerText(), /sponsored/i)
      assert.match(await podcast.locator('[data-episode-line]').innerText(), /Kitchen Notes/)
      assert.equal(await podcast.locator('[data-media-frame]').count(), 0)
      await axeClean(page)
      await shot(podcast, `${artifacts}/d173-podcast-${width}.png`)

      await paste(page, 'Podcast', 'https://shows.example/empty')
      await assertAllNull(podcast)

      await paste(page, 'Podcast', 'https://shows.example/none')
      await podcast.getByText('A week with the starter').waitFor()
      await assertNoMatch(podcast)

      await page.getByRole('tab', { name: 'Instagram' }).click()
      const instagram = page.locator('[data-social-card][data-channel-card="instagram"]')
      await instagram.waitFor()
      assert.equal(await page.locator('[data-priya-card]').count(), 1)
      assert.equal(await page.locator('[data-priya-label]').innerText(), 'Example')
      assert.match(await instagram.innerText(), /Instagram/)
      assert.match(await instagram.innerText(), /Preview on Allagio/)
      assert.equal(await instagram.locator('a, button').count(), 0)
      assert.equal(await instagram.locator('[data-duration], [data-x-metric]').count(), 0)
      await assertNoMatch(instagram)
      await axeClean(page)

      for (const [name, id] of [['Facebook', 'facebook'], ['Pinterest', 'pinterest'], ['TikTok', 'tiktok']]) {
        await page.getByRole('tab', { name }).click()
        const social = page.locator(`[data-social-card][data-channel-card="${id}"]`)
        await social.waitFor()
        assert.equal(await social.locator('a, button').count(), 0)
        assert.match(await social.innerText(), /sponsored/i)
        assert.match(await social.innerText(), /Preview on Allagio/)
        assert.equal(await social.locator('[data-duration], [data-x-metric], [data-metric]').count(), 0)
        await assertNoMatch(social)
        await axeClean(page)
      }

      await paste(page, 'X', 'https://x.com/priya_ships/status/1')
      const xCard = page.locator('[data-x-card]')
      await xCard.locator('[data-sponsored-placement], [data-x-offer]').first().waitFor()
      assert.equal(await xCard.getAttribute('data-layout'), 'x')
      assert.match(await xCard.innerText(), /Priya/)
      assert.equal(await xCard.locator('[data-x-metric="reposts"], [data-x-metric="views"]').count(), 0)
      await axeClean(page)
      await shot(xCard, `${artifacts}/d173-x-${width}.png`)

      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
      assert.ok(scrollWidth <= width + 1, `scroll ${scrollWidth} at ${width}`)
      await section.scrollIntoViewIfNeeded()
    } finally {
      await context.close()
    }
  }
})
