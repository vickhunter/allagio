import assert from 'node:assert/strict'
import { existsSync, mkdirSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { catalogFixtureRows } from './fixtures.mjs'
import { collectedHeading, collectedNote, noOwned, ownedHeading, unverifiedTag } from './trust.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = resolve(root, '../..')
const proof = resolve(repo, 'docs/internal/proof/d157')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const rows = catalogFixtureRows()

function claimedRows() {
  return rows.map((row) => row.offer_id === 'fix_unverified_cedar'
    ? { ...row, listing_trust: 'verified', commission_text: '', source_url: '', apply_url: '', commission_source: '' }
    : row)
}

async function writeShot(name, take) {
  mkdirSync(proof, { recursive: true })
  mkdirSync(artifacts, { recursive: true })
  const file = `${name}.png`
  await take(resolve(proof, file))
  await take(resolve(artifacts, file))
}

async function shot(page, name, fullPage = true) {
  await writeShot(name, (path) => page.screenshot({ path, fullPage }))
}

async function shotLocator(locator, name) {
  await writeShot(name, (path) => locator.screenshot({ path }))
}

test('verified placement history appears on the matching marketplace card and detail only', { timeout: 60_000 }, async () => {
  assert.ok(chrome, 'chrome is required to render the marketplace')
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/marketplace/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  try {
    const page = await browser.newPage()
    const history = { verified_placements_90d: 2, last_verified_at: '2026-12-10T15:32:00Z', window_days: 90 }
    const offers = [
      { ...rows[0], placement_history: history },
      { ...rows[1], placement_history: { ...history, verified_placements_90d: 0 } },
      rows[2],
    ]
    await page.route('**/v1/offers', (route) => route.fulfill({ json: { offers } }))
    await page.route('**/v1/offers/*', (route) => {
      const id = new URL(route.request().url()).pathname.split('/').at(-1)
      return route.fulfill({ json: { offer: offers.find((offer) => offer.offer_id === id) } })
    })
    await page.goto(base)
    const line = page.getByText('2 verified placements in the last 90 days', { exact: true })
    const card = page.locator(`[data-offer-id="${offers[0].offer_id}"]`)
    await card.getByText('2 verified placements in the last 90 days', { exact: true }).waitFor()
    assert.equal(await page.getByText(/verified placements? in the last/).count(), 1)
    await card.getByRole('link', { name: offers[0].product_name }).click()
    await page.locator('article').getByText('2 verified placements in the last 90 days', { exact: true }).waitFor()
    assert.equal(await line.count(), 1)
    await page.goto(base + offers[1].offer_id)
    await page.getByRole('heading', { name: offers[1].product_name }).waitFor()
    assert.equal(await page.getByText(/verified placements? in the last/).count(), 0)
  } finally {
    await browser.close()
    await server.close()
  }
})

test('a stranger sees an offer above the fold, the fixed tag, and the maker check', { timeout: 120_000 }, async () => {
  assert.ok(chrome, 'chrome is required to render the marketplace')
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/marketplace/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  try {
    for (const viewport of [{ width: 390, height: 844, tag: '390' }, { width: 1440, height: 900, tag: '1440' }]) {
      const context = await browser.newContext({ viewport: { width: viewport.width, height: viewport.height }, reducedMotion: 'reduce' })
      const page = await context.newPage()
      let claimed = false
      await page.route('**/v1/offers', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ offers: claimed ? claimedRows() : rows }),
        })
      })
      await page.goto(base, { waitUntil: 'networkidle' })
      const card = page.locator('[data-offer-card]').first()
      await card.waitFor()
      const box = await card.boundingBox()
      assert.ok(box, 'first offer card has a box')
      const shelf = await page.getByRole('heading', { name: ownedHeading }).boundingBox()
      assert.ok(shelf && shelf.y < viewport.height, `the shelf starts at ${shelf?.y} on ${viewport.tag}`)
      if (viewport.width === 1440) assert.ok(box.y < viewport.height, `first card starts at ${box.y}`)
      assert.equal(await page.getByText(noOwned).count(), 1)
      const collected = page.getByRole('region', { name: collectedHeading })
      assert.equal(await collected.locator('[data-offer-card]').count(), await page.locator('[data-offer-card]').count())
      assert.ok(await collected.getByText(collectedNote).isVisible())
      assert.equal(await card.getAttribute('data-trust'), 'joined')
      assert.equal(await page.locator('[data-trust="verified"]').count(), 0)
      const unverified = page.locator('[data-trust="unverified"]').first()
      const tag = unverified.getByText(unverifiedTag, { exact: true })
      assert.equal(await tag.innerText(), unverifiedTag)
      const main = await page.locator('#main').innerText()
      const stripped = main.split(unverifiedTag).join(' ')
      assert.equal(main.includes(unverifiedTag), true)
      assert.doesNotMatch(stripped, /open[\s-]?source/i)
      assert.doesNotMatch(stripped, /\bpartners?\b/i)
      assert.doesNotMatch(stripped, /\bofficial\b/i)
      assert.doesNotMatch(main, /Victor/)
      const footer = await page.locator('footer').innerText()
      assert.doesNotMatch(footer, /\bpartners?\b/i)
      const joinedBadge = await card.locator('[data-trust-label]').innerText()
      assert.equal(joinedBadge, 'Affiliate link on file')
      assert.match(await card.innerText(), /Not open for publisher placement yet\./)
      assert.match(await page.locator('[data-agent-line]').innerText(), /browse_offers/)
      const claim = page.getByRole('link', { name: 'Is this yours? Claim it' }).first()
      const href = await claim.getAttribute('href')
      const decoded = decodeURIComponent(href || '')
      assert.match(href || '', /\/auth\/login\?/)
      assert.match(decoded, /\/owner\/products/)
      assert.match(decoded, /claim_offer=fix_unverified_/)
      const axe = await new AxeBuilder({ page }).analyze()
      const serious = axe.violations.filter((item) => item.impact === 'serious' || item.impact === 'critical')
      assert.deepEqual(serious.map((item) => `${item.id}: ${item.help}`), [])
      await shot(page, `marketplace-fold-${viewport.tag}`, false)
      await shot(page, `marketplace-${viewport.tag}`)
      await unverified.scrollIntoViewIfNeeded()
      await shotLocator(unverified, `marketplace-claim-${viewport.tag}`)
      if (viewport.tag === '1440') {
        const [request] = await Promise.all([
          page.waitForRequest((req) => req.url().includes('/auth/login')),
          claim.click(),
        ])
        assert.match(decodeURIComponent(request.url()), /\/owner\/products\?claim_offer=fix_unverified_/)
      }
      if (viewport.tag === '390') {
        claimed = true
        await page.reload({ waitUntil: 'networkidle' })
        const promoted = page.locator('[data-offer-id="fix_unverified_cedar"]')
        await promoted.waitFor()
        assert.equal(await promoted.getAttribute('data-trust'), 'verified')
        assert.match(await promoted.innerText(), /Verified/)
        assert.doesNotMatch(await promoted.innerText(), /Not a partner of Allagio/)
        await shotLocator(promoted, 'marketplace-verified-card-390')
        await shot(page, 'marketplace-verified-390')
      }
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})

function shelfRow(index) {
  const trust = index < 7 ? 'verified' : index < 37 ? 'joined' : 'unverified'
  const day = String((index % 27) + 1).padStart(2, '0')
  return {
    offer_id: `00000000-0000-4000-8000-${String(index).padStart(12, '0')}`,
    product_name: `Example Shelf ${String(index).padStart(3, '0')}`,
    product_tagline: 'An example listing.',
    listing_trust: trust,
    last_checked: `2026-10-${day}`,
    source_url: trust === 'unverified' ? 'https://programs.example.com/shelf' : '',
    commission_text: trust === 'unverified' ? 'A share of each referred sale.' : '',
    commission_source: trust === 'unverified' ? 'https://programs.example.com/shelf/rates' : '',
    apply_url: trust === 'unverified' ? 'https://programs.example.com/shelf/apply' : '',
  }
}

function serverOrder(rows) {
  return rows.slice().sort((a, b) => {
    const rank = { verified: 0, joined: 1, unverified: 2 }
    const tier = rank[a.listing_trust] - rank[b.listing_trust]
    if (tier !== 0) return tier
    if (a.last_checked !== b.last_checked) return a.last_checked < b.last_checked ? 1 : -1
    return a.offer_id < b.offer_id ? -1 : a.offer_id > b.offer_id ? 1 : 0
  })
}

function pageBody(url, ordered) {
  const parsed = new URL(url)
  const trust = parsed.searchParams.get('trust')
  const limit = Number(parsed.searchParams.get('limit') || 50)
  const list = trust ? ordered.filter((row) => row.listing_trust === trust) : ordered
  const cursor = parsed.searchParams.get('cursor')
  const start = cursor ? list.findIndex((row) => row.offer_id === cursor) + 1 : 0
  const slice = list.slice(start, start + limit)
  const next = start + slice.length < list.length && slice.length ? slice[slice.length - 1].offer_id : null
  return { offers: slice, next_cursor: next }
}

test('load more walks every page of a 237-row shelf, resets on a filter, and retries a server error', { timeout: 180_000 }, async () => {
  assert.ok(chrome, 'chrome is required to render the marketplace')
  const ordered = serverOrder(Array.from({ length: 237 }, (_, index) => shelfRow(index)))
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/marketplace/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  try {
    for (const viewport of [{ width: 390, height: 844, tag: '390' }, { width: 1440, height: 900, tag: '1440' }]) {
      const context = await browser.newContext({ viewport: { width: viewport.width, height: viewport.height }, reducedMotion: 'reduce' })
      const page = await context.newPage()
      await page.route(/\/v1\/offers(\?|$)/, async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(pageBody(route.request().url(), ordered)),
        })
      })
      await page.goto(base, { waitUntil: 'networkidle' })
      await page.locator('[data-load-more]').waitFor()
      assert.match(await page.locator('[aria-live="polite"]').innerText(), /Showing 50 offers/)
      const axe = await new AxeBuilder({ page }).analyze()
      const serious = axe.violations.filter((item) => item.impact === 'serious' || item.impact === 'critical')
      assert.deepEqual(serious.map((item) => `${item.id}: ${item.help}`), [], viewport.tag)
      let guard = 0
      while (await page.locator('[data-load-more]').count()) {
        guard += 1
        assert.ok(guard < 8, 'load more stopped')
        const before = await page.locator('[data-offer-card]').count()
        await page.locator('[data-load-more]').scrollIntoViewIfNeeded()
        const y = await page.evaluate(() => window.scrollY)
        await page.locator('[data-load-more]').click()
        await page.waitForFunction((count) => document.querySelectorAll('[data-offer-card]').length > count, before)
        assert.equal(await page.evaluate(() => window.scrollY), y, `scroll held on ${viewport.tag}`)
        if (before === 50) {
          const active = await page.evaluate(() => document.activeElement && document.activeElement.getAttribute('data-offer-id'))
          assert.equal(active, ordered[50].offer_id)
        }
      }
      const ids = await page.locator('[data-offer-id]').evaluateAll((nodes) => nodes.map((node) => node.getAttribute('data-offer-id')))
      assert.equal(new Set(ids).size, 237)
      assert.deepEqual(ids, ordered.map((row) => row.offer_id))
      assert.match(await page.locator('#main').innerText(), /That's all 237 offers/)
      const [request] = await Promise.all([
        page.waitForRequest((req) => req.url().includes('/v1/offers')),
        page.getByRole('link', { name: 'Joined', exact: true }).click(),
      ])
      const reset = new URL(request.url())
      assert.equal(reset.searchParams.get('trust'), 'joined')
      assert.equal(reset.searchParams.has('cursor'), false)
      await page.locator('[data-offer-card]').first().waitFor()
      const joined = await page.locator('[data-offer-id]').evaluateAll((nodes) => nodes.map((node) => node.getAttribute('data-trust')))
      assert.deepEqual(joined, ordered.filter((row) => row.listing_trust === 'joined').map(() => 'joined'))
      await context.close()

      const errorContext = await browser.newContext({ viewport: { width: viewport.width, height: viewport.height }, reducedMotion: 'reduce' })
      const errorPage = await errorContext.newPage()
      let failed = false
      await errorPage.route(/\/v1\/offers(\?|$)/, async (route) => {
        const url = route.request().url()
        if (url.includes('cursor=') && !failed) {
          failed = true
          await route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"unavailable"}' })
          return
        }
        const first = ordered.slice(0, 2)
        const body = url.includes('cursor=')
          ? { offers: [ordered[2]], next_cursor: null }
          : { offers: first, next_cursor: 'page-2' }
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
      })
      await errorPage.goto(base, { waitUntil: 'networkidle' })
      await errorPage.locator('[data-load-more]').click()
      await errorPage.getByRole('alert').waitFor()
      assert.equal(await errorPage.locator('[data-offer-card]').count(), 2)
      assert.equal(await errorPage.getByRole('button', { name: 'Retry' }).count(), 1)
      await errorPage.getByRole('button', { name: 'Retry' }).click()
      await errorPage.waitForFunction(() => document.querySelectorAll('[data-offer-card]').length === 3)
      assert.equal(await errorPage.locator('[data-load-more]').count(), 0)
      await errorContext.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
