import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, sidewaysScroll } from '../testing/landing-page.mjs'

test('the trade page says it is planned and sends people to what works today', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('trade/', desktop)
  const main = page.locator('main')
  assert.match(await main.innerText(), /^Planned\. Spots inside apps don’t exist in Allagio yet/)
  assert.match(await main.getByRole('link', { name: 'Connect your agent' }).getAttribute('href'), /^\/start\//)
  assert.equal(await main.getByRole('button', { name: /trade/i }).count(), 0)
})

test('the trade page fits and is accessible on every screen', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  for (const viewport of everyScreen) {
    const page = await visit('trade/', viewport)
    assert.ok(await sidewaysScroll(page) <= 0, `scrolls sideways at ${viewport.width}`)
    assert.deepEqual(await accessibilityProblems(page), [], `at ${viewport.width}`)
    await page.context().close()
  }
})
