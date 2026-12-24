import assert from 'node:assert/strict'
import test from 'node:test'
import { desktop, openLanding } from '../testing/landing-page.mjs'
import { summarizeDeals } from './deals.ts'
import { overnightOutcome, permissionChoices, permissionSteps, startingPermissions } from './permissions.ts'

test('public deals become boats, and ended ones stay out', () => {
  assert.deepEqual(
    summarizeDeals([
      { kind: 'affiliate', state: 'proposed' },
      { kind: 'sponsored', state: 'awaiting' },
      { kind: 'swap', state: 'active' },
      { kind: 'repost', state: 'completed' },
      { kind: 'affiliate', state: 'declined' },
      { kind: 'traffic_swap', state: 'active' },
      { state: 'pending' },
      {},
    ]),
    [
      { name: 'Referral program', stage: 'bargaining' },
      { name: 'Sponsored mention', stage: 'waiting' },
      { name: 'Mention swap', stage: 'agreed' },
      { name: 'Repost', stage: 'delivered' },
      { name: 'Traffic swap', stage: 'agreed' },
      { name: 'Deal', stage: 'waiting' },
    ],
  )
})

test('a new agent negotiates alone and asks before the final yes', () => {
  assert.deepEqual(startingPermissions, { search: 'agent', negotiate: 'agent', accept: 'ask', report: 'agent' })
})

test('no deal is made overnight unless every step up to the final yes is left to the agent', () => {
  for (const { id } of permissionSteps.filter(({ id }) => id !== 'report')) {
    for (const choice of permissionChoices.filter(({ id }) => id !== 'agent')) {
      const outcome = overnightOutcome({ search: 'agent', negotiate: 'agent', accept: 'agent', report: 'agent', [id]: choice.id })
      assert.notEqual(outcome.title, 'Deal made.', `${id} ${choice.id}`)
    }
  }
  assert.equal(overnightOutcome({ ...startingPermissions, accept: 'agent' }).title, 'Deal made.')
})

test('the header keeps the campaign tag for sign-ups', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('?source=grok', desktop)
  const dashboard = await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Dashboard' }).getAttribute('href')
  assert.equal(new URL(dashboard, 'https://allagio.dev').searchParams.get('return_to'), '/owner/deals?source=grok')
})
