import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { feedFor } from './default-feed.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const xUrl = 'https://x.com/VictorMotricala/status/2122427873642332320'
const banned = [
  'maya.runs', 'pastaclub', 'AudioLab', '412K', 'Velo',
  'Lumen', 'PASTA10', 'SoundKit', 'Ledger', 'Parcel', '$2M', '2,314', 'Founders Talking',
  'Deskgram', 'ALLAGIO · EXAMPLE', 'EXAMPLE WORKFLOW', 'EXAMPLE SALE', 'ILLUSTRATIVE DEAL',
]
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
const placeholderCopy = ['Author', 'The post text sits here.', 'The caption sits here.', 'The pin text sits here.', 'Pin title', 'Video title', 'Post title', 'Episode title']
const defaultOffers = [
  { key: 'brevo', id: 'brevo', name: 'Brevo', blurb: 'Email and CRM for publishers.', listing_trust: 'joined', apply_url: 'https://www.brevo.com/partners/affiliates/' },
  { key: 'later', id: 'later', name: 'Later', blurb: 'Social scheduling for publishers.', listing_trust: 'joined', apply_url: 'https://later.com/affiliate-program/' },
  { key: 'leadpages', id: 'leadpages', name: 'Leadpages', blurb: 'Landing pages for publishers.', listing_trust: 'joined', apply_url: 'https://ap.leadpages.com/' },
  { key: 'instapage', id: 'instapage', name: 'Instapage', blurb: 'Landing pages for campaigns.', listing_trust: 'joined', apply_url: 'https://instapage.com/affiliate' },
  { key: 'elevenlabs', id: 'elevenlabs', name: 'ElevenLabs', blurb: 'Voice generation for creators.', listing_trust: 'joined', apply_url: 'https://elevenlabs.io/affiliates' },
]
const defaultPairings = [
  { url: 'https://www.victormotricala.it/ai/connettori-plugin-claude', key: 'brevo' },
  { url: 'https://www.victormotricala.it/ai/cursor-meetup-h-farm', key: 'later' },
  { url: 'https://www.victormotricala.it/ai/qwen-4-max', key: 'leadpages' },
  { url: 'https://www.victormotricala.it/ai/mcp-server', key: 'instapage' },
  { url: 'https://x.com/VictorMotricala/status/2120200364754432397', key: 'elevenlabs' },
]
function pairedName(post) {
  const pairing = defaultPairings.find((item) => item.url === post.url)
  return defaultOffers.find((item) => item.key === pairing.key).name
}
const joinedOffer = {
  id: 'field-notes',
  name: 'Field Notes',
  blurb: 'A pocket notebook for the habit.',
  listing_trust: 'joined',
  apply_url: 'https://apply.example/field-notes',
}

function previewBody(channel, text, overrides = {}) {
  return {
    channel,
    author: 'Post author',
    text,
    title: text,
    image_url: '',
    image: '',
    url: 'https://notes.test/post',
    demo: true,
    offer: joinedOffer,
    ...overrides,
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
      await page.route('**/api/preview/default-offers', async (route) => {
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ offers: defaultOffers, pairings: defaultPairings }) })
      })
      await page.route('**/api/preview', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback()
        const body = JSON.parse(route.request().postData() || '{}')
        const onX = String(body.url).includes('x.com')
        const payload = onX
          ? { ...previewBody('x', 'June: "stay tuned."\n\nNovember: it is live.'), title: 'June: "stay tuned."', url: xUrl }
          : { ...previewBody('blog', 'The article opens with a different sentence.'), title: 'Connectors for Claude', url: 'https://notes.test/article' }
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(payload),
        })
      })
      await page.goto(base, { waitUntil: 'networkidle' })
      const section = page.locator('#post-preview')
      await section.scrollIntoViewIfNeeded()
      assert.equal(await page.getByRole('heading', { name: 'Preview a sponsored placement' }).count(), 1)
      assert.equal(await page.locator('[data-post-preview]').count(), 1)
      assert.equal(await page.getByText('Check a public post').count(), 1)
      const tryLink = page.locator('#hero a[data-track-to="try"]')
      assert.equal(await tryLink.count(), 1)
      assert.equal(await tryLink.innerText(), 'Try a tutorial — no signup')
      assert.equal(await tryLink.getAttribute('href'), '/try')
      assert.equal(await section.getByText('Try a tutorial — no signup').count(), 0)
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
        assert.doesNotMatch(text, /\bDemo\b/i)
        for (const word of banned) assert.equal(text.includes(word), false, `${name} ${viewport.tag} ${word}`)
        const blobs = await panel.locator('[class*="blur"], [class*="bg-linear"], [class*="bg-gradient"]').count()
        assert.equal(blobs, 0, `${name} blob`)
        const paste = panel.locator('[data-paste-result]')
        const card = paste.locator('[data-priya-card]')
        assert.equal(await card.count(), 1, id)
        assert.equal(await paste.locator('[data-empty-card]').count(), 0)
        assert.equal(await paste.locator('[data-pasted-card]').count(), 0)
        assert.equal(await card.locator('[data-priya-label]').innerText(), 'Example')
        const cardText = await card.innerText()
        assert.match(cardText, /Priya/)
        assert.match(cardText, /@priya_ships/)
        if (id === 'instagram' || id === 'pinterest' || id === 'tiktok' || id === 'facebook') {
          assert.match(cardText, /Preview on Allagio/)
          assert.match(cardText, /Example offer, not a real listing/)
          assert.equal(await card.locator('[data-social-card]').count(), 1)
          assert.equal(await card.locator(`[data-layout="${id}"]`).count(), 1)
        } else if (id === 'youtube' || id === 'newsletter' || id === 'podcast') {
          assert.match(cardText, /Preview on Allagio/)
          assert.match(cardText, /Example offer, not a real listing/)
          assert.equal(await card.locator(`[data-layout="${id}"]`).count(), 1)
          assert.equal(/agent negotiation/i.test(cardText), false, id)
        } else {
          assert.match(cardText, /agent negotiation/i)
        }
        assert.equal(await card.locator('a, button').count(), 0)
        assert.equal(await card.locator('[data-sponsored-placement]').count(), 0)
        assert.equal(cardText.toLowerCase().includes('apply_url'), false)
        assert.equal(cardText.includes('http'), false)
        const posts = feedFor(id)
        const slot = panel.locator(`[data-default-feed-slot][data-channel="${id}"]`)
        const feed = slot.locator(`[data-default-feed][data-channel-card="${id}"]`)
        if (posts.length) {
          assert.equal(await feed.count(), 1, `${name} feed`)
          const feedText = await feed.innerText()
          for (const post of posts) {
            assert.equal(feedText.includes(post.title), true, `${name} ${post.title}`)
            const offer = feed.locator(`[data-default-card][data-post-url="${post.url}"] [data-default-offer="${pairedName(post)}"]`)
            await offer.waitFor()
            assert.equal(await offer.innerText(), pairedName(post))
          }
        } else {
          assert.equal(await slot.locator('[data-default-feed]').count(), 0, `${name} feed`)
        }
        assert.equal(cardText.includes('Offer slot'), false)
        assert.equal(cardText.includes('OFFER SLOT'), false)
        assert.equal(cardText.includes('The offer sits here.'), false)
        for (const phrase of placeholderCopy) assert.equal(cardText.includes(phrase), false, `${name} ${phrase}`)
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
      await page.getByText('November: it is live.').waitFor()
      const xCard = page.locator('[data-pasted-card][data-channel-card="x"]')
      const xText = await xCard.innerText()
      assert.equal(xText.split('June: "stay tuned."').length - 1, 1)
      assert.match(xText, /Post author/)
      assert.equal(await xCard.locator('[data-sponsored-placement]').count(), 1)
      assert.equal(await xCard.locator('[data-sponsored-label]').textContent(), 'Sponsored')
      assert.match(await xCard.locator('[data-sponsored-placement]').innerText(), /Field Notes/)
      assert.equal(await xCard.locator(`a[href="${joinedOffer.apply_url}"]`).count(), 1)
      assert.equal(await page.locator('[data-default-feed]:visible').count(), 0)
      assert.equal(xText.includes('The post text sits here.'), false)
      assert.equal(xText.includes('Offer slot'), false)
      assert.equal(xText.includes('Where an offer would sit'), false)
      const panelText = await page.locator('[data-slot-panel]').innerText()
      assert.match(panelText, /Your agent picks the offer\. You approve it before it goes on the post\./)
      assert.equal(panelText.includes('Where an offer would sit'), false)
      assert.equal(panelText.includes('The marked line is the slot'), false)
      await tablist.getByRole('tab', { name: 'Blog' }).click()
      await field.fill('https://notes.test/article')
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const blogCard = page.locator('[data-pasted-card][data-channel-card="blog"]')
      await blogCard.waitFor()
      assert.match(await blogCard.innerText(), /Connectors for Claude/)
      assert.match(await blogCard.innerText(), /The article opens with a different sentence\./)
      assert.equal(await blogCard.locator('[data-sponsored-label]').textContent(), 'Sponsored')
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
      const body = JSON.parse(route.request().postData() || '{}')
      const generic = String(body.url).includes('journal.test')
      const payload = generic
        ? { ...previewBody('generic', 'A public web page card.'), title: 'A public page', url: String(body.url) }
        : { ...previewBody('instagram', 'This must not render.'), title: 'Fake success card', url: String(body.url || 'https://www.instagram.com/p/example') }
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(payload),
      })
    })
    await page.goto(base, { waitUntil: 'networkidle' })
    await page.getByRole('tab', { name: 'Instagram' }).click()
    await page.getByLabel('Paste a post URL').fill('https://www.instagram.com/p/example')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-unsupported]').waitFor()
    assert.match(await page.locator('[data-unsupported]').innerText(), /can't be read yet/)
    assert.equal(await page.locator('[data-pasted-card]').count(), 0)
    assert.equal(await page.locator('[data-priya-card]').count(), 1)
    assert.equal(await page.getByText('Fake success card').count(), 0)

    await page.getByLabel('Paste a post URL').fill(xUrl)
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-url-mismatch]').waitFor()
    assert.match(await page.locator('[data-url-mismatch]').innerText(), /fits the X tab/)

    await page.getByRole('tab', { name: 'Blog' }).click()
    await page.getByLabel('Paste a post URL').fill(xUrl)
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-url-mismatch]').waitFor()
    assert.match(await page.locator('[data-url-mismatch]').innerText(), /fits the X tab/)

    await page.getByRole('tab', { name: 'X' }).click()
    await page.getByLabel('Paste a post URL').fill('https://journal.test/post')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-url-mismatch]').waitFor()
    assert.match(await page.locator('[data-url-mismatch]').innerText(), /fits the Blog tab/)

    await page.getByRole('tab', { name: 'X' }).click()
    await page.getByLabel('Paste a post URL').fill('https://www.instagram.com/p/example')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-unsupported]').waitFor()
    assert.equal(calls, 0)
    for (const [name, id, url] of [
      ['Pinterest', 'pinterest', 'https://www.pinterest.com/pin/1'],
      ['Facebook', 'facebook', 'https://www.facebook.com/user/posts/1'],
      ['TikTok', 'tiktok', 'https://www.tiktok.com/@name/video/1'],
    ]) {
      await page.getByRole('tab', { name }).click()
      await page.getByLabel('Paste a post URL').fill(url)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      await page.locator('[data-unsupported]').waitFor()
      assert.equal(await page.locator('[data-pasted-card]').count(), 0, name)
      assert.equal(await page.locator('[data-priya-card]').count(), 1, name)
      assert.equal((await page.locator('[data-priya-card]').innerText()).includes('Offer slot'), false)
    }
    await page.getByRole('tab', { name: 'Blog' }).click()
    await page.getByLabel('Paste a post URL').fill('https://www.linkedin.com/feed/update/1')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.locator('[data-unsupported]').waitFor()
    assert.equal(await page.locator('[data-pasted-card]').count(), 0)
    assert.equal(await page.locator('[data-priya-card]').count(), 1)
    assert.equal(await page.getByText('Fake success card').count(), 0)
    assert.equal(calls, 0)

    for (const name of ['Newsletter', 'Podcast']) {
      await page.getByRole('tab', { name }).click()
      await page.getByLabel('Paste a post URL').fill('https://journal.test/post')
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const card = page.locator(`[data-pasted-card][data-channel-card="${name.toLowerCase()}"]`)
      await card.waitFor()
      assert.match(await card.innerText(), /A public web page card\./)
    }
    assert.equal(calls, 2)

    await page.unroute('**/api/preview')
    await page.route('**/api/preview', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ...previewBody('blog', 'A crumb and a starter.', { offer: null }), title: 'Sourdough timing', url: 'https://journal.test/no-match' }),
      })
    })
    await page.getByRole('tab', { name: 'Blog' }).click()
    await page.getByLabel('Paste a post URL').fill('https://journal.test/no-match')
    await page.getByRole('button', { name: 'Preview this post' }).click()
    await page.getByText('Example offer, not a real listing').first().waitFor()
    const noMatchCard = page.locator('[data-pasted-card][data-channel-card="blog"]')
    assert.equal(await noMatchCard.locator('[data-sponsored-placement]').count(), 0)
    assert.equal(await noMatchCard.locator('[data-labelled-offer] a, [data-labelled-offer] button').count(), 0)
    assert.equal(await noMatchCard.locator('[data-labelled-offer-label]').textContent(), 'Example offer, not a real listing')
    assert.equal((await noMatchCard.innerHTML()).includes('apply_url'), false)
    assert.equal((await noMatchCard.innerHTML()).includes('http'), false)
    assert.equal((await noMatchCard.innerText()).includes('The offer sits on this line.'), false)
    assert.equal((await noMatchCard.innerText()).toLowerCase().includes('partner'), false)
    assert.equal((await noMatchCard.innerText()).includes('Field Notes'), false)
    await context.close()
  } finally {
    await browser.close()
    await server.close()
  }
})
