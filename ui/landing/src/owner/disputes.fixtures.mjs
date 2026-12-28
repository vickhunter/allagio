const days = (count) => new Date(Date.now() + count * 24 * 60 * 60 * 1000).toISOString()
const amount = { amount_minor: 26000, currency: 'EUR' }

const terms = {
  title: 'A mention in the article of 8 January',
  disclosure: { label: 'Sponsored' },
  obligations: [
    { id: 'place', by: 'acceptor', action: 'place', space: { kinds: ['web.article'] }, destination: 'https://www.tidyledger.example/start', keep: 'P90D', content: { copy: 'Tidy Ledger sorts your receipts while you sleep.' }, proof: ['link'] },
    { id: 'pay', by: 'offerer', action: 'pay', per: 'deal', amount, after: 'place' },
  ],
}

const sponsor = { role: 'offerer', side: 'customers' }
const publisher = { role: 'acceptor', side: 'earning' }

export function disputedDeal(id, side, progress, dispute, changes = {}) {
  return {
    deal: {
      id, state: dispute && !dispute.ended_at ? 'disputed' : 'active', ...side, title: terms.title, counterparty: 'orp:allagio.example/them', waiting_on_you: false, updated_at: days(-1),
      pay: { per: 'deal', amount }, terms, terms_hash: 'sha256:abc', obligations: [{ id: 'place', ...progress }, { id: 'pay', state: 'pending' }], disputes: dispute ? [dispute] : [], claims: dispute ? {} : { place: ['content_mismatch', 'not_done', 'other', 'removed_early'] }, ...changes,
    },
    events: [{ type: 'deal', from: 'orp:allagio.example/host', ts: days(-20), state: 'active' }],
  }
}

const words = { by: 'them', at: days(-1), text: 'The link goes to our old page, not to the one we agreed on.', evidence: [{ url: 'https://shots.example/1.png' }] }
const open = (changes) => ({ id: 'dispute_1', obligation: 'place', opened_by: 'them', claim: 'content_mismatch', notes: [words], opened_at: days(-1), answer_by: days(6), ends_at: days(13), agreed_by: [], can: ['respond'], ways_out: ['pay', 'redo', 'void', 'none'], ...changes })
const ended = (outcome, changes) => open({ answered_at: days(-0.5), ended_at: days(-0.1), ends_at: days(-0.1), outcome, can: [], ...changes })
const repair = { opened_by: 'allagio', claim: 'removed_early', notes: [], answer_by: undefined, repair_by: days(6) }
const review = { asked_by: 'you', reason: 'It is behind a cookie banner.', asked_at: days(-0.05), answer_by: days(7) }

const live = { state: 'verified', verified_at: days(-18), keep_until: days(75) }
const gone = { ...live, state: 'failed', gone_since: days(-2) }
const claimed = { state: 'claimed', reported_at: days(-9) }
const failed = { state: 'failed' }

export const disputeAnswers = {
  asked: disputedDeal('asked', publisher, claimed, open({ way_out: 'redo', agreed_by: ['them'] })),
  sent: disputedDeal('sent', publisher, claimed, open({ opened_by: 'you', notes: [], way_out: 'pay', agreed_by: ['you'], can: ['withdraw'] })),
  talking: disputedDeal('talking', sponsor, live, open({ opened_by: 'you', answered_at: days(0), can: ['respond', 'withdraw'] })),
  yours: disputedDeal('yours', publisher, claimed, open({ answered_at: days(0), way_out: 'redo', agreed_by: ['you'] })),
  theirs: disputedDeal('theirs', publisher, claimed, open({ opened_by: 'you', answered_at: days(0), way_out: 'redo', agreed_by: ['them'], can: ['respond', 'withdraw'] })),
  suggested: disputedDeal('suggested', publisher, claimed, open({ suggested: 'void', way_out: 'redo', agreed_by: ['them'] })),
  gone: disputedDeal('gone', publisher, gone, open(repair)),
  gone_theirs: disputedDeal('gone_theirs', sponsor, gone, open(repair)),
  unreadable: disputedDeal('unreadable', publisher, { ...gone, unread_since: days(-1) }, open(repair)),
  back: disputedDeal('back', publisher, live, ended('checked', { ...repair, answered_at: undefined, found: true })),
  failed: disputedDeal('failed', publisher, failed, ended('checked', { ...repair, answered_at: undefined, found: false, can: ['review'] })),
  found: disputedDeal('found', sponsor, live, ended('checked', { found: true, can: ['review'] })),
  settled: disputedDeal('settled', publisher, claimed, ended('settled', { way_out: 'redo', agreed_by: ['you', 'them'] })),
  withdrawn: disputedDeal('withdrawn', publisher, claimed, ended('withdrawn')),
  unsettled: disputedDeal('unsettled', publisher, { ...claimed, unsettled: true }, ended('not_settled', { can: ['respond'] })),
  silent: disputedDeal('silent', publisher, { ...claimed, unsettled: true }, ended('not_settled', { opened_by: 'you', answered_at: undefined, answer_by: days(-7), can: ['respond'] })),
  reviewing: disputedDeal('reviewing', publisher, failed, ended('checked', { found: false, reviews: [review] })),
  corrected: disputedDeal('corrected', publisher, live, ended('checked', { found: true, reviews: [{ ...review, answered_at: days(0), corrected: true, answer: 'The mention was behind the banner.' }] })),
  stands: disputedDeal('stands', publisher, failed, ended('checked', { found: false, can: ['review'], reviews: [{ ...review, answered_at: days(0), corrected: false, answer: 'The page has no mention.' }] })),
}

const unpaid = ended('not_settled', { obligation: 'pay', claim: 'not_paid', opened_by: 'you', can: ['respond'], ways_out: ['pay', 'void', 'none'] })
disputeAnswers.unpaid = disputedDeal('unpaid', publisher, live, unpaid, { obligations: [{ id: 'place', ...live }, { id: 'pay', state: 'pending', unsettled: true }], payouts: [{ id: 'payout_1', obligation: 'pay', state: 'sent', amount, pays: false }] })

disputeAnswers.suggested_late = disputedDeal('suggested_late', publisher, { ...claimed, unsettled: true }, ended('not_settled', { suggested: 'void', can: ['respond'] }))
disputeAnswers.suggested_same = disputedDeal('suggested_same', publisher, gone, open({ ...repair, suggested: 'void', way_out: 'void', agreed_by: ['them'] }))
disputeAnswers.gone_proposed = disputedDeal('gone_proposed', sponsor, gone, open({ ...repair, way_out: 'void', agreed_by: ['you'] }))

export const quietDeals = {
  running: disputedDeal('running', sponsor, live),
  unread: disputedDeal('unread', sponsor, { ...live, unread_since: days(-1) }),
}
