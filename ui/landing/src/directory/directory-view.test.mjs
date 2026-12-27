import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { fixtureList } from './fixtures.mjs'

async function openDirectory(t, address, answer, viewport = phone) {
  const visit = await openLanding(t)
  const page = await visit('not-found/', viewport)
  await page.route('**/v1/directory/**', (route) => {
    const url = new URL(route.request().url())
    return route.fulfill(answer(url.pathname.endsWith('/makers') ? 'maker' : 'publisher', Object.fromEntries(url.searchParams)))
  })
  await page.goto(new URL(address, page.url().replace('not-found/', '')).href)
  return page
}

test('a failed list is an error, and an empty list says that nobody can join it yet', { timeout: 60_000 }, async (t) => {
  let fail = true
  const page = await openDirectory(t, 'makers/', () => (fail ? { status: 503, json: { error: 'unavailable' } } : { json: { items: [], next_cursor: null, total: 0 } }))
  const empty = page.getByRole('heading', { name: 'No makers are listed yet.' })
  await page.getByRole('alert').getByText('The list could not load.').waitFor()
  assert.equal(await empty.count(), 0)
  fail = false
  await page.getByRole('button', { name: 'Retry' }).click()
  await empty.waitFor()
  assert.equal(await page.getByRole('alert').count(), 0)
  assert.equal(await page.getByRole('searchbox', { name: 'Search' }).count(), 0)
  assert.match(await page.locator('#directory').getByRole('link', { name: 'Connect your agent' }).getAttribute('href'), /^\/start\//)
})

test('a list shows audience as a range and narrows by subject', { timeout: 60_000 }, async (t) => {
  for (const viewport of [phone, desktop]) {
    const page = await openDirectory(t, 'publishers/', (kind, query) => ({ json: fixtureList(kind, { ...query, limit: 24 }) }), viewport)
    const rows = page.locator('[data-member]')
    await rows.nth(1).waitFor()
    assert.match(await rows.first().innerText(), /1,000 to 10,000 readers a month/)
    assert.deepEqual(await accessibilityProblems(page), [])
    assert.ok(await sidewaysScroll(page) <= 0)
    await page.getByRole('combobox', { name: 'Subject' }).selectOption('notes')
    await page.waitForFunction(() => document.querySelectorAll('[data-member]').length === 1)
    assert.match(await rows.innerText(), /TEST Notes Weekly/)
    await page.getByRole('searchbox', { name: 'Search' }).fill('nobody')
    await page.getByRole('searchbox', { name: 'Search' }).press('Enter')
    await page.getByText('No publishers match this search.').waitFor()
  }
})
