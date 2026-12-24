import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = resolve(root, '../..')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const viewports = [{ width: 390, height: 844, tag: '390' }, { width: 1440, height: 900, tag: '1440' }]

function publicCopy(value) {
  return String(value || '').replace(/\bpartners?\b/gi, ' ').replace(/\s+/g, ' ').trim()
}

function catalogOffers() {
  const text = readFileSync(resolve(repo, 'catalog/expansion.jsonl'), 'utf8')
  const offers = []
  for (const line of text.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed) continue
    const row = JSON.parse(trimmed)
    const quote = String(row.commission_quote || '').trim()
    const fonte = String(row.fonte || '').trim()
    const terms = quote && fonte ? `${quote} — ${fonte}` : quote
    const name = publicCopy(row.programma || row.vendor || row.id)
    if (!row.id || !name || !row.category) continue
    offers.push({
      offer_id: row.id,
      product_name: name,
      product_tagline: '',
      maker_name: publicCopy(row.vendor || ''),
      category: row.category,
      listing_trust: 'unverified',
      commission_text: quote,
      terms,
      source_url: row.source_url || '',
      apply_url: row.apply_url || '',
      commission_source: row.source_url || '',
      last_checked: row.last_checked || '',
      commission_type: 'quoted',
      commission_value: 0,
      cookie_duration_days: 0,
    })
  }
  return offers
}

const offers = catalogOffers()

function haystack(offer) {
  return [offer.product_name, offer.product_tagline, offer.maker_name, offer.terms, offer.commission_text].join('\n').toLowerCase()
}

function matching(url) {
  const q = (url.searchParams.get('q') || '').trim().toLowerCase()
  const category = (url.searchParams.get('category') || '').trim()
  const trust = (url.searchParams.get('trust') || '').trim()
  return offers.filter((offer) => {
    if (q && !haystack(offer).includes(q)) return false
    if (category && offer.category !== category) return false
    if (trust && offer.listing_trust !== trust) return false
    return true
  })
}

function pageOf(url) {
  const limitRaw = url.searchParams.get('limit')
  const limit = limitRaw ? Number(limitRaw) : 50
  const cursor = url.searchParams.get('cursor') || ''
  const start = cursor.startsWith('off:') ? Number(cursor.slice(4)) || 0 : 0
  const rows = matching(url)
  const slice = rows.slice(start, start + limit)
  const next = start + limit < rows.length ? `off:${start + limit}` : null
  return { rows, slice, next }
}

async function shot(page, name) {
  mkdirSync(artifacts, { recursive: true })
  await page.screenshot({ path: resolve(artifacts, `${name}.png`), fullPage: true })
}

async function fits(page, label) {
  const scroll = await page.evaluate(() => document.documentElement.scrollWidth)
  const width = page.viewportSize().width
  assert.ok(scroll <= width, `${label} scrollWidth ${scroll} > ${width}`)
}

test('seeded catalog browse shows hosting, a category, and the centered grid', { timeout: 180_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  assert.ok(offers.length >= 200, `seed catalog has ${offers.length} offers`)
  const hosting = matching(new URL('http://local/?q=hosting'))
  const devTools = matching(new URL('http://local/?category=dev-tools'))
  assert.ok(hosting.length >= 2, `hosting matches ${hosting.length}`)
  assert.ok(devTools.length >= 6, `dev-tools matches ${devTools.length}`)
  console.log(`seed catalog ${offers.length}; hosting ${hosting.length}; dev-tools ${devTools.length}`)

  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const origin = `http://127.0.0.1:${address.port}`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  try {
    for (const viewport of viewports) {
      const context = await browser.newContext({
        viewport: { width: viewport.width, height: viewport.height },
        reducedMotion: 'reduce',
        colorScheme: 'light',
      })
      const page = await context.newPage()
      await page.route('**/v1/offers**', async (route) => {
        const url = new URL(route.request().url())
        const parts = url.pathname.split('/').filter(Boolean)
        const at = parts.lastIndexOf('offers')
        if (at === parts.length - 2) {
          const id = decodeURIComponent(parts[at + 1])
          const row = offers.find((item) => item.offer_id === id)
          if (!row) {
            await route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ error: 'That offer is not listed.' }) })
            return
          }
          await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ offer: row }) })
          return
        }
        const pageRows = pageOf(url)
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ offers: pageRows.slice, next_cursor: pageRows.next }),
        })
      })
      try {
        await page.goto(`${origin}/landing-v9/marketplace/?q=hosting`, { waitUntil: 'networkidle' })
        await page.locator('[data-offer-card]').nth(hosting.length - 1).waitFor()
        assert.equal(await page.locator('[data-offer-card]').count(), hosting.length)
        await page.getByText(`That's all ${hosting.length} offers.`).waitFor()
        const aligned = await page.evaluate(() => {
          const bar = document.querySelector('.site-bar').getBoundingClientRect()
          const market = document.querySelector('[data-market]').getBoundingClientRect()
          return { barLeft: bar.left, marketLeft: market.left, barWidth: bar.width, marketWidth: market.width }
        })
        assert.ok(Math.abs(aligned.barLeft - aligned.marketLeft) < 2, `column left ${aligned.marketLeft} vs header ${aligned.barLeft}`)
        assert.ok(Math.abs(aligned.barWidth - aligned.marketWidth) < 2, `column width ${aligned.marketWidth} vs header ${aligned.barWidth}`)
        await fits(page, `seed hosting ${viewport.tag}`)
        await shot(page, `d206-marketplace-hosting-${viewport.tag}`)

        await page.goto(`${origin}/landing-v9/marketplace/?category=dev-tools`, { waitUntil: 'networkidle' })
        await page.locator('[data-offer-card]').nth(devTools.length - 1).waitFor()
        assert.equal(await page.locator('[data-offer-card]').count(), devTools.length)
        await page.getByText(`That's all ${devTools.length} offers.`).waitFor()
        if (viewport.tag === '1440') {
          const row = await page.evaluate(() => {
            const cards = [...document.querySelectorAll('[data-offer-card]')].map((el) => el.getBoundingClientRect())
            const top = cards[0].top
            return cards.filter((card) => Math.abs(card.top - top) < 8).length
          })
          assert.ok(row >= 3, `first row has ${row} cards`)
        }
        await fits(page, `seed category ${viewport.tag}`)
        await shot(page, `d206-marketplace-category-${viewport.tag}`)

        await page.goto(`${origin}/landing-v9/marketplace/?q=zzzz-no-offer`, { waitUntil: 'networkidle' })
        const empty = page.locator('[data-empty-filters]')
        await empty.waitFor()
        assert.match(await empty.innerText(), /No offers match this search\./)
        await shot(page, `d206-marketplace-empty-${viewport.tag}`)

        await page.goto(`${origin}/landing-v9/marketplace/${encodeURIComponent(hosting[0].offer_id)}`, { waitUntil: 'networkidle' })
        await page.locator('[data-offer-page]').waitFor()
        assert.match(await page.locator('[data-offer-page]').innerText(), new RegExp(hosting[0].product_name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
        await page.getByText('How an agent takes this').waitFor()
        await fits(page, `seed offer ${viewport.tag}`)
        await shot(page, `d206-offer-${viewport.tag}`)

        await page.goto(`${origin}/landing-v9/reference/`, { waitUntil: 'networkidle' })
        await page.getByRole('heading', { name: 'Authentication' }).waitFor()
        await fits(page, `reference ${viewport.tag}`)
        await shot(page, `d206-reference-${viewport.tag}`)

        await page.goto(`${origin}/landing-v9/`, { waitUntil: 'networkidle' })
        await page.locator('h1').first().waitFor()
        await fits(page, `home ${viewport.tag}`)
        await page.screenshot({ path: resolve(artifacts, `d206-home-${viewport.tag}.png`), fullPage: false })
      } finally {
        await context.close()
      }
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
