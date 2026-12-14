import assert from 'node:assert/strict'
import { existsSync, mkdirSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import test from 'node:test'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defaultFeed, feedFor } from './default-feed.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const tabs = [
  ['X', 'x'],
  ['Pinterest', 'pinterest'],
  ['Instagram', 'instagram'],
  ['Facebook', 'facebook'],
  ['TikTok', 'tiktok'],
  ['YouTube', 'youtube'],
  ['Newsletter', 'newsletter'],
  ['Blog', 'blog'],
  ['Podcast', 'podcast'],
]
const offers = [
  { key: 'brevo', id: 'brevo', name: 'Brevo', blurb: 'Email and CRM for publishers.', listing_trust: 'joined', apply_url: 'https://www.brevo.com/partners/affiliates/' },
  { key: 'later', id: 'later', name: 'Later', blurb: 'Social scheduling for publishers.', listing_trust: 'joined', apply_url: 'https://later.com/affiliate-program/' },
  { key: 'leadpages', id: 'leadpages', name: 'Leadpages', blurb: 'Landing pages for publishers.', listing_trust: 'joined', apply_url: 'https://ap.leadpages.com/' },
  { key: 'instapage', id: 'instapage', name: 'Instapage', blurb: 'Landing pages for campaigns.', listing_trust: 'joined', apply_url: 'https://instapage.com/affiliate' },
  { key: 'elevenlabs', id: 'elevenlabs', name: 'ElevenLabs', blurb: 'Voice generation for creators.', listing_trust: 'joined', apply_url: 'https://elevenlabs.io/affiliates' },
]
const pairings = [
  { url: 'https://www.victormotricala.it/ai/connettori-plugin-claude', key: 'brevo' },
  { url: 'https://www.victormotricala.it/ai/cursor-meetup-h-farm', key: 'later' },
  { url: 'https://www.victormotricala.it/ai/qwen-4-max', key: 'leadpages' },
  { url: 'https://www.victormotricala.it/ai/mcp-server', key: 'instapage' },
  { url: 'https://x.com/VictorMotricala/status/2120200364754432397', key: 'elevenlabs' },
]
function pairedName(post) {
  const pairing = pairings.find((item) => item.url === post.url)
  return offers.find((item) => item.key === pairing.key).name
}

test('a first visit shows the real posts, and tabs without one stay empty', { timeout: 180_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  mkdirSync(artifacts, { recursive: true })
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0, hmr: false },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu', '--no-sandbox'] })
  try {
    for (const viewport of [
      { width: 390, height: 844, tag: '390' },
      { width: 1440, height: 900, tag: '1440' },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce' })
      const page = await context.newPage()
      await page.route('**/api/preview/default-offers', async (route) => {
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ offers, pairings }) })
      })
      await page.goto(base, { waitUntil: 'networkidle' })
      const section = page.locator('#post-preview')
      await section.scrollIntoViewIfNeeded()
      assert.equal(await section.locator('[data-preview-disclosure]').count(), 1)
      const tablist = page.getByRole('tablist', { name: 'Channels' })
      for (const [name, id] of tabs) {
        await tablist.getByRole('tab', { name }).click()
        const panel = page.locator('#showcase-panel')
        const posts = feedFor(id)
        if (posts.length === 0) {
          const paste = panel.locator('[data-paste-result]')
          const example = paste.locator('[data-priya-card]')
          assert.equal(await example.count(), 1, name)
          assert.equal(await example.locator('[data-priya-label]').innerText(), 'Example')
          assert.equal(await panel.locator(`[data-default-feed-slot][data-channel="${id}"] [data-default-feed]`).count(), 0, name)
          assert.equal(await panel.locator('[data-empty-card]').count(), 0, name)
        } else {
          const feed = panel.locator(`[data-default-feed][data-channel-card="${id}"]`)
          await feed.waitFor()
          for (const post of posts) {
            const card = feed.locator(`[data-default-card][data-post-url="${post.url}"]`)
            await card.getByText(post.title).waitFor()
            const text = await card.innerText()
            assert.match(text, new RegExp(post.dateLabel))
            assert.match(text, new RegExp(name))
            assert.match(text, /Victor Motricala/)
            await card.locator(`[data-default-offer="${pairedName(post)}"]`).waitFor()
          }
          assert.equal(await feed.locator('[data-preview-disclosure]').count(), 0)
        }
        const blobs = await panel.locator('[class*="blur"], [class*="bg-linear"], [class*="bg-gradient"]').count()
        assert.equal(blobs, 0, `${name} blob`)
        await page.addStyleTag({ content: 'header{display:none !important}' })
        await section.screenshot({ path: join(artifacts, `d161-${id}-${viewport.tag}.png`) })
        if (posts.length) {
          const first = posts[0]
          const offerButton = panel.locator(`[data-default-card][data-post-url="${first.url}"]`).getByRole('button', { name: pairedName(first) })
          await offerButton.focus()
          await page.keyboard.press('Enter')
          const link = panel.locator(`[data-default-card][data-post-url="${first.url}"] a[rel*="sponsored"]`)
          await link.waitFor()
          const expected = offers.find((item) => item.key === pairings.find((row) => row.url === first.url).key)
          assert.equal(await link.getAttribute('href'), expected.apply_url)
        }
      }
      const axe = await new AxeBuilder({ page }).include('#post-preview').analyze()
      const serious = axe.violations.filter((item) => item.impact === 'serious' || item.impact === 'critical')
      assert.deepEqual(serious.map((item) => `${item.id}: ${item.help}`), [], viewport.tag)
      await context.close()
    }

    const context = await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    const page = await context.newPage()
    await page.route('**/api/preview/default-offers', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          offers: [{ key: 'elevenlabs', name: 'ElevenLabs', listing_trust: 'joined', blurb: 'Voice generation for creators.', apply_url: '' }],
          pairings: [{ url: 'https://x.com/VictorMotricala/status/2120200364754432397', key: 'elevenlabs' }],
        }),
      })
    })
    await page.goto(base, { waitUntil: 'networkidle' })
    const card = page.locator('[data-default-card]').first()
    await card.getByText(defaultFeed.find((item) => item.channel === 'x').title).waitFor()
    assert.equal(await card.locator('a[rel*="sponsored"]').count(), 0)
    assert.match(await card.innerText(), /ElevenLabs/)
    await context.close()
  } finally {
    await browser.close()
    await server.close()
  }
})
