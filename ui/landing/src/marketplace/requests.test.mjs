import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { catalogFixtureRows } from './fixtures.mjs'

const listed = (id, asks) => ({
  request: {
    id,
    expires_at: '2027-02-08T12:00:00Z',
    asks: { title: 'A short video about getting paid on time', looking_for: 'One minute on how freelancers chase late invoices.', gives: 'A free year of the app.', ...asks },
  },
  party: 'orp:allagio.example/them',
  pitch: 'Request, not an offer: A short video. Answer it with a proposal.',
})
const video = listed('req_1', { space_kinds: ['video.segment'], topics: ['work.freelancing'], price: { amount_minor: 25000, currency: 'EUR' } })
const open = listed('req_2', { title: 'A mention in a newsletter for designers' })

const answers = {
  '**/v1/offers*': { offers: catalogFixtureRows() },
  '**/v1/requests?*': { requests: [video, open] },
  '**/v1/requests/req_1': video,
}

test('the marketplace shows requests apart from offers', { timeout: 90_000 }, async (t) => {
  const visit = await openLanding(t, answers)
  for (const viewport of everyScreen) {
    const page = await visit('marketplace/', viewport)
    const shelf = page.getByRole('region', { name: 'What others are looking for' })
    assert.match(await shelf.innerText(), /requests, not offers[\s\S]*Wants a video[\s\S]*€250[\s\S]*Until 8 February[\s\S]*up to you/i)
    assert.equal(await shelf.locator('[data-offer-card]').count(), 0)
    assert.ok(await sidewaysScroll(page) <= 0, `at ${viewport.width}`)
    if (viewport === phone || viewport === desktop) assert.deepEqual(await accessibilityProblems(page), [], `at ${viewport.width}`)
    await page.context().close()
  }
  const filtered = await visit('marketplace/?trust=verified', desktop)
  assert.equal(await filtered.getByText('What others are looking for').count(), 0)
})

test('a request has its own page, with a line for your agent', { timeout: 90_000 }, async (t) => {
  const visit = await openLanding(t, answers)
  for (const viewport of everyScreen) {
    const page = await visit('marketplace/req_1', viewport)
    const main = await page.locator('main').innerText()
    assert.match(main, /Request, not an offer[\s\S]*getting paid on time[\s\S]*€250[\s\S]*In return: A free year of the app\.[\s\S]*A video[\s\S]*v1\/requests\/req_1, then answer that request/)
    assert.ok(await sidewaysScroll(page) <= 0, `at ${viewport.width}`)
    if (viewport === phone || viewport === desktop) assert.deepEqual(await accessibilityProblems(page), [], `at ${viewport.width}`)
    await page.context().close()
  }
  const gone = await visit('marketplace/req_gone', phone)
  await gone.getByRole('heading', { name: 'This request is no longer listed.' }).waitFor()
})
