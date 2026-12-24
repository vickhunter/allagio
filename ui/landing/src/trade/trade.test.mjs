import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, sidewaysScroll } from '../testing/landing-page.mjs'

test('the trade page explains a trade and starts one', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('trade/', desktop)
  const main = page.locator('main')
  assert.match(await main.innerText(), /are made up/)
  assert.equal(await main.getByRole('link', { name: 'Start a trade' }).getAttribute('href'), '/start/?goal=trade')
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
