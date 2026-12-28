import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { counts, plainPages } from './copy.ts'

const listed = { places: 0, requests: 2, owner_offers: 1, programs: 511 }

test('the plain pages fit every screen and show what is listed', { timeout: 180_000 }, async (t) => {
  const visit = await openLanding(t, { '**/v1/stats': listed })
  for (const { name, title } of plainPages) {
    for (const viewport of everyScreen) {
      const page = await visit(`${name}/`, viewport)
      const at = `${name} at ${viewport.width}`
      assert.equal(await page.getByRole('heading', { level: 1 }).textContent(), title, at)
      for (const { key, name: label } of counts) assert.equal(await page.getByText(label).locator('+ dd').textContent(), String(listed[key]), at)
      assert.ok(await sidewaysScroll(page) <= 0, `scrolls sideways: ${at}`)
      if (viewport === phone || viewport === desktop) assert.deepEqual(await accessibilityProblems(page), [], at)
      await page.close()
    }
  }
})
