import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import AxeBuilder from '@axe-core/playwright'
import { showCardTitle } from './preview-contract.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const require = createRequire(resolve(root, 'package.json'))
const { chromium } = require('playwright-core')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const xUrl = 'https://x.com/VictorMotricala/status/2122427873642332320'
const blogUrl = 'https://journal.test/ai/connectors'
const emptyBlurbUrl = 'https://x.com/VictorMotricala/status/empty-blurb'
const unreadableUrl = 'https://journal.test/unreadable'
const instagramUrl = 'https://www.instagram.com/p/example'
const blockedUrl = 'http://127.0.0.1/post'

const joinedOffer = {
  id: 'elevenlabs-creator-affiliate',
  name: 'ElevenLabs Creator Affiliate Program',
  blurb: 'Voice generation for creators.',
  listing_trust: 'joined',
  apply_url: 'https://elevenlabs.io/affiliates',
}

function cardPayload(overrides) {
  return {
    channel: 'x',
    author: 'Victor Motricala',
    text: 'June: "stay tuned."\n\nNovember: it is live.',
    title: 'June: "stay tuned."',
    image_url: '',
    image: '',
    url: xUrl,
    demo: true,
    offer: null,
    ...overrides,
  }
}

const joinedCard = cardPayload({ offer: joinedOffer })
const noMatchCard = cardPayload({
  channel: 'blog',
  author: 'Post author',
  title: 'Connectors for Claude',
  text: 'The article opening paragraph is the clean server preview text.',
  url: blogUrl,
})

function readBody(req) {
  return new Promise((resolveBody, reject) => {
    let raw = ''
    req.on('data', (chunk) => { raw += chunk })
    req.on('end', () => resolveBody(raw))
    req.on('error', reject)
  })
}

function apiStub(requests) {
  return async (req, res) => {
    if (req.method !== 'POST') {
      res.statusCode = 405
      res.end('method not allowed')
      return
    }
    const raw = await readBody(req)
    let payload = {}
    try { payload = JSON.parse(raw || '{}') } catch { payload = {} }
    requests.push(String(payload.url || ''))
    const url = String(payload.url || '')
    let status = 200
    let body
    if (url === xUrl) body = joinedCard
    else if (url === emptyBlurbUrl) body = cardPayload({ url: emptyBlurbUrl, offer: { ...joinedOffer, blurb: '' } })
    else if (url === blogUrl) body = noMatchCard
    else if (url === unreadableUrl) {
      status = 422
      body = { code: 'unreadable', error: 'that page could not be read', channel: 'blog' }
    } else if (url === blockedUrl) {
      status = 400
      body = { code: 'blocked_url', error: 'blocked address' }
    } else {
      status = 422
      body = { code: 'unreadable', error: 'unstubbed preview url', channel: 'generic' }
    }
    res.statusCode = status
    res.setHeader('content-type', 'application/json')
    res.end(JSON.stringify(body))
  }
}

async function shot(page, name) {
  await page.evaluate(() => {
    const header = document.querySelector('header')
    const heading = document.querySelector('#preview-h') || document.querySelector('#post-preview')
    const top = (header?.getBoundingClientRect().height || 0) + 12
    const y = heading.getBoundingClientRect().top + window.scrollY - top
    window.scrollTo(0, Math.max(0, y))
  })
  await page.waitForTimeout(100)
  await page.locator('#post-preview').screenshot({ path: join(tmpdir(), `d160-preview-wire-${process.pid}-${name}.png`) })
}

async function paste(page, url) {
  const field = page.getByLabel('Paste a post URL')
  await field.fill(url)
  const [response] = await Promise.all([
    page.waitForResponse((item) => item.url().includes('/api/preview') && item.request().method() === 'POST'),
    page.getByRole('button', { name: 'Preview this post' }).click(),
  ])
  return response
}

test('hermetic preview tabs follow the contract at 390 and 1440', { timeout: 180_000, skip: chrome ? false : 'system Chrome not present; skipping preview wire browser test' }, async () => {
  const requests = []
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0, hmr: false },
    plugins: [{
      name: 'preview-api-stub',
      configureServer(viteServer) {
        viteServer.middlewares.use('/api/preview', apiStub(requests))
      },
    }],
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const origin = `http://127.0.0.1:${address.port}/landing-v9/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu', '--no-sandbox'] })
  try {
    for (const viewport of [
      { width: 390, height: 844, tag: '390' },
      { width: 1440, height: 900, tag: '1440' },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce' })
      const page = await context.newPage()
      await page.goto(origin, { waitUntil: 'networkidle' })
      const tablist = page.getByRole('tablist', { name: 'Channels' })

      await tablist.getByRole('tab', { name: 'X' }).click()
      const xResponse = await paste(page, xUrl)
      assert.equal(xResponse.status(), 200)
      const xCard = page.locator('[data-pasted-card][data-channel-card="x"]')
      await xCard.waitFor()
      const xText = await xCard.innerText()
      assert.match(xText, /Victor Motricala|stay tuned/i)
      assert.match(xText, /ElevenLabs Creator Affiliate Program/)
      assert.match(xText, /Voice generation for creators\./)
      assert.equal(await xCard.locator(`a[href="${joinedOffer.apply_url}"]`).count(), 1)
      assert.equal(showCardTitle('x', joinedCard.title, joinedCard.text), false)
      assert.equal(xText.includes('Offer slot'), false)
      assert.equal(xText.includes('Where an offer would sit'), false)
      assert.equal(await xCard.locator('[data-no-match-note]').count(), 0)
      await shot(page, `x-${viewport.tag}`)

      await tablist.getByRole('tab', { name: 'Blog' }).click()
      const blogResponse = await paste(page, blogUrl)
      assert.equal(blogResponse.status(), 200)
      const blogCard = page.locator('[data-pasted-card][data-channel-card="blog"]')
      await blogCard.waitFor()
      const blogText = await blogCard.innerText()
      assert.match(blogText, /Connectors for Claude/)
      assert.match(blogText, /clean server preview text/)
      assert.equal(blogText.includes('15 min di lettura'), false)
      assert.equal(blogText.includes('27 Nov 2026'), false)
      assert.equal(await blogCard.locator('[data-sponsored-placement]').count(), 0)
      assert.equal(await blogCard.locator('[data-labelled-offer] a, [data-labelled-offer] button').count(), 0)
      assert.equal(await page.locator('[data-default-feed]:visible').count(), 0)
      assert.equal(await blogCard.locator('[data-labelled-offer-label]').textContent(), 'Example offer, not a real listing')
      assert.equal((await blogCard.innerHTML()).includes('http'), false)
      const blogLines = (await blogCard.locator('[data-card-text]').innerText()).split(/\n+/).map((line) => line.trim()).filter(Boolean)
      assert.deepEqual(blogLines, ['The article opening paragraph is the clean server preview text.'])
      await shot(page, `blog-${viewport.tag}`)

      const unreadableResponse = await paste(page, unreadableUrl)
      assert.equal(unreadableResponse.status(), 422)
      const issue = page.locator('[data-preview-issue]')
      await page.getByText('That page could not be read.').waitFor()
      assert.match(await issue.innerText(), /could not be read/)
      assert.equal(await page.locator('[data-pasted-card]').count(), 0, 'an unreadable result clears the drawn card')
      assert.equal(await page.locator('[data-priya-card]:visible').count(), 1)
      assert.equal(await page.locator('[data-default-feed]:visible').count(), 1)

      const blocked = await paste(page, blockedUrl)
      assert.equal(blocked.status(), 400)
      await page.getByText('That address is not public.').waitFor()
      assert.match(await issue.innerText(), /not public/)
      assert.match(await issue.innerText(), /Paste a public post link/)
      await shot(page, `400-${viewport.tag}`)

      const beforeUnsupported = requests.length
      await tablist.getByRole('tab', { name: 'Instagram' }).click()
      await page.getByLabel('Paste a post URL').fill(instagramUrl)
      await page.getByRole('button', { name: 'Preview this post' }).click()
      const unsupported = page.locator('[data-unsupported]')
      await unsupported.waitFor()
      assert.match(await unsupported.innerText(), /can't be read yet/)
      assert.equal(requests.length, beforeUnsupported)
      await shot(page, `instagram-${viewport.tag}`)

      const overflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)
      assert.equal(overflow, true)
      const axe = await new AxeBuilder({ page }).include('#post-preview').analyze()
      const serious = axe.violations.filter((item) => item.impact === 'serious' || item.impact === 'critical')
      assert.deepEqual(serious.map((item) => `${item.id}: ${item.help}`), [])
      await context.close()
    }
    assert.deepEqual(requests.filter((url) => url === xUrl).length, 2)
    assert.deepEqual(requests.filter((url) => url === blogUrl).length, 2)
    assert.deepEqual(requests.filter((url) => url === unreadableUrl).length, 2)
    assert.deepEqual(requests.filter((url) => url === blockedUrl).length, 2)

    for (const locale of [
      {
        name: 'en',
        search: '',
        label: 'Paste a post URL',
        submit: 'Preview this post',
        fallback: 'A program that fits this post.',
      },
      {
        name: 'es',
        search: '?lang=es',
        label: 'Pega la URL de una publicación',
        submit: 'Previsualizar esta publicación',
        fallback: 'Un programa que encaja con esta publicación.',
      },
    ]) {
      const context = await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
      const page = await context.newPage()
      await page.goto(`${origin}${locale.search}`, { waitUntil: 'networkidle' })
      await page.getByLabel(locale.label).fill(emptyBlurbUrl)
      await page.getByRole('button', { name: locale.submit }).click()
      const card = page.locator('[data-pasted-card][data-channel-card="x"]')
      await card.waitFor()
      const sponsored = await card.locator('[data-sponsored-placement]').innerText()
      assert.match(sponsored, /ElevenLabs Creator Affiliate Program/, locale.name)
      assert.equal(sponsored.includes(locale.fallback), true, locale.name)
      assert.equal(sponsored.includes('A program that fits this page.'), false, locale.name)
      if (locale.name === 'es') assert.equal(sponsored.includes('A program that fits this post.'), false)
      await context.close()
    }
    assert.deepEqual(requests.filter((url) => url === emptyBlurbUrl).length, 2)
  } finally {
    await browser.close()
    await server.close()
  }
})
