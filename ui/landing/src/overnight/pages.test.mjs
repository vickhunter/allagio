import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import * as agents from '../agents/copy.ts'
import * as makers from '../makers/copy.ts'
import * as protocol from '../protocol/copy.ts'
import * as publishers from '../publishers/copy.ts'
import * as setup from '../publishers/setup/copy.ts'

const pages = { makers, publishers, 'publishers/setup': setup, agents, protocol }

test('the public pages fit every screen', { timeout: 180_000 }, async (t) => {
  const visit = await openLanding(t)
  for (const [name, { hero }] of Object.entries(pages)) {
    for (const viewport of everyScreen) {
      const page = await visit(`${name}/`, viewport)
      const at = `${name} at ${viewport.width}`
      assert.equal(await page.getByRole('heading', { level: 1 }).textContent(), hero.title, at)
      assert.ok(await sidewaysScroll(page) <= 0, `scrolls sideways: ${at}`)
      if (viewport === phone || viewport === desktop) assert.deepEqual(await accessibilityProblems(page), [], at)
      await page.close()
    }
  }
})

test('the menu opens the page about the protocol', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('makers/?source=grok', desktop)
  const link = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Protocol' })
  assert.equal(await link.getAttribute('href'), '/protocol/?source=grok')
})

test('a maker compares the three ways to make a deal', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('makers/', phone)
  for (const { name, summary } of makers.ways) {
    await page.getByRole('radio', { name }).check()
    assert.equal(await page.getByText(summary, { exact: true }).count(), 1, name)
  }
})

test('a post with no fitting offer says so', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('publishers/', phone)
  for (const { title, offers } of publishers.matching.posts) {
    await page.getByRole('radio', { name: title }).check()
    assert.equal(await page.getByRole('heading', { name: 'Nothing fits this one.' }).count(), offers.length ? 0 : 1, title)
    for (const { name } of offers) assert.equal(await page.getByRole('heading', { name, exact: true }).count(), 1, name)
  }
})
