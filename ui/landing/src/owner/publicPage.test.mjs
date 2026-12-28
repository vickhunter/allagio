import assert from 'node:assert/strict'
import test from 'node:test'
import { pageInState, pageToDecide } from '../finished/fixtures.mjs'
import { accessibilityProblems, desktop, everyScreen, openLanding, sidewaysScroll } from '../testing/landing-page.mjs'
import { otherName, previewOf, publicPageNews } from './publicPage.ts'

const address = '/owner/deals/deal_done/page'

async function openPage(t, view, { status = 200, onPut } = {}) {
  const visit = await openLanding(t)
  return async (viewport = desktop) => {
    const sent = []
    const page = await visit('live/', viewport)
    await page.route(/\/owner\/api\//, (route) => {
      const request = route.request()
      if (request.method() !== 'GET') {
        sent.push([request.method(), new URL(request.url()).pathname, request.postDataJSON()])
        return route.fulfill(onPut ?? { json: {} })
      }
      return request.url().includes('/deals/deal_done/page') ? route.fulfill({ status, json: view }) : route.fulfill({ json: { members: [] } })
    })
    await page.goto(new URL(address, page.url()).href, { waitUntil: 'networkidle' })
    return { page, sent, text: () => page.locator('main').innerText() }
  }
}

test('the preview shows what is being typed, and hides the price as soon as one side asks', () => {
  const own = { name: ' Tidewater ', website: 'https://tidewater.example', comment: '', hide_price: false }
  const shown = previewOf(pageToDecide, own)
  assert.equal(shown.sides[0].name, 'Tidewater')
  assert.equal(shown.price, '€260')
  const hidden = previewOf(pageToDecide, { ...own, hide_price: true })
  assert.equal(hidden.price, 'Hidden by an owner')
  assert.doesNotMatch(JSON.stringify(hidden), /260/)
  assert.doesNotMatch(JSON.stringify(previewOf({ ...pageToDecide, they_hide_price: true }, own)), /260/)
})

test('the preview names the payee as they name themselves', () => {
  const payee = { ...pageToDecide, you: 1, yours: { name: '', website: '', comment: '', hide_price: false } }
  assert.equal(previewOf(payee, { ...payee.yours, name: 'Harbour Notes' }).proof.at(-1).text, 'Harbour Notes confirmed that the money arrived.')
  assert.equal(previewOf(payee, payee.yours).proof.at(-1).text, 'The other side confirmed that the money arrived.')
  assert.equal(previewOf(payee, payee.yours).proof.length, payee.page.proof.length)
})

test('a swap has no price to hide', () => {
  const swap = { ...pageToDecide, paid: ['', ''], payees: [], page: { ...pageToDecide.page, price: 'No money' } }
  assert.equal(previewOf(swap, { ...swap.yours, hide_price: true }).price, 'No money')
})

test('the other side has a name only once they wrote one', () => {
  assert.equal(otherName(pageToDecide), 'The Lock Keeper')
  const [you, them] = pageToDecide.page.sides
  assert.equal(otherName({ ...pageToDecide, page: { ...pageToDecide.page, sides: [you, { ...them, name: '' }] } }), 'the other side')
})

test('the deal says what its public page waits for', () => {
  assert.equal(publicPageNews({}), undefined)
  const headline = (state, theySaidYes = false) => publicPageNews({ public_page: { state, they_said_yes: theySaidYes } }).headline
  assert.equal(headline('form'), 'Show this deal to others?')
  assert.equal(headline('form', true), 'They want to show this deal to others')
  assert.equal(headline('live', true), 'This deal is public')
})

test('an owner reads the exact page and says yes to it', async (t) => {
  const open = await openPage(t, pageToDecide)
  for (const size of everyScreen) {
    const { page, sent, text } = await open(size)
    assert.match(await text(), /Show this deal to others\?/)
    assert.deepEqual(await accessibilityProblems(page), [])
    assert.equal(await sidewaysScroll(page), 0)
    await page.getByLabel('Your name on the page').fill('Tidewater')
    await page.getByLabel('Your website').fill('https://tidewater.example')
    await page.getByText('Hide the price').click()
    assert.match(await text(), /Hidden by an owner/)
    await page.getByRole('button', { name: 'Yes, show this page' }).click()
    await page.waitForLoadState('networkidle')
    assert.deepEqual(sent, [['PUT', '/owner/api/deals/deal_done/page', { name: 'Tidewater', website: 'https://tidewater.example', comment: '', hide_price: true, page_hash: 'sha256:first' }]])
  }
})

test('a yes to a page that changed meanwhile is refused with a way to read it', async (t) => {
  const open = await openPage(t, pageInState('changed'), { onPut: { status: 409, json: { reason: 'page_changed', error: 'The page changed while you were reading it.' } } })
  const { page, text } = await open()
  assert.match(await text(), /The page changed\./)
  await page.getByRole('button', { name: 'Yes, show this page' }).click()
  await page.getByRole('button', { name: 'Read the new page' }).waitFor()
})

const states = {
  waiting: [pageInState('waiting', { your_yes_at: '2027-01-11T09:00:00Z' }), /You said yes\. It isn’t public yet\./, 'Take back your yes'],
  live: [pageInState('live', { url: 'https://allagio.dev/deals/tidewater-and-the-lock-keeper', published_at: '2027-01-12T09:00:00Z' }), /Your deal is public\./, 'Take it down'],
}

for (const [state, [view, headline, button]] of Object.entries(states)) {
  test(`an owner can stop a page that is ${state}`, async (t) => {
    const open = await openPage(t, view)
    for (const size of everyScreen) {
      const { page, sent, text } = await open(size)
      assert.match(await text(), headline)
      assert.deepEqual(await accessibilityProblems(page), [])
      assert.equal(await sidewaysScroll(page), 0)
      await page.getByRole('button', { name: button }).click()
      await page.waitForLoadState('networkidle')
      assert.deepEqual(sent.map(([method, path]) => [method, path]), [['POST', '/owner/api/deals/deal_done/page/withdraw']])
    }
  })
}

test('a page that is down comes back only through the form', async (t) => {
  const open = await openPage(t, pageInState('down', { taken_down: { at: '2027-01-14T09:00:00Z', by_you: false } }))
  for (const size of everyScreen) {
    const { page, text } = await open(size)
    assert.match(await text(), /By The Lock Keeper, on 14 January 2027\./)
    assert.deepEqual(await accessibilityProblems(page), [])
    assert.equal(await sidewaysScroll(page), 0)
    await page.getByRole('button', { name: 'Read the page again' }).click()
    assert.match(await text(), /Show this deal to others\?/)
  }
})

test('a page that is down cannot come back while the deal is in dispute', async (t) => {
  const open = await openPage(t, pageInState('down', { finished: false, taken_down: { at: '2027-01-14T09:00:00Z', by_you: true } }))
  const { page, text } = await open()
  assert.match(await text(), /It can’t come back now/)
  assert.equal(await page.getByRole('button', { name: 'Read the page again' }).count(), 0)
})

test('a deal that is not finished says why it has no page', async (t) => {
  const open = await openPage(t, { reason: 'not_finished', error: 'This deal isn’t finished yet.' }, { status: 409 })
  const { text } = await open()
  assert.match(await text(), /This deal isn’t finished yet\./)
})
