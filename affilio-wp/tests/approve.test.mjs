import assert from 'node:assert/strict'
import test from 'node:test'
import { approvalDone, approvalProblem, approvalSentence, approvalWaiting, moneyLines, nextStep } from '../admin/build/approve.mjs'

const deal = {
  escalation: { id: 'esc_abcdefghijkl', state: 'waiting', step: 'accept' },
  action: { kind: 'accept', label: 'Accept deal' },
  deal: { id: 'deal_example', state: 'awaiting', terms_hash: 'abc' },
  parties: [
    { id: 'orp:example.test/maker', role: 'offerer', name: 'Northwind', waiting: false, terms: { percent: 70 } },
    { id: 'orp:example.test/pub', role: 'acceptor', name: 'Harbor Notes', waiting: true, terms: { percent: 30 } },
  ],
  terms: {
    title: 'Ask mode notes',
    kind: 'partnership',
    disclosure: { label: 'Affiliate link' },
    obligations: [{ action: 'share' }, { action: 'pay', amount: { amount_minor: 2500, currency: 'USD' } }],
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
  terms: { title: 'Ask mode notes', kind: 'partnership', obligations: [{ action: 'share' }] },
  csrf: 'csrf-secret',
  approve_url: '/owner/approve/esc_listingexample/approve',
  deny_url: '/owner/approve/esc_listingexample/deny',
}

test('waiting deal names who, what, terms, and test-mode money', () => {
  const html = approvalWaiting(deal)
  assert.equal(approvalSentence(deal), "Harbor Notes wants to accept Northwind's deal")
  assert.match(html, /class="eyebrow">Accept deal/)
  assert.match(html, /Harbor Notes wants to accept Northwind&#39;s deal/)
  assert.match(html, /Northwind \(maker\) keeps 70%/)
  assert.match(html, /Harbor Notes \(you\) gets 30%/)
  assert.match(html, /Waiting for your OK/)
  assert.match(html, /<code>deal_example<\/code>/)
  assert.match(html, /The disclosure says “Affiliate link.”/)
  assert.equal(html.includes('Ask mode notes'), false)
  assert.equal(html.includes('>share<'), false)
  assert.match(html, /data-money>25\.00 USD/)
  assert.equal((html.match(/Test mode/g) || []).length, 1)
  assert.equal(html.includes('pill test'), false)
  assert.match(html, /data-primary-action data-approve/)
  assert.match(html, /class="secondary" data-deny/)
  assert.match(html, /class="keys"/)
  assert.equal(html.includes('--fail'), false)
  assert.equal(html.includes('csrf-secret'), false)
  assert.equal((html.match(/data-primary-action/g) || []).length, 1)
})

test('deny and approve describe what happens next', () => {
  const approved = approvalDone(deal, 'approved')
  assert.match(approved, /data-state="approved"/)
  assert.match(approved, /<h1>You approved this\./)
  assert.match(approved, /The deal continues/)
  assert.equal((approved.match(/Test mode/g) || []).length, 1)
  const denied = approvalDone(deal, 'denied')
  assert.match(denied, /data-state="denied"/)
  assert.match(denied, /<h1>You denied this\./)
  assert.match(denied, /The deal is declined/)
  assert.equal(denied.includes('data-approve'), false)
  assert.match(nextStep({ action: { kind: 'revoke' }, deal: { id: 'd' } }, 'denied'), /does not happen/)
})

test('listing escalation names the listing and stays in test mode', () => {
  const html = approvalWaiting(listing)
  assert.match(html, /class="eyebrow">List offer/)
  assert.match(html, /Northwind wants to list this offer/)
  assert.match(html, /Northwind \(you\) is the maker/)
  assert.match(html, /<code>ofr_notes<\/code>/)
  assert.match(html, /Standard terms, nothing extra\./)
  assert.equal(html.includes('Ask mode notes'), false)
  assert.match(html, /No payment is attached/)
  assert.equal((html.match(/Test mode/g) || []).length, 1)
  assert.match(nextStep(listing, 'denied'), /stays unlisted/)
})

test('401 links back to this approval', () => {
  const html = approvalProblem(401, '/owner/approve/esc_abcdefghijkl')
  assert.match(html, /data-state="sign-in"/)
  assert.match(html, /href="\/auth\/login\?return_to=%2Fowner%2Fapprove%2Fesc_abcdefghijkl"/)
  assert.match(html, />Sign in</)
  assert.equal((html.match(/Test mode/g) || []).length, 1)
  assert.match(html, /class="actions"/)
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
