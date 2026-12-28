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

const newsletterTerms = {
  ...terms,
  title: 'A mention in the January issue',
  obligations: [{ ...terms.obligations[0], space: { kinds: ['newsletter.issue'] }, proof: ['link', 'proof_url', 'attestation'] }, terms.obligations[1]],
}
const dispute = { id: 'dispute_1', obligation: 'place', opened_by: 'them', claim: 'not_done', notes: [{ by: 'them', at: lately, text: 'We can’t find it.' }], opened_at: lately, ends_at: '2099-01-10T00:00:00Z', answer_by: '2099-01-03T00:00:00Z', agreed_by: [], can: ['respond'], ways_out: ['pay', 'redo', 'void', 'none'] }
const reported = (yours, by) => ({ title: newsletterTerms.title, terms: newsletterTerms, confirm: [{ obligation: 'place', by, yours }], ...(yours ? {} : { role: 'acceptor', side: 'earning' }) })
const nextWeek = new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString()

const payout = (state, pays) => ({ id: 'payout_1', obligation: 'pay', state, amount: pay.amount, pays, waits_for_you: true })

export const toConfirm = deal('deal_confirm', 'active', reported(true, nextWeek))
export const reportedDeals = [toConfirm, deal('deal_reported', 'active', reported(false, nextWeek)), deal('deal_silent', 'active', reported(false, lastWeek)), deal('deal_denied', 'active', { ...reported(false, lastWeek), confirm: undefined }), deal('deal_mixed', 'active', reported(true, nextWeek)), deal('deal_accepted', 'active', { ...reported(true, lastWeek), confirm: undefined, payouts: [payout('payable', true)] }), deal('deal_sent', 'active', { ...reported(false, lastWeek), confirm: undefined, payouts: [payout('sent', false)] }), deal('deal_contested', 'disputed', { ...reported(true, lastWeek), confirm: undefined, disputes: [dispute] })]

export const waitingDeal = deal('deal_waiting', 'awaiting', { waiting_on_you: true, waiting_step: 'accept' })
export const deals = [
  waitingDeal,
  deal('deal_talking', 'proposed', { waiting_on_you: true, title: 'Freelance designer on Instagram', updated_at: lately }),
  deal('deal_agreed', 'active', { title: 'Bookkeeping blog' }),
  deal('deal_missing', 'disputed', { title: 'Small business newsletter' }),
  deal('deal_disputed', 'disputed', { title: 'A podcast', disputes: [{ ...dispute, opened_by: 'you', can: ['respond', 'withdraw'] }] }),
  deal('deal_ended', 'declined', { title: 'A video', side: 'earning', role: 'acceptor' }),
]

const progress = {
  deal_agreed: [{ id: 'place', state: 'verified', url: 'https://blog.example/post' }, { id: 'pay', state: 'pending' }],
  deal_confirm: [{ id: 'place', state: 'claimed', reported_at: lately }],
  deal_reported: [{ id: 'place', state: 'claimed', reported_at: lately }],
  deal_silent: [{ id: 'place', state: 'claimed', reported_at: lately }],
  deal_denied: [{ id: 'place', state: 'failed', method: 'attestation', reported_at: lastWeek, answered_at: lately }],
  deal_accepted: [{ id: 'place', state: 'verified', method: 'attestation', answered_by_you: true, reported_at: lastWeek, answered_at: lately }],
  deal_sent: [{ id: 'place', state: 'verified', method: 'attestation', reported_at: lastWeek, answered_at: lately }],
  deal_mixed: [{ id: 'place', state: 'claimed', reported_at: lately }, { id: 'extra', state: 'failed', method: 'attestation' }],
  deal_contested: [{ id: 'place', state: 'failed', method: 'attestation', reported_at: lastWeek, answered_at: lately }],
  deal_missing: [{ id: 'place', state: 'failed', url: 'https://blog.example/post' }, { id: 'pay', state: 'pending' }],
}

const letterOffer = { title: newsletterTerms.title, terms: newsletterTerms, role: 'offerer', side: 'earning', request: 'req_open', answer_by: nextWeek, parties: [{ id: 'orp:allagio.example/me', role: 'offerer', you: true }, { id: 'orp:allagio.example/them', role: 'acceptor', you: false }] }
const offeredTerms = { ...newsletterTerms, obligations: [{ ...newsletterTerms.obligations[0], by: 'offerer' }, { ...newsletterTerms.obligations[1], by: 'acceptor', due: 'P2D' }] }
const fromHost = (state, by, ts = lately) => ({ type: 'deal', from: 'orp:allagio.example/host', by: `orp:allagio.example/${by}`, state, ts })
const byHand = (id, state, changes, ...later) => ({ deal: { ...deal(id, state, { ...letterOffer, terms: offeredTerms, places: [{ obligation: 'place', title: 'The Self-Employed Letter', kind: 'newsletter.issue' }], ...changes }), terms_hash: 'sha256:abc' }, events: [{ ...fromHost('proposed', 'me', lastWeek), note: 'I can move the day if you need to.' }, ...later] })

export const offersByHand = [
  byHand('deal_offered', 'proposed'),
  byHand('deal_refused', 'declined', {}, fromHost('declined', 'them')),
  byHand('deal_taken_back', 'declined', {}, fromHost('declined', 'me')),
  byHand('deal_countered', 'proposed', { your_turn: true, waiting_on_you: true }, fromHost('proposed', 'them')),
  byHand('deal_said_no', 'declined', { role: 'acceptor' }, fromHost('declined', 'me')),
  byHand('deal_to_run', 'active', { obligations: [{ id: 'place', state: 'pending' }, { id: 'pay', state: 'pending' }] }, fromHost('active', 'them')),
]

export const events = [
  { type: 'offer', from: 'orp:allagio.example/me', ts: lastWeek },
  { type: 'counter', from: 'orp:allagio.example/them', ts: lately },
  { type: 'deal', from: 'orp:allagio.example/host', ts: lately, state: 'awaiting' },
]
const signed = { type: 'deal', from: 'orp:allagio.example/host', ts: lastWeek, state: 'active' }

export const dealAnswer = (id) => {
  const answer = offersByHand.find(({ deal: { id: known } }) => known === id)
  if (answer) return answer
  const found = [...deals, ...reportedDeals].find((candidate) => candidate.id === id)
  return found && { deal: { terms, ...found, terms_hash: 'sha256:abc', obligations: progress[id] }, events: reportedDeals.includes(found) ? [...events, signed] : events }
}

const euros = (amount) => ({ amount_minor: amount * 100, currency: 'EUR' })
const general = {
  steps: { match: 'auto', list: 'ask', propose: 'auto', counter: 'auto', accept: 'ask', publish: 'auto', link_change: 'ask', pay: 'ask', share: 'off', stop: 'auto' },
  max_per_deal: euros(300), max_per_month: euros(900), ask_above: euros(150), min_price: null,
}

export const permissions = {
  general,
  paused: false,
  agents: [{ id: 'agent_1', name: 'Claude', kind: 'connected', expires_at: '2099-01-14T12:00:00Z', own: null, effective: general }],
}

export const approval = { id: 'ask_1', kind: 'deal', step: 'accept', deal_id: 'deal_waiting', title: terms.title, terms, terms_hash: 'sha256:abc', reasons: ['over_threshold'], since: lately, counterparty: 'orp:allagio.example/them' }
export const heldOffer = { ...approval, id: 'ask_2', kind: 'proposal', step: 'propose', deal_id: 'deal_not_sent', title: 'An offer to a podcast', reasons: ['step_ask'] }
export const heldPlacement = { id: 'ask_4', kind: 'placement', step: 'placement_publish', title: 'Placement: CodeLens', terms: { offer_id: 'offer_1', product: 'CodeLens', surface_url: 'https://blog.example/post', copy: 'CodeLens finds bugs before you merge.', disclosure: 'Contains an affiliate link.', terms: { commission_type: 'percentage', commission_value_minor: 3000, currency: 'EUR' }, expires_at: '2027-01-08T00:00:00Z' }, terms_hash: 'sha256:ghi', reasons: ['step_ask'] }
export const heldPayout = { id: 'ask_5', kind: 'step', step: 'payout', title: 'This payout action', terms: { action: 'confirm_received', payout_id: 'payout_1', amount: 40, currency: 'USD' }, terms_hash: 'sha256:jkl', reasons: ['step_ask'], since: lately }
export const heldSpace = { id: 'ask_3', kind: 'space', step: 'list', title: 'Indie Stack Weekly', terms: { title: 'Indie Stack Weekly', kind: 'newsletter.issue', locator: 'https://indiestack.example/issues', languages: ['en'], accepts: ['sponsored'], audience: { size: '1k-10k', source: 'self_report' }, disclosure: { label: 'Partner' }, house_rules: 'No gambling.' }, terms_hash: 'sha256:def', reasons: ['step_ask'] }

const inDays = (days) => new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString()
const asks = { title: 'A short video about getting paid on time', looking_for: 'One minute on how freelancers chase late invoices.', gives: 'A free year of the app.', space_kinds: ['video.segment'], topics: ['work.freelancing'], price: { amount_minor: 25000, currency: 'EUR' } }
const request = (id, title, status, days, changes = {}) => ({ id, owner_id: 'owner_app', asks: { ...asks, title }, status, waiting: false, expires_at: inDays(days), answers: [], ...changes })

export const heldRequest = { id: 'req_waiting', kind: 'request', step: 'list', title: asks.title, terms: asks, terms_hash: 'sha256:req', reasons: ['step_ask'], since: lately }
export const requests = [
  request('req_answered', asks.title, 'listed', 27, { answers: [deal('deal_waiting', 'awaiting', { title: 'Studio tips channel' }), deal('deal_talking', 'proposed', { title: 'Freelance life channel' })] }),
  request('req_ending', 'A mention in a newsletter for designers', 'listed', 3),
  request('req_stopped', 'An article that compares invoicing apps', 'expired', -3),
]
export const waitingRequest = request('req_waiting', asks.title, 'waiting', 0, { waiting: true, expires_at: undefined })

const soon = new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString()
const card = (id, title, state, changes = {}) => ({
  obligation: id, title, text: 'An article on Freelance Contracts.', url: 'https://contracts.example/clauses', state, due_at: soon, started_at: null, ends_at: null, seen_at: null, opens: 0, ...changes,
})
const mention = (state, changes = {}) => ({ ...card('mention', 'Tidy Ledger', state, changes), text: 'Say how it reminds late clients.', url: 'https://www.tidyledger.example/start' })
const side = (gives, placements, changes = {}) => ({ party: `orp:allagio.example/${gives}`, name: gives === 'slot' ? 'Tidy Ledger' : 'Freelance Contracts', gives, paused_at: null, value: null, placements, ...changes })
const liveCards = [card('card_1', 'Five clauses I put in every contract', 'live', { started_at: lastWeek, ends_at: soon, opens: 63 }), card('card_2', 'What to do when a client goes quiet', 'planned')]
const trade = (id, state, you, partner, actions, changes = {}) => ({ id, title: 'Two articles for one mention', state, terms_hash: 'sha256:abc', label: 'Advertising', started_at: lastWeek, ended_at: null, you, partner, actions, ...changes })

export const trades = {
  trade_waiting: trade('trade_waiting', 'waiting', side('slot', [card('card_1', 'Five clauses I put in every contract', 'planned'), card('card_2', 'What to do when a client goes quiet', 'planned')]), side('mention', [mention('planned')]), [], { started_at: null }),
  trade_running: trade('trade_running', 'running', side('slot', liveCards), side('mention', [mention('live', { started_at: lastWeek, proof_url: 'https://contracts.example/paid', opens: 41 })]), ['end']),
  trade_missing: trade('trade_missing', 'missing', side('slot', liveCards), side('mention', [mention('late', { due_at: lastWeek })], { missing: 'late' }), ['pause', 'extend', 'end']),
  trade_ended: trade('trade_ended', 'ended', side('slot', liveCards.map((item) => ({ ...item, state: 'done', started_at: lastWeek, ends_at: lately }))), side('mention', [mention('done', { started_at: lastWeek, opens: 41 })]), [], { ended_at: lately }),
}

const tradeTerms = {
  title: 'Two articles for one mention',
  disclosure: { label: 'Advertising' },
  obligations: [
    { id: 'card_1', by: 'offerer', action: 'place', space: { kinds: ['app.slot'] }, destination: 'https://contracts.example/clauses', due: 'P7D', keep: 'P14D', content: { direct: true, copy: 'Five clauses I put in every contract\nAn article on Freelance Contracts.' } },
    { id: 'mention', by: 'acceptor', action: 'place', space: { kinds: ['web.article'] }, destination: 'https://www.tidyledger.example/start', due: 'P14D', keep: 'P90D' },
  ],
}

export const tradeDispute = { ...dispute, obligation: 'mention' }
export const tradeDeals = Object.keys(trades).map((id) => ({ ...deal(id, id === 'trade_waiting' ? 'awaiting' : id === 'trade_ended' ? 'completed' : 'active', { title: tradeTerms.title, side: undefined, pay: undefined }), terms: tradeTerms }))
export const tradeApproval = { ...approval, id: 'ask_6', deal_id: 'trade_waiting', title: tradeTerms.title, terms: tradeTerms, reasons: ['new_counterparty'] }
export const slots = [{ id: 'slot_1', space_id: 'space_1', name: 'Tidy Ledger', listed: true, empty: false, loaded_at: lately, showing: { deal_id: 'trade_running', title: 'Five clauses I put in every contract' }, snippet: '' }]

export const members = [
  { owner_id: 'owner_app', party: 'orp:allagio.example/app', name: 'Tidy Ledger', publisher: false, maker: true, current: true },
  { owner_id: 'owner_blog', party: 'orp:allagio.example/blog', name: '', publisher: true, maker: false, current: false },
]

const entryText = { name: 'Field Journal', summary: 'Notes on running a small shop alone.', website: 'https://journal.example', groups: ['ecommerce'], languages: ['en'], audience: '1k-10k', welcomes: ['Tools I use'], refuses: ['Gambling'] }

export const listingEntry = {
  kind: 'publisher', listed: false, text: entryText,
  shown: { kind: 'publisher', slug: '', name: entryText.name, summary: entryText.summary, url: entryText.website, verified: true, topics: entryText.groups, languages: entryText.languages, open_offers: 1, audience: entryText.audience, welcomes: entryText.welcomes, refuses: entryText.refuses, offers: [{ title: 'A mention in an article', place: 'web.article', pay: [{ per: 'deal', amount: { amount_minor: 18000, currency: 'EUR' } }] }] },
}

export const newsletter = {
  id: 'sp_letter', owner_id: 'owner_app', status: 'listed', verified: ['challenge_post'], proof_line: 'orp:allagio.example/app', title: 'The Self-Employed Letter', kind: 'newsletter.issue', url: 'https://letter.example',
  topics: ['freelancing', 'finance-invoicing'], languages: ['en'], audience: '1k-10k', welcomes: ['sponsored', 'swap'], label: 'Sponsored', house_rules: 'No gambling.',
}
export const spaces = [
  newsletter,
  { ...newsletter, id: 'sp_unproved', title: 'Working for yourself', kind: 'web.article', url: 'https://yourself.example/a-rather-long-address-for-a-blog', verified: undefined },
  { ...newsletter, id: 'sp_down', title: 'Old notes', status: 'withdrawn', withdrawn_at: '2026-12-21T09:00:00Z' },
  { id: 'sp_waiting', owner_id: 'owner_app', status: 'waiting', title: 'Studio tips', kind: 'video.description', url: 'https://tips.example' },
]

export const marketRequest = { id: 'req_open', asks: { title: 'Invoicing app for freelancers', looking_for: 'A mention in a blog article or a newsletter.', gives: 'A free year of the app.', space_kinds: ['web.article', 'newsletter.issue'], price: { amount_minor: 30000, currency: 'GBP' } }, expires_at: soon }

export const matchGroups = [
  {
    kind: 'request', id: 'req_open', owner_id: 'owner_app', title: 'Promote an invoicing app', looked_at: 41, hidden: 1,
    matches: [
      { id: 'orp:allagio.example/a/blog', level: 'close', score: 92, title: 'Blog for freelancers', for: [{ code: 'words', words: ['invoicing', 'freelancers'] }, { code: 'kind', kinds: ['web.article'] }, { code: 'proved' }], against: [], place: { party: 'orp:allagio.example/a', kind: 'web.article', audience: '1k-10k' } },
      { id: 'orp:allagio.example/b/letter', level: 'far', score: 59, title: 'Newsletter about taxes for small teams', for: [{ code: 'words', words: ['invoicing'] }], against: [{ code: 'other_kind', kinds: ['web.article'] }, { code: 'topics', words: ['dev-tools'] }, { code: 'no_audience' }], place: { party: 'orp:allagio.example/b', kind: 'newsletter.issue' } },
    ],
  },
  {
    kind: 'space', id: 'sp_letter', owner_id: 'owner_app', title: 'The Self-Employed Letter', looked_at: 26, hidden: 0,
    matches: [
      { id: 'req_theirs', level: 'near', score: 74, title: 'A time tracker looks for a newsletter', for: [{ code: 'words', words: ['freelance'] }, { code: 'price', amount: euros(250) }], against: [], request: { looking_for: 'A mention in January.', gives: 'A free year of the app.' } },
      { id: 'req_low', level: 'far', score: 59, title: 'Language app with a free plan', for: [{ code: 'words', words: ['learn'] }], against: [{ code: 'below_lowest', amount: euros(50) }], request: { looking_for: 'A post in February.' } },
    ],
  },
]

const act = (id, kind, step, title, changes = {}) => ({ id, owner_id: 'owner_app', kind, step, subject: `${kind}_1`, title, at: lately, undoable: false, ...changes })

export const acts = [
  act('act_offer', 'deal', 'propose', 'Freelance designer on Instagram', { undoable: true }),
  act('act_no', 'deal', 'decline', 'A video'),
  act('act_place', 'space', 'list', 'The Self-Employed Letter', { undone_at: lately }),
]

export const month = { spent: [euros(340), { amount_minor: 5000, currency: 'USD' }], earned: [euros(264)] }
