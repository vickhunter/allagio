import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, sidewaysScroll } from '../testing/landing-page.mjs'

const deals = [
  { kind: 'affiliate', state: 'active', offerer: { listed: true, name: 'Harbor Hosting' } },
  { kind: 'swap', state: 'awaiting' },
]

test('with no real deals the page says the boats are simulated, and filters them', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t, { '**/v1/deals/recent': { deals: [] } })
  const page = await visit('live/', desktop)
  const canal = page.getByRole('region', { name: 'Deals' })
  assert.match(await page.locator('main').innerText(), /Simulated, to show how it will look/)
  await page.getByRole('radio', { name: 'Looking' }).check()
  const shown = await canal.innerText()
  assert.match(shown, /Looking/)
  assert.doesNotMatch(shown, /Agreed|Bargaining|Delivered/)
})

test('when the deals cannot be loaded the page does not claim there are none', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const text = await (await visit('live/', desktop)).locator('main').innerText()
  assert.match(text, /could not be loaded/)
  assert.doesNotMatch(text, /no real deals/)
})

test('real deals show their kind and stage, never a name', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t, { '**/v1/deals/recent': { deals } })
  const page = await visit('live/', desktop)
  const text = await page.locator('main').innerText()
  assert.match(text, /Referral program\s+Agreed/)
  assert.match(text, /Mention swap\s+Waiting for a yes/)
  assert.doesNotMatch(text, /Simulated|Harbor Hosting/)
  assert.equal(await page.getByRole('radio', { name: 'Delivered' }).count(), 0)
})

test('the live page fits and is accessible on every screen', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t, { '**/v1/deals/recent': { deals: [] } })
  for (const viewport of everyScreen) {
    const page = await visit('live/', viewport)
    assert.ok(await sidewaysScroll(page) <= 0, `scrolls sideways at ${viewport.width}`)
    assert.deepEqual(await accessibilityProblems(page), [], `at ${viewport.width}`)
    await page.context().close()
  }
})
