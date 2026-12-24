import assert from 'node:assert/strict'
import test from 'node:test'
import { exampleDeals, summarizeDeals } from './deals.ts'
import { overnightOutcome, permissionChoices, permissionSteps, startingPermissions } from './permissions.ts'

test('public deals become boats, and ended or unknown ones stay out', () => {
  assert.deepEqual(
    summarizeDeals([
      { kind: 'affiliate', state: 'proposed' },
      { kind: 'sponsored', state: 'awaiting' },
      { kind: 'swap', state: 'active' },
      { kind: 'repost', state: 'completed' },
      { kind: 'affiliate', state: 'declined' },
      { kind: 'traffic_swap', state: 'active' },
      {},
    ]),
    [
      { name: 'Referral program', stage: 'bargaining' },
      { name: 'Sponsored mention', stage: 'waiting' },
      { name: 'Mention swap', stage: 'agreed' },
      { name: 'Repost', stage: 'delivered' },
    ],
  )
  assert.equal(exampleDeals.length, 4)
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
