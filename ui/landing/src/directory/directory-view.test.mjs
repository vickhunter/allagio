import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { fixtureList, fixtureMember } from './fixtures.mjs'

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

test('a failed list is an error, and an empty list says how to join it', { timeout: 60_000 }, async (t) => {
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
  assert.match(await page.locator('#directory').getByRole('link', { name: 'Add yours' }).getAttribute('href'), /^\/owner\/listing\?as=maker/)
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

test('a profile shows what the owner approved, and a missing one says nothing more', { timeout: 120_000 }, async (t) => {
  const visit = await openLanding(t)
  const pages = {
    'makers/test-vibesales': /Two open offers[\s\S]*In an article[\s\S]*€250 plus 10% of each sale[\s\S]*Referral program[\s\S]*25% of each sale[\s\S]*they proved it to Allagio/,
    'makers/test-field-kit': /Domain not proved yet[\s\S]*They have not proved/,
    'publishers/test-journal': /1,000 to 10,000[\s\S]*A spot in an app[\s\S]*A trade, no money[\s\S]*Good to ask[\s\S]*They will say no[\s\S]*Gambling/,
    'makers/nobody': /No boat at this berth\.[\s\S]*There is no public profile at this address\./,
  }
  for (const [address, expected] of Object.entries(pages)) {
    for (const viewport of everyScreen) {
      const page = await visit('profile/', viewport)
      await page.route('**/v1/directory/**', (route) => {
        const [kind, slug] = new URL(route.request().url()).pathname.split('/').slice(-2)
        const member = fixtureMember(kind, slug)
        return route.fulfill(member ? { json: member } : { status: 404, json: { error: 'not found' } })
      })
      await page.route(`**/${address}`, async (route) => route.fulfill({ response: await route.fetch({ url: page.url() }) }))
      await page.goto(new URL(`/${address}`, page.url()).href)
      await page.locator('h1').waitFor()
      assert.match(await page.locator('main').innerText(), expected, address)
      assert.ok(await sidewaysScroll(page) <= 0, `${address} at ${viewport.width}`)
      if (viewport === phone || viewport === desktop) assert.deepEqual(await accessibilityProblems(page), [], `${address} at ${viewport.width}`)
      if (process.env.SHOTS && (viewport === phone || viewport === desktop)) await page.screenshot({ path: `${process.env.SHOTS}/${address.replace('/', '-')}-${viewport.width}.png`, fullPage: true })
      await page.context().close()
    }
  }
})
