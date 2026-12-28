import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, sidewaysScroll } from '../testing/landing-page.mjs'
import { publishedDeal } from './fixtures.mjs'

const openWith = async (t, answers) => {
  const visit = await openLanding(t, answers)
  return async (path, viewport = desktop) => {
    const page = await visit('live/', viewport)
    await page.goto(new URL(path, page.url()).href, { waitUntil: 'networkidle' })
    return { page, text: await page.locator('main').innerText() }
  }
}

test('the empty list says so and shows no example', async (t) => {
  const open = await openWith(t, { '**/v1/deals/finished': { deals: [], total: 0 } })
  for (const size of everyScreen) {
    const { page, text } = await open('/deals/', size)
    assert.match(text, /No finished deal has been published yet\./)
    assert.match(text, /What has to be true/)
    assert.equal(await page.locator('main li').count(), 0)
    assert.equal(await sidewaysScroll(page), 0)
    assert.deepEqual(await accessibilityProblems(page), [])
  }
})

test('the list links each deal by the names of its two sides', async (t) => {
  const swap = { ...publishedDeal, slug: 'swap', price: 'No money', title: 'A swap' }
  const open = await openWith(t, { '**/v1/deals/finished': { deals: [publishedDeal, swap], total: 2 } })
  for (const size of everyScreen) {
    const { page, text } = await open('/deals/', size)
    assert.match(text, /Deals that are done\./)
    assert.match(text, /€260\s+10 January 2027/)
    assert.equal(await page.getByRole('link', { name: 'Tidewater and The Lock Keeper' }).first().getAttribute('href'), `/deals/${publishedDeal.slug}`)
    assert.equal(await sidewaysScroll(page), 0)
    assert.deepEqual(await accessibilityProblems(page), [])
  }
})

test('a finished deal shows who gave what and how Allagio knows', async (t) => {
  const gone = { obligation: 'other', there: false, at: '2027-01-21T08:00:00Z', text: 'The mention was gone when Allagio last looked.' }
  const open = await openWith(t, { '**/v1/deals/finished/*': { ...publishedDeal, last_looks: [...publishedDeal.last_looks, gone] } })
  for (const size of everyScreen) {
    const { page, text } = await open(`/deals/${publishedDeal.slug}`, size)
    assert.match(text, /Tidewater and The Lock Keeper/)
    assert.match(text, /“They paid the day after it went up\.”/)
    assert.match(text, /5 January 2027/)
    assert.match(text, /The mention was gone when Allagio last looked\./)
    assert.equal(await page.getByRole('link', { name: 'tidewater.example' }).getAttribute('rel'), 'nofollow noopener')
    assert.equal(await sidewaysScroll(page), 0)
    assert.deepEqual(await accessibilityProblems(page), [])
  }
})

test('an address that is not a web page never becomes a link', async (t) => {
  const [first, second] = publishedDeal.sides
  const open = await openWith(t, { '**/v1/deals/finished/*': { ...publishedDeal, sides: [{ ...first, website: 'javascript:alert(1)' }, second] } })
  const { page } = await open(`/deals/${publishedDeal.slug}`)
  assert.equal(await page.locator('a[href^="javascript"]').count(), 0)
})

test('a deal that is not public says only that', async (t) => {
  const visit = await openLanding(t)
  for (const size of everyScreen) {
    const page = await visit('live/', size)
    await page.route('**/v1/deals/finished/*', (route) => route.fulfill({ status: 404, json: { reason: 'not_found' } }))
    await page.goto(new URL('/deals/taken-down', page.url()).href, { waitUntil: 'networkidle' })
    assert.match(await page.locator('main').innerText(), /No deal to see here\./)
    assert.equal(await sidewaysScroll(page), 0)
    assert.deepEqual(await accessibilityProblems(page), [])
  }
})

test('a page that could not be read is not called missing', async (t) => {
  const visit = await openLanding(t)
  const page = await visit('live/', desktop)
  await page.route('**/v1/deals/finished**', (route) => route.fulfill({ status: 500, json: {} }))
  await page.route('**/v1/deals/finished/*', (route) => route.fulfill({ status: 500, json: {} }))
  await page.goto(new URL('/deals/any', page.url()).href, { waitUntil: 'networkidle' })
  assert.match(await page.locator('main').innerText(), /This page could not load/)
  await page.goto(new URL('/deals/', page.url()).href, { waitUntil: 'networkidle' })
  assert.match(await page.locator('main').innerText(), /could not load/)
})
