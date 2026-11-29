import assert from 'node:assert/strict'
import { existsSync, mkdirSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import AxeBuilder from '@axe-core/playwright'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { catalogFixtureRows } from './fixtures.mjs'
import { unverifiedTag } from './trust.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = resolve(root, '../..')
const proof = resolve(repo, 'proof/d157')
const artifacts = '/opt/cursor/artifacts'
const chrome = ['/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => existsSync(path))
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
      assert.ok(box.y < viewport.height, `first card starts at ${box.y} on ${viewport.tag}`)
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
      assert.match(footer, /agrees the terms and places the offer/)
      const joinedBadge = (await card.locator('span.border-2').innerText()).replace('↗', '').trim()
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
