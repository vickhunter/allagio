import assert from 'node:assert/strict'
import test from 'node:test'
import { approvalDone, approvalProblem, approvalWaiting, moneyLines, nextStep } from './approve.mjs'

const deal = {
  escalation: { id: 'esc_abcdefghijkl', state: 'waiting', step: 'accept' },
  action: { kind: 'accept', label: 'Accept deal' },
  deal: { id: 'deal_example', state: 'awaiting', terms_hash: 'abc' },
  parties: [
    { id: 'orp:example.test/maker', role: 'offerer', name: 'Northwind', waiting: false, terms: { percent: 70 } },
    { id: 'orp:example.test/pub', role: 'acceptor', name: 'Harbor Notes', waiting: true, terms: { percent: 30 } },
  ],
  terms: {
    title: 'Notes mention',
    disclosure: { label: 'Affiliate link' },
    obligations: [{ action: 'pay', amount: { amount_minor: 2500, currency: 'USD' } }],
  },
  csrf: 'csrf-secret',
  approve_url: '/owner/approve/esc_abcdefghijkl/approve',
  deny_url: '/owner/approve/esc_abcdefghijkl/deny',
}

const listing = {
  escalation: { id: 'esc_listingexample', state: 'waiting', step: 'list' },
  action: { kind: 'list', label: 'List offer' },
  deal: null,
  listing: { id: 'ofr_notes', kind: 'offer', state: 'waiting' },
  parties: [{ id: 'orp:example.test/maker', role: 'offerer', name: 'Northwind', waiting: true, terms: null }],
  terms: { title: 'Notes mention' },
  csrf: 'csrf-secret',
  approve_url: '/owner/approve/esc_listingexample/approve',
  deny_url: '/owner/approve/esc_listingexample/deny',
}

test('waiting deal names who, what, terms, and test-mode money', () => {
  const html = approvalWaiting(deal)
  assert.match(html, /Accept deal/)
  assert.match(html, /Northwind/)
  assert.match(html, /Harbor Notes/)
  assert.match(html, /waiting for you/)
  assert.match(html, /Deal deal_example is awaiting/)
  assert.match(html, /Notes mention/)
  assert.match(html, /Affiliate link/)
  assert.match(html, /data-money>25\.00 USD/)
  assert.match(html, /Test mode\. No money moves\./)
  assert.match(html, /data-primary-action data-approve/)
  assert.match(html, /class="secondary" data-deny/)
  assert.equal(html.includes('--fail'), false)
  assert.equal(html.includes('csrf-secret'), false)
  assert.equal((html.match(/data-primary-action/g) || []).length, 1)
})

test('deny and approve describe what happens next', () => {
  assert.match(approvalDone(deal, 'approved'), /data-state="approved"/)
  assert.match(approvalDone(deal, 'approved'), /The deal continues/)
  assert.match(approvalDone(deal, 'denied'), /data-state="denied"/)
  assert.match(approvalDone(deal, 'denied'), /The deal is declined/)
  assert.match(nextStep({ action: { kind: 'revoke' }, deal: { id: 'd' } }, 'denied'), /does not happen/)
  assert.equal(approvalDone(deal, 'denied').includes('data-approve'), false)
})

test('listing escalation names the listing and stays in test mode', () => {
  const html = approvalWaiting(listing)
  assert.match(html, /List offer/)
  assert.match(html, /Offer listing ofr_notes/)
  assert.match(html, /Northwind/)
  assert.match(html, /No payment is attached/)
  assert.match(html, /Test mode/)
  assert.match(nextStep(listing, 'denied'), /stays unlisted/)
})

test('401 links back to this approval', () => {
  const html = approvalProblem(401, '/owner/approve/esc_abcdefghijkl')
  assert.match(html, /data-state="sign-in"/)
  assert.match(html, /href="\/auth\/login\?return_to=%2Fowner%2Fapprove%2Fesc_abcdefghijkl"/)
  assert.match(html, />Sign in</)
})

test('403, 404, and 409 point at the next step', () => {
  const forbidden = approvalProblem(403, '/owner/approve/esc_abcdefghijkl')
  assert.match(forbidden, /different owner/)
  assert.match(forbidden, /href="\/owner\/deals"/)
  const missing = approvalProblem(404, '/owner/approve/esc_abcdefghijkl')
  assert.match(missing, /unknown or already decided/)
  assert.match(missing, /fresh link/)
  const expired = approvalProblem(409, '/owner/approve/esc_abcdefghijkl')
  assert.match(expired, /expired/)
  assert.match(expired, /fresh link/)
  assert.match(expired, /Open your deals/)
})

test('money reads amount_minor once', () => {
  assert.deepEqual(moneyLines(deal.terms, deal.parties), ['25.00 USD'])
  assert.deepEqual(moneyLines(null, []), [])
})
