import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { pageFromRows } from './catalog.mjs'
import { categories } from './categories.mjs'
import {
  agentTakeCall, collectedHeading, commissionLine, dayWindow, emptyFilterCopy, offerIdFromPath, staticShell,
} from './trust.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const viewports = [{ width: 390, height: 844, tag: '390' }, { width: 1440, height: 900, tag: '1440' }]

const rows = [
  {
    offer_id: 'host-1',
    product_name: 'Harbor Hosting',
    product_tagline: 'Hosting for a listed program.',
    maker_name: 'Harbor',
    category: 'dev-tools',
    listing_trust: 'unverified',
    commission_text: '20% of the first payment.',
    commission_type: 'percentage',
    commission_value: 20,
    cookie_duration_days: 30,
    terms: 'Paid monthly.',
    source_url: 'https://programs.test/harbor',
    apply_url: 'https://programs.test/harbor/apply',
    commission_source: 'https://programs.test/harbor',
  },
  {
    offer_id: 'mail-1',
    product_name: 'Cedar Mail',
    product_tagline: 'Notes by email.',
    maker_name: 'Cedar',
    category: 'email-newsletter',
    listing_trust: 'joined',
    commission_text: '15% of the first year.',
    commission_type: 'percentage',
    commission_value: 15,
  },
  {
    offer_id: 'bare-1',
    product_name: 'Bare Tool',
    product_tagline: '',
    maker_name: '',
    category: 'dev-tools',
    listing_trust: 'joined',
    commission_value: 0,
    cookie_duration_days: 0,
    refund_window_days: 0,
    terms: '',
    commission_text: '',
  },
]

function haystack(row) {
  return [row.product_name, row.product_tagline, row.maker_name, row.terms, row.commission_text].join('\n').toLowerCase()
}

function matching(url) {
  const q = (url.searchParams.get('q') || '').trim().toLowerCase()
  const category = (url.searchParams.get('category') || '').trim()
  const trust = (url.searchParams.get('trust') || '').trim()
  return rows.filter((row) => {
    if (q && !haystack(row).includes(q)) return false
    if (category && row.category !== category) return false
    if (trust && row.listing_trust !== trust) return false
    return true
  })
}

test('category options match the catalog taxonomy', () => {
  const file = JSON.parse(readFileSync(new URL('../../public/categories.json', import.meta.url), 'utf8'))
  assert.deepEqual(categories, file)
})

test('search matches the maker and the description', () => {
  const catalog = [{
    offer_id: 'a',
    product_name: 'Desk',
    product_tagline: 'Hosting for notes',
    maker_name: 'Lumen',
    terms: 'Paid monthly',
    category: 'dev-tools',
    listing_trust: 'unverified',
  }]
  assert.equal(pageFromRows(catalog, '?q=lumen').offers[0].id, 'a')
  assert.equal(pageFromRows(catalog, '?q=hosting').offers.length, 1)
  assert.equal(pageFromRows(catalog, '?category=dev-tools').offers.length, 1)
  assert.equal(pageFromRows(catalog, '?q=zzzz').offers.length, 0)
  assert.equal(pageFromRows(catalog, '?category=email-newsletter').offers.length, 0)
})

test('blank terms stay hidden and the offer path is the id', () => {
  assert.equal(commissionLine({ commission_value: 0, commission_type: 'percentage' }), '')
  assert.equal(commissionLine({ commission_value: 20, commission_type: 'percentage' }), '20%')
  assert.equal(dayWindow(0), '')
  assert.equal(dayWindow(30), '30 days')
  assert.equal(emptyFilterCopy({ q: 'hosting' }), 'No offers match this search.')
  assert.equal(emptyFilterCopy({ category: 'dev-tools' }), 'No offers in this category.')
  assert.equal(emptyFilterCopy({ trust: 'verified' }), 'No verified offers.')
  assert.equal(emptyFilterCopy({ trust: 'joined' }), 'No joined offers.')
  assert.equal(offerIdFromPath('/marketplace/host-1'), 'host-1')
  assert.equal(offerIdFromPath('/landing-v9/marketplace/host-1/'), 'host-1')
  assert.equal(offerIdFromPath('/landing-v9/marketplace/'), '')
  assert.equal(agentTakeCall('host-1'), 'join_offer\n{"offer_id":"host-1"}')
  assert.match(staticShell, /method="get"/)
  assert.match(staticShell, /name="q"/)
  assert.match(staticShell, /name="category"/)
  assert.match(staticShell, /<!--market-results-->/)
  const feature = readFileSync(resolve(root, '../../scripts/d206/marketplace-browse.feature'), 'utf8')
  assert.match(feature, /Scenario: visitor finds a dev-tools offer by search/)
  assert.match(feature, /Scenario: visitor opens an offer page/)
})

async function boot() {
  assert.ok(chrome, 'chrome is required')
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  return {
    browser,
    origin: `http://127.0.0.1:${address.port}`,
    close: async () => {
      await browser.close()
      await server.close()
    },
  }
}

async function open(browser, origin, viewport) {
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
      const row = rows.find((item) => item.offer_id === id)
      if (!row) {
        await route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ error: 'That offer is not listed.' }) })
        return
      }
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ offer: row }) })
      return
    }
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        offers: matching(url),
        next_cursor: null,
        ...(url.searchParams.get('related') === '1' && {
          related_offers: [
            { ...rows[1], reason: 'Related, not an exact match' },
            { ...rows[1], offer_id: 'mail-2', product_name: 'Maple Mail', reason: 'Related, not an exact match' },
          ],
        }),
      }),
    })
  })
  return { context, page }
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

test('exploring related categories leaves the original filter in place', { timeout: 180_000 }, async () => {
  const session = await boot()
  try {
    const { context, page } = await open(session.browser, session.origin, viewports[0])
    try {
      await page.goto(`${session.origin}/landing-v9/marketplace/?category=dev-tools`)
      const explore = page.getByRole('link', { name: 'Explore related categories' })
      await explore.waitFor()
      assert.equal(await page.getByRole('link', { name: 'Cedar Mail' }).count(), 0)
      await explore.click()
      await page.waitForURL((url) => url.searchParams.get('category') === 'dev-tools' && url.searchParams.get('related') === '1')
      const related = page.getByRole('region', { name: 'Related offers' })
      await related.getByRole('link', { name: 'Cedar Mail' }).waitFor()
      const labels = related.getByText('Related, not an exact match')
      assert.equal(await labels.count(), 2)
      const firstCard = await related.locator('[data-offer-card]').first().boundingBox()
      const secondLabel = await labels.nth(1).boundingBox()
      assert.ok(secondLabel.y > firstCard.y + firstCard.height, 'the next label clears the preceding card')
      assert.equal(await page.getByRole('link', { name: 'Harbor Hosting' }).count(), 1)
      assert.equal(await related.getByRole('link', { name: 'Harbor Hosting' }).count(), 0)
      await fits(page, 'marketplace related offers')
      await shot(page, 'qa-225-390-related-layout')
    } finally {
      await context.close()
    }
  } finally {
    await session.close()
  }
})

test('visitor finds a dev-tools offer by search', { timeout: 180_000 }, async () => {
  const session = await boot()
  try {
    for (const viewport of viewports) {
      const { context, page } = await open(session.browser, session.origin, viewport)
      try {
        await page.goto(`${session.origin}/landing-v9/marketplace/`, { waitUntil: 'networkidle' })
        const search = page.locator('#offer-search')
        await search.waitFor()
        await page.keyboard.press('/')
        assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.id), 'offer-search')
        await search.fill('host')
        await page.keyboard.press('/')
        assert.equal(await search.inputValue(), 'host/')
        await search.fill('hosting')
        await page.getByRole('button', { name: 'Search', exact: true }).click()
        await page.waitForURL(/[?&]q=hosting/)
        await page.getByRole('link', { name: 'Harbor Hosting' }).waitFor()
        assert.equal(await page.getByRole('link', { name: 'Cedar Mail' }).count(), 0)
        assert.equal(await page.getByRole('link', { name: 'Bare Tool' }).count(), 0)
        const card = page.locator('[data-offer-card]').first()
        const shelf = await page.getByRole('region', { name: collectedHeading }).boundingBox()
        assert.ok(shelf && shelf.y < viewport.height, `the shelf starts at ${shelf && shelf.y} on ${viewport.tag}`)
        assert.equal(await card.count(), 1)
        await fits(page, `marketplace search ${viewport.tag}`)
        await shot(page, `d206-marketplace-hosting-${viewport.tag}`)

        await page.goto(`${session.origin}/landing-v9/marketplace/`, { waitUntil: 'networkidle' })
        await page.locator('#offer-category').selectOption('dev-tools')
        await page.getByRole('button', { name: 'Search', exact: true }).click()
        await page.waitForURL(/category=dev-tools/)
        await page.getByRole('link', { name: 'Harbor Hosting' }).waitFor()
        await page.getByRole('link', { name: 'Bare Tool' }).waitFor()
        assert.equal(await page.getByRole('link', { name: 'Cedar Mail' }).count(), 0)
        await fits(page, `marketplace category ${viewport.tag}`)
        await shot(page, `d206-marketplace-category-${viewport.tag}`)
      } finally {
        await context.close()
      }
    }
  } finally {
    await session.close()
  }
})

test('a search with no matches says so and clears', { timeout: 180_000 }, async () => {
  const session = await boot()
  try {
    for (const viewport of viewports) {
      const { context, page } = await open(session.browser, session.origin, viewport)
      try {
        await page.goto(`${session.origin}/landing-v9/marketplace/?q=zzzz-no-offer`, { waitUntil: 'networkidle' })
        const empty = page.locator('[data-empty-filters]')
        await empty.waitFor()
        assert.match(await empty.innerText(), /No offers match this search\./)
        assert.match(await empty.innerText(), /Clear filters/)
        await fits(page, `marketplace empty ${viewport.tag}`)
        await shot(page, `d206-marketplace-empty-${viewport.tag}`)
        await empty.getByRole('link', { name: 'Clear filters' }).click()
        await page.waitForURL((url) => !url.search)
        await page.getByRole('link', { name: 'Harbor Hosting' }).waitFor()
        await page.getByRole('link', { name: 'Cedar Mail' }).waitFor()

        await page.goto(`${session.origin}/landing-v9/marketplace/?trust=verified`, { waitUntil: 'networkidle' })
        const verified = page.locator('[data-empty-filters]')
        await verified.waitFor()
        assert.match(await verified.innerText(), /No verified offers\./)
        await page.goto(`${session.origin}/landing-v9/marketplace/?trust=joined`, { waitUntil: 'networkidle' })
        await page.getByRole('link', { name: 'Cedar Mail' }).waitFor()
        await page.goto(`${session.origin}/landing-v9/marketplace/?trust=joined&q=zzzz-no-offer`, { waitUntil: 'networkidle' })
        const joined = page.locator('[data-empty-filters]')
        await joined.waitFor()
        assert.match(await joined.innerText(), /No offers match this search\./)
      } finally {
        await context.close()
      }
    }
  } finally {
    await session.close()
  }
})

test('visitor opens an offer page', { timeout: 180_000 }, async () => {
  const session = await boot()
  try {
    for (const viewport of viewports) {
      const { context, page } = await open(session.browser, session.origin, viewport)
      try {
        await page.goto(`${session.origin}/landing-v9/marketplace/?q=hosting`, { waitUntil: 'networkidle' })
        await page.getByRole('link', { name: 'Harbor Hosting' }).click()
        await page.waitForURL(/\/marketplace\/host-1\/?$/)
        const offer = page.locator('[data-offer-page]')
        await offer.waitFor()
        const text = await offer.innerText()
        assert.match(text, /Harbor Hosting/)
        assert.match(text, /Maker\s+Harbor/)
        assert.match(text, /Commission\s*20%/)
        assert.match(text, /Cookie window\s+30 days|30 days\s+Cookie window/)
        assert.match(text, /Paid monthly\./)
        assert.match(text, /20% of the first payment\./)
        assert.match(text, /How an agent takes this/)
        assert.match(text, /browse_offers lists this offer/)
        const call = await page.locator('[data-agent-call]').textContent()
        assert.equal(call, 'join_offer\n{"offer_id":"host-1"}')
        await fits(page, `offer ${viewport.tag}`)
        await shot(page, `d206-offer-${viewport.tag}`)

        await page.goto(`${session.origin}/landing-v9/marketplace/bare-1`, { waitUntil: 'networkidle' })
        await page.locator('[data-offer-page]').waitFor()
        const bare = await page.locator('[data-offer-page]').innerText()
        assert.match(bare, /Bare Tool/)
        assert.doesNotMatch(bare, /Maker/)
        assert.doesNotMatch(bare, /Cookie window/)
        assert.doesNotMatch(bare, /Refund window/)
        assert.doesNotMatch(bare, /Commission/)
        assert.doesNotMatch(bare, /^Quote/m)
        assert.match(bare, /How an agent takes this/)
        await fits(page, `bare offer ${viewport.tag}`)
      } finally {
        await context.close()
      }
    }
  } finally {
    await session.close()
  }
})

test('marketplace, offer, and reference pages do not scroll sideways', { timeout: 180_000 }, async () => {
  const session = await boot()
  try {
    for (const viewport of viewports) {
      const { context, page } = await open(session.browser, session.origin, viewport)
      try {
        await page.goto(`${session.origin}/landing-v9/marketplace/`, { waitUntil: 'networkidle' })
        await page.locator('[data-offer-card]').first().waitFor()
        await fits(page, `marketplace ${viewport.tag}`)
        await page.goto(`${session.origin}/landing-v9/marketplace/host-1`, { waitUntil: 'networkidle' })
        await page.locator('[data-agent-call]').waitFor()
        await fits(page, `offer page ${viewport.tag}`)
        await page.goto(`${session.origin}/landing-v9/reference/`, { waitUntil: 'networkidle' })
        await page.getByRole('heading', { name: 'Authentication' }).waitFor()
        const method = page.getByRole('columnheader', { name: 'Method' }).first()
        assert.equal(await method.innerText(), 'Method')
        await fits(page, `reference ${viewport.tag}`)
        await shot(page, `d206-reference-${viewport.tag}`)
      } finally {
        await context.close()
      }
    }
  } finally {
    await session.close()
  }
})
