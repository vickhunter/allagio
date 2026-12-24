const terms = {
  title: 'A mention in the article of 8 January',
  disclosure: { label: 'Sponsored' },
  obligations: [
    { id: 'place', by: 'acceptor', action: 'place', space: { kinds: ['web.article'] }, destination: 'https://www.tidyledger.example/start', due: '2027-01-08T00:00:00Z', keep: 'P90D', content: { link: true, brief: 'Three sentences near the top.' }, proof: ['link'] },
    { id: 'pay', by: 'offerer', action: 'pay', per: 'deal', amount: { amount_minor: 26000, currency: 'EUR' }, after: 'place', due: '2027-01-10T00:00:00Z' },
  ],
}

const pay = { per: 'deal', amount: { amount_minor: 26000, currency: 'EUR' } }
const lately = new Date(Date.now() - 3 * 60 * 60 * 1000).toISOString()
const lastWeek = new Date(Date.now() - 7 * 24 * 60 * 60 * 1000).toISOString()

const deal = (id, state, changes = {}) => ({
  id, state, role: 'offerer', side: 'customers', pay, title: terms.title, counterparty: 'orp:allagio.example/them', waiting_on_you: false, updated_at: lastWeek, ...changes,
})

export const waitingDeal = deal('deal_waiting', 'awaiting', { waiting_on_you: true, waiting_step: 'accept' })
export const deals = [
  waitingDeal,
  deal('deal_talking', 'proposed', { waiting_on_you: true, title: 'Freelance designer on Instagram', updated_at: lately }),
  deal('deal_agreed', 'active', { title: 'Bookkeeping blog' }),
  deal('deal_missing', 'disputed', { title: 'Small business newsletter' }),
  deal('deal_disputed', 'disputed', { title: 'A podcast' }),
  deal('deal_ended', 'declined', { title: 'A video', side: 'earning', role: 'acceptor' }),
]

const progress = {
  deal_agreed: [{ id: 'place', state: 'verified', url: 'https://blog.example/post' }, { id: 'pay', state: 'pending' }],
  deal_missing: [{ id: 'place', state: 'failed', url: 'https://blog.example/post' }, { id: 'pay', state: 'pending' }],
}

export const events = [
  { type: 'offer', from: 'orp:allagio.example/me', ts: lastWeek },
  { type: 'counter', from: 'orp:allagio.example/them', ts: lately },
  { type: 'deal', from: 'orp:allagio.example/host', ts: lately, state: 'awaiting' },
]

export const dealAnswer = (id) => {
  const found = deals.find((candidate) => candidate.id === id)
  return found && { deal: { ...found, terms, terms_hash: 'sha256:abc', obligations: progress[id] }, events }
}

const euros = (amount) => ({ amount_minor: amount * 100, currency: 'EUR' })
const general = {
  steps: { match: 'auto', list: 'ask', propose: 'auto', counter: 'auto', accept: 'ask', publish: 'auto', link_change: 'ask', pay: 'ask', share: 'off', stop: 'auto' },
  max_per_deal: euros(300), max_per_month: euros(900), ask_above: euros(150), min_price: null,
}

export const permissions = {
  general,
  paused: false,
  agents: [{ id: 'agent_1', name: 'Claude', kind: 'oauth', own: null, effective: general }],
}

export const approval = { id: 'ask_1', kind: 'deal', step: 'accept', deal_id: 'deal_waiting', title: terms.title, terms, terms_hash: 'sha256:abc', reasons: ['over_threshold'], since: lately, counterparty: 'orp:allagio.example/them' }
export const heldOffer = { ...approval, id: 'ask_2', kind: 'proposal', step: 'propose', deal_id: 'deal_not_sent', title: 'An offer to a podcast', reasons: ['step_ask'] }
export const heldSpace = { id: 'ask_3', kind: 'space', step: 'list', title: 'Indie Stack Weekly', terms: { title: 'Indie Stack Weekly', kind: 'newsletter.issue', locator: 'https://indiestack.example/issues' }, terms_hash: 'sha256:def', reasons: ['step_ask'] }
