import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { heroH1, heroSupport, setupHref } from './hero-copy.mjs'

const publicDeals = [
  { kind: 'affiliate', state: 'active' },
  { kind: 'swap', state: 'completed' },
  { kind: 'affiliate', state: 'declined' },
]

test('the home page keeps its promise, both paths and its setup link on every screen', { timeout: 120_000 }, async (t) => {
  const visit = await openLanding(t)
  for (const viewport of everyScreen) {
    const page = await visit('', viewport)
    const at = `at ${viewport.width}`
    const heading = page.getByRole('heading', { level: 1 })
    assert.equal((await heading.textContent()).trim(), heroH1, at)
    assert.equal(await page.getByText(heroSupport).count(), 1, at)
    const connect = page.locator('#hero').getByRole('link', { name: 'Connect your agent' }).first()
    const box = await connect.boundingBox()
    assert.ok(box.height >= 44 && box.y + box.height <= viewport.height, `connect is on the first screen ${at}`)
    assert.equal(await page.getByRole('main').getByRole('link', { name: 'Get customers', exact: true }).getAttribute('href'), '/makers/')
    assert.equal(await page.getByRole('main').getByRole('link', { name: 'Earn from your content', exact: true }).getAttribute('href'), '/publishers/')
    assert.ok(await sidewaysScroll(page) <= 0, `scrolls sideways ${at}`)
    await page.close()
  }
  assert.equal(setupHref, '/landing-v9/agents/')
})

test('the home page has no accessibility problems by day or by night', { timeout: 120_000 }, async (t) => {
  const visit = await openLanding(t)
  for (const viewport of [phone, desktop]) {
    const page = await visit('', viewport)
    assert.deepEqual(await accessibilityProblems(page), [], `dusk at ${viewport.width}`)
    await page.getByRole('radio', { name: /They bargain/ }).check()
    assert.deepEqual(await accessibilityProblems(page), [], `night at ${viewport.width}`)
    await page.close()
  }
})

test('the example night follows the permissions you choose', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('', desktop)
  const rules = page.locator('#approval-rules')
  assert.equal(await rules.getByText('A deal is ready.').count(), 1)
  await rules.getByRole('radiogroup', { name: /Say the final yes/ }).getByRole('radio', { name: 'Agent decides' }).check()
  assert.equal(await rules.getByText('Deal made.').count(), 1)
  assert.match(await rules.innerText(), /Planned in this form/)
})

test('live deals show real ones when there are any and say so when they are simulated', { timeout: 60_000 }, async (t) => {
  const visitEmpty = await openLanding(t, { '**/v1/deals/recent': { deals: [] } })
  const empty = await visitEmpty('', desktop)
  assert.match(await empty.locator('#live-deals').innerText(), /Simulated, to show how it will look/)

  const visitLive = await openLanding(t, { '**/v1/deals/recent': { deals: publicDeals } })
  const live = await visitLive('', desktop)
  const text = await live.locator('#live-deals').innerText()
  assert.match(text, /Referral program/)
  assert.match(text, /Mention swap/)
  assert.match(text, /the two sides pay each other directly/)
  assert.doesNotMatch(text, /Simulated/)
})
