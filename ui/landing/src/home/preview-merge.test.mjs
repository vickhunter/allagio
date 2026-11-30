import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = ['/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => existsSync(path))
const xUrl = 'https://x.com/VictorMotricala/status/2122427873642332320'
const banned = [
  'Priya', '@priya_ships', 'maya.runs', 'pastaclub', 'AudioLab', '412K', 'Acme Deploy', 'Velo',
  'Lumen', 'PASTA10', 'SoundKit', 'Ledger', 'Parcel', '$2M', '2,314', 'Founders Talking',
  'Deskgram', 'ALLAGIO · EXAMPLE', 'EXAMPLE WORKFLOW', 'EXAMPLE SALE', 'ILLUSTRATIVE DEAL',
]
const tabs = [
  ['X', 'x'],
  ['Pinterest', 'pinterest'],
  ['Instagram', 'instagram'],
  ['TikTok', 'tiktok'],
  ['YouTube', 'youtube'],
  ['Newsletter', 'newsletter'],
  ['Blog', 'blog'],
  ['Podcast', 'podcast'],
]
const placeholderCopy = ['Author', 'The post text sits here.', 'The caption sits here.', 'The pin text sits here.', 'Pin title', 'Video title', 'Post title', 'Episode title']

function previewBody(title, excerpt) {
  return {
    title,
    author: 'Post author',
    excerpt,
    text: excerpt,
    offer: { name: 'Field Notes', summary: 'A pocket notebook for the habit.' },
    suggestion: { kind: 'mention', name: 'Field Notes', line: 'Sponsored — Field Notes: a pocket notebook for the habit.', note: '' },
  }
}

test('the preview section pastes inside the current tab and drops the demo chrome', { timeout: 180_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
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
      await page.route('**/api/preview', async (route) => {
        const body = JSON.parse(route.request().postData() || '{}')
        const excerpt = String(body.url).includes('x.com') ? 'The public X post text.' : 'The public blog text.'
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(previewBody(excerpt, excerpt)),
        })
      })
      await page.goto(base, { waitUntil: 'networkidle' })
      const section = page.locator('#post-preview')
      await section.scrollIntoViewIfNeeded()
      assert.equal(await page.getByRole('heading', { name: 'Preview a sponsored placement' }).count(), 1)
      assert.equal(await page.locator('[data-post-preview]').count(), 1)
      assert.equal(await page.getByText('Check a public post').count(), 0)
      assert.equal(await page.getByText('Try it on your own post').count(), 0)
      assert.match(await section.innerText(), /This is a preview\. Allagio is in test mode and moves no money\./)
      const field = page.getByLabel('Paste a post URL')
      assert.equal(await field.count(), 1)
      assert.equal(await field.getAttribute('placeholder'), 'Paste a public post link')
      const tablist = page.getByRole('tablist', { name: 'Channels' })
      assert.equal(await tablist.count(), 1)
      for (const [name, id] of tabs) {
        const tab = tablist.getByRole('tab', { name })
        await tab.click()
        assert.equal(await tab.getAttribute('aria-selected'), 'true')
        const panel = page.locator('#showcase-panel')
        const text = await panel.innerText()
        assert.doesNotMatch(text, /\bExample\b|\bDemo\b/i)
        for (const word of banned) assert.equal(text.includes(word), false, `${name} ${viewport.tag} ${word}`)
        const blobs = await panel.locator('[class*="blur"], [class*="bg-linear"], [class*="bg-gradient"]').count()
        assert.equal(blobs, 0, `${name} blob`)
        const card = panel.locator(`[data-empty-card][data-channel-card="${id}"]`)
        assert.equal(await card.count(), 1)
        const cardText = await card.innerText()
        assert.match(cardText, /Paste a link above to see your post here/)
        assert.equal(cardText.includes('Offer slot'), false)
        assert.equal(cardText.includes('OFFER SLOT'), false)
        assert.equal(cardText.includes('The offer sits here.'), false)
        for (const phrase of placeholderCopy) assert.equal(cardText.includes(phrase), false, `${name} ${phrase}`)
        assert.equal(await card.locator('svg').count(), 0, `${name} icon row`)
        assert.match(text, /Your agent picks the offer\. You approve it before it goes on the post\./)
        assert.equal(text.includes('Where an offer would sit'), false)
        assert.equal(text.includes('The marked line is the slot'), false)
      }
      await tablist.getByRole('tab', { name: 'X' }).click()
      await page.keyboard.press('ArrowRight')
      assert.equal(await tablist.getByRole('tab', { name: 'Pinterest' }).getAttribute('aria-selected'), 'true')
      await page.keyboard.press('ArrowLeft')
      const xTab = tablist.getByRole('tab', { name: 'X' })
      assert.equal(await xTab.getAttribute('aria-selected'), 'true')
      const [request] = await Promise.all([
        page.waitForRequest((req) => req.url().includes('/api/preview') && req.method() === 'POST'),
        (async () => {
          await field.fill(xUrl)
          await page.getByRole('button', { name: 'Preview this post' }).click()
        })(),
      ])
      assert.equal(JSON.parse(request.postData() || '{}').url, xUrl)
      await page.getByText('The public X post text.').waitFor()
      const xCard = page.locator('[data-channel-card="x"]')
      assert.match(await xCard.innerText(), /The public X post text\./)
      assert.equal(await xCard.locator('[data-sponsored-placement]').count(), 1)
      assert.equal(await xCard.locator('[data-sponsored-label]').textContent(), 'Sponsored, via Allagio')
      assert.match(await xCard.locator('[data-sponsored-placement]').innerText(), /Field Notes: a pocket notebook for the habit\./)
      assert.equal(await xCard.innerText().then((text) => text.includes('The post text sits here.')), false)
      assert.equal(await page.locator('[data-post-preview]').count(), 1)
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)
      assert.equal(overflow, true)
      const axe = await new AxeBuilder({ page }).include('#post-preview').analyze()
      const serious = axe.violations.filter((item) => item.impact === 'serious' || item.impact === 'critical')
      assert.deepEqual(serious.map((item) => `${item.id}: ${item.help}`), [])
      await context.close()
    }

    const context = await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    const page = await context.newPage()
    let calls = 0
    await page.route('**/api/preview', async (route) => {
      calls += 1
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(previewBody('Fake success card', 'This must not render.')),
      })
    })
    await page.goto(base, { waitUntil: 'networkidle' })
    await page.getByRole('tab', { name: 'Instagram' }).click()
    await page.getByLabel('Paste a post URL').fill('https://www.instagram.com/p/example')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-unsupported]').waitFor()
    assert.match(await page.locator('[data-unsupported]').innerText(), /can't be read yet/)
    const instagramCard = page.locator('[data-empty-card][data-channel-card="instagram"]')
    assert.equal(await instagramCard.count(), 1)
    assert.match(await instagramCard.innerText(), /Paste a link above to see your post here/)
    assert.equal((await instagramCard.innerText()).includes('Offer slot'), false)
    assert.equal((await instagramCard.innerText()).includes('The offer sits here.'), false)
    assert.equal(await page.getByText('Fake success card').count(), 0)

    await page.getByLabel('Paste a post URL').fill(xUrl)
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-url-mismatch]').waitFor()
    assert.match(await page.locator('[data-url-mismatch]').innerText(), /This looks like an X post\. Open the X tab to preview it\./)

    await page.getByRole('tab', { name: 'Blog' }).click()
    await page.getByLabel('Paste a post URL').fill(xUrl)
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-url-mismatch]').waitFor()
    assert.match(await page.locator('[data-url-mismatch]').innerText(), /Open the X tab/)

    await page.getByRole('tab', { name: 'X' }).click()
    await page.getByLabel('Paste a post URL').fill('https://journal.test/post')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-url-mismatch]').waitFor()
    assert.match(await page.locator('[data-url-mismatch]').innerText(), /Open the Newsletter, Blog, or Podcast tab/)

    await page.getByRole('tab', { name: 'X' }).click()
    await page.getByLabel('Paste a post URL').fill('https://www.instagram.com/p/example')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-unsupported]').waitFor()
    assert.equal(calls, 0)
    for (const [name, id, url] of [
      ['Pinterest', 'pinterest', 'https://www.pinterest.com/pin/1'],
      ['TikTok', 'tiktok', 'https://www.tiktok.com/@name/video/1'],
    ]) {
      await page.getByRole('tab', { name }).click()
      await page.getByLabel('Paste a post URL').fill(url)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      await page.locator('[data-unsupported]').waitFor()
      const card = page.locator(`[data-empty-card][data-channel-card="${id}"]`)
      assert.equal(await card.count(), 1, name)
      assert.match(await card.innerText(), /Paste a link above to see your post here/)
      assert.equal((await card.innerText()).includes('Offer slot'), false)
    }
    await page.getByRole('tab', { name: 'Blog' }).click()
    await page.getByLabel('Paste a post URL').fill('https://www.linkedin.com/feed/update/1')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-unsupported]').waitFor()
    const blogCard = page.locator('[data-empty-card][data-channel-card="blog"]')
    assert.equal(await blogCard.count(), 1)
    assert.match(await blogCard.innerText(), /Paste a link above to see your post here/)
    assert.equal((await blogCard.innerText()).includes('Offer slot'), false)
    assert.equal(await page.getByText('Fake success card').count(), 0)
    assert.equal(calls, 0)

    for (const [name, id] of [['Newsletter', 'newsletter'], ['Podcast', 'podcast']]) {
      await page.getByRole('tab', { name }).click()
      await page.getByLabel('Paste a post URL').fill('https://journal.test/post')
      await page.getByRole('button', { name: 'Preview this post' }).click()
      await page.locator(`[data-channel-card="${id}"]:not([data-empty-card])`).waitFor()
      assert.match(await page.locator(`[data-channel-card="${id}"]:not([data-empty-card])`).innerText(), /Fake success card|This must not render\./)
    }
    assert.equal(calls, 2)

    await page.unroute('**/api/preview')
    await page.route('**/api/preview', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ title: 'Sourdough timing', author: 'Post author', excerpt: 'A crumb and a starter.', text: 'A crumb and a starter.', offer: null, offers: [], slot: null, suggestion: { kind: 'partner_mention', name: 'Suggested partner', line: 'Sponsored — a partner whose product fits this post would take this line.', note: 'No listed program matched.' } }),
      })
    })
    await page.getByRole('tab', { name: 'Blog' }).click()
    await page.getByLabel('Paste a post URL').fill('https://journal.test/no-match')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.getByText('No listed offer matches this post yet.').first().waitFor()
    const noMatchCard = page.locator('[data-channel-card="blog"]:not([data-empty-card])')
    assert.equal(await noMatchCard.locator('[data-sponsored-placement]').count(), 0)
    assert.equal(await noMatchCard.locator('[data-no-match-note]').textContent(), 'No listed offer matches this post yet.')
    assert.equal((await noMatchCard.innerText()).includes('The offer sits on this line.'), false)
    assert.equal((await noMatchCard.innerText()).toLowerCase().includes('partner'), false)
    assert.equal((await noMatchCard.innerText()).includes('Field Notes'), false)
    await context.close()
  } finally {
    await browser.close()
    await server.close()
  }
})
