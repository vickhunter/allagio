import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { answerOf, answerProblem, emptyAnswer, offerLine } from './answers.ts'
import { isSettled, whatIsDue } from './confirmed.ts'
import { answerAsks, askedDeals, confirmAsks, dayHeadline, openAsks, splitDay, tradeAsks } from './day.ts'
import { acts, approval, dealAnswer, deals, events, heldOffer, heldPayout, heldPlacement, heldRequest, heldSpace, listingEntry, marketRequest, matchGroups, members, month, newsletter, offersByHand, permissions, reportedDeals, requests, slots, spaces, toConfirm, tradeApproval, tradeDeals, tradeDispute, trades, waitingDeal, waitingRequest } from './fixtures.mjs'
import { factsLine, lookedAt, matchesHeadline, matchesNews, reasonsLine } from './matches.ts'
import { connectedNews, memberName } from './members.ts'
import { meterOf, monthName } from './month.ts'
import { offerMoment, workToReport } from './offerMoments.ts'
import { changedSteps, toMoney, toPermissions } from './permissions.ts'
import { offersTitle, requestsHeadline, requestsNews, requestStatus, stopsSoon } from './requests.ts'
import { sidesOf, sidesOfUnsent } from './sides.ts'
import { aboutLine, formProblem, listHeadline, readyToSend, spacePage, spaceState, textOf, topicSlug } from './spaces.ts'
import { actionWords, placementNews, ratioHeadline, tradeNews } from './trades.ts'
import { askHeadline, eventLine, money, price, progressNews, promise, speaker } from './wording.ts'

const agents = { grants: [{ client_name: 'Claude' }] }

async function signIn(t, answers = {}) {
  const visit = await openLanding(t)
  const known = { deals: { deals }, agents, approvals: { approvals: [approval] }, permissions, trades: { trades: [] }, requests: { requests: [] }, slots: { slots }, spaces: { spaces: [] }, matches: { groups: [] }, acts: { acts: [] }, month: { spent: [], earned: [] }, session: { members: members.slice(0, 1) }, ...answers }
  return async (path, viewport = desktop) => {
    const sent = []
    const page = await visit('live/', viewport)
    await page.route(/\/owner\/api\//, (route) => {
      const request = route.request()
      const name = new URL(request.url()).pathname.replace(/^\/owner\/api\//, '')
      if (request.method() !== 'GET') {
        sent.push([request.method(), name + new URL(request.url()).search, request.postData()])
        return route.fulfill({ json: known[name.split('/').slice(0, 2).join('/')] ?? {} })
      }
      const answer = known[name] ?? dealAnswer(name.replace('deals/', ''))
      return answer ? route.fulfill({ json: answer }) : route.fulfill({ status: 404, json: { reason: 'not_found' } })
    })
    await page.route('**/v1/requests/*', (route) => (route.request().url().endsWith(marketRequest.id) ? route.fulfill({ json: { request: marketRequest } }) : route.fulfill({ status: 404, json: {} })))
    await page.goto(new URL(path, page.url()).href, { waitUntil: 'networkidle' })
    return { page, sent, text: () => page.locator('main').innerText() }
  }
}

test('a publisher is warned before a yes that only the other side can confirm', async (t) => {
  const open = await signIn(t, { approvals: { approvals: [{ ...approval, warning: 'Only the other side can confirm it.' }] } })
  for (const size of [desktop, phone]) {
    const { page, text } = await open('/owner/deals/deal_waiting', size)
    assert.match(await text(), /Only the other side can confirm it\./)
    assert.equal(await sidewaysScroll(page), 0)
  }
})

test('terms read as plain promises', () => {
  assert.equal(
    promise({ id: 'a', by: 'acceptor', action: 'place', space: { kinds: ['newsletter.issue'] }, destination: 'https://www.app.example/x', due: 'P7D', keep: 'P1M' }),
    'Publish a mention in a newsletter issue with a link to app.example within 7 days, and keep it there for 1 month',
  )
  assert.equal(promise({ id: 'b', by: 'offerer', action: 'pay', per: 'conversion', rate_bps: 3000, cap: { amount_minor: 50050, currency: 'EUR' } }), 'Pay 30% of each sale, €500.50 at most, straight to the other side')
  assert.equal(promise({ id: 'c', by: 'offerer', action: 'org.example.sing' }), 'Do “org.example.sing”')
})

test('money keeps the decimals of its currency', () => {
  assert.equal(money({ amount_minor: 1500, currency: 'JPY' }), '¥1,500')
  assert.equal(price({ per: 'click', amount: { amount_minor: 50, currency: 'EUR' } }), '€0.50 for each click')
  assert.equal(price({ per: 'placement', amount: { amount_minor: 5000, currency: 'EUR' } }), '€50 for each mention')
  assert.equal(price({ per: 'conversion', rate_bps: 1000, amount: { amount_minor: 2000, currency: 'EUR' } }), '€20 and 10% of each sale')
  assert.throws(() => toMoney('1,000', 'EUR'))
  assert.deepEqual(toMoney(' 12.5 ', 'EUR'), { amount_minor: 1250, currency: 'EUR' })
  assert.equal(toMoney('', 'EUR'), null)
})

test('a deal knows which side is yours by role or by party', () => {
  const seats = sidesOf({ role: 'acceptor', parties: [{ id: 'orp:x/me', you: true }, { id: 'orp:x/them', you: false }] })
  assert.equal(seats.isYours('orp:x/me'), true)
  assert.equal(seats.isYours('orp:x/them'), false)
  assert.deepEqual(seats.others, ['orp:x/them'])
  assert.equal(sidesOfUnsent({ counterparty: 'orp:x/them' }).isYours('orp:x/me'), true)
})

test('an answer to a deal names the price only when it is fixed', () => {
  const amount = { amount_minor: 23000, currency: 'EUR' }
  assert.equal(askHeadline('accept', 'earning', { per: 'deal', amount }), 'They’ll pay you €230.')
  assert.equal(askHeadline('accept', 'customers', { per: 'click', amount }), 'A deal is ready for your yes.')
  assert.equal(askHeadline('propose'), 'Your agent wants to send this offer.')
})

test('history says who did what', () => {
  const deal = { parties: [{ id: 'orp:x/me', you: true }, { id: 'orp:x/them', you: false }] }
  assert.equal(speaker({ from: 'orp:x/host' }, deal), 'Allagio')
  assert.equal(speaker({ from: 'orp:x/them' }, deal), 'They')
  assert.equal(speaker({ from: 'orp:x/me' }, deal), 'You')
  assert.equal(eventLine({ type: 'receipt', result: 'failed' }), 'Checked the work and did not find it.')
  assert.equal(eventLine({ type: 'receipt', result: 'partial' }), 'Could not open the page. That counts against nobody.')
  assert.equal(eventLine({ type: 'dispute', action: 'resolve' }), 'Closed the dispute.')
})

test('the day puts each deal in one place', () => {
  const { recent, underWay } = splitDay(deals, askedDeals(deals, [approval], [], Date.now()), Date.now())
  assert.deepEqual(recent.map(({ id }) => id), ['deal_talking'])
  assert.deepEqual(underWay.map(({ id }) => id), ['deal_agreed', 'deal_missing', 'deal_disputed'])
  assert.deepEqual(openAsks(deals, [approval, heldOffer]).map(({ href }) => href), ['/owner/deals/deal_waiting', '/owner/deals?ask=ask_2'])
  assert.equal(dayHeadline('Friday', 2), 'Friday. 2 things need you.')
})

test('a trade whose other side is missing needs its owner, and only then', () => {
  const all = Object.values(trades)
  assert.deepEqual(tradeAsks(all).map(({ href, headline }) => [href, headline]), [['/owner/deals/trade_missing', 'You kept your side. They haven’t yet.']])
  const pausedByThem = { ...trades.trade_missing, state: 'paused', you: { ...trades.trade_missing.you, missing: 'late' } }
  assert.equal(tradeAsks([pausedByThem])[0].headline, 'They paused their side.')
  assert.deepEqual(askedDeals(deals, [approval], all, Date.now()), ['deal_waiting', 'trade_missing'])
})

test('only the sponsor is asked, and the publisher hears when nobody answered', () => {
  const asks = confirmAsks(reportedDeals, Date.now())
  assert.deepEqual(asks.map(({ href, headline }) => [href, headline]), [['/owner/deals/deal_confirm', 'Did they do it?'], ['/owner/deals/deal_silent', 'They didn’t confirm your work.'], ['/owner/deals/deal_mixed', 'Did they do it?']])
  assert.deepEqual(askedDeals(reportedDeals, [], [], Date.now()), ['deal_confirm', 'deal_silent', 'deal_mixed', 'deal_contested'])
})

test('a confirmed promise never reads as checked by Allagio', () => {
  const attested = { state: 'verified', method: 'attestation' }
  assert.equal(progressNews(attested, true), 'They confirmed it')
  assert.equal(progressNews(attested, false), 'Confirmed, without a check by Allagio')
  assert.equal(progressNews({ state: 'verified' }, true), 'Checked and found')
  assert.equal(progressNews({ state: 'claimed', unsettled: true }, true), 'Not settled')
  assert.equal(progressNews({ state: 'verified', gone_since: '2027-01-03T12:00:00Z' }, true), 'Found before, but not at the last look')
  const confirm = { obligation: 'place', by: '2027-01-03T12:00:00Z', yours: false }
  assert.match(progressNews({ state: 'claimed' }, true, confirm, Date.parse('2027-01-01')), /^Reported\. They can confirm it until Sunday,? 3 January$/)
  assert.equal(progressNews({ state: 'claimed' }, true, confirm, Date.parse('2027-01-04')), 'Reported. They didn’t confirm it')
  assert.equal(eventLine({ type: 'receipt', result: 'verified', method: 'attestation' }), 'Confirmed that the work was done.')
})

test('a trade says who gives what, and where each side stands', () => {
  assert.equal(ratioHeadline(trades.trade_waiting, false), 'Two for one, and no money.')
  assert.equal(ratioHeadline(trades.trade_waiting, true), 'Two for one.')
  assert.equal(tradeNews(trades.trade_ended).headline, 'You both did it.')
  assert.equal(tradeNews({ ...trades.trade_running, state: 'ended' }).headline, 'This trade is over.')
  assert.equal(tradeNews({ ...trades.trade_running, state: 'missing', you: { ...trades.trade_running.you, missing: 'emptied' } }).headline, 'Your spot is empty.')
  assert.equal(tradeNews({ ...trades.trade_missing, you: { ...trades.trade_missing.you, missing: 'late' } }).headline, 'Something is missing on both sides.')
  assert.equal(placementNews({ state: 'not_settled' }), 'Not settled')
  assert.equal(placementNews({ state: 'late', due_at: '2027-01-15T00:00:00Z' }), 'Was due by 15 January')
  assert.equal(actionWords('pause', { you: { gives: 'mention' } }).name, 'Pause my side')
})

test('an agent is named only when the account has several', () => {
  assert.equal(memberName(members, 'owner_app'), 'Tidy Ledger')
  assert.equal(memberName(members, 'owner_blog'), 'allagio.example/blog')
  assert.equal(memberName(members.slice(0, 1), 'owner_app'), '')
  assert.equal(connectedNews(['Claude', 'Cursor', 'Claude']), '2 agents are connected')
  assert.equal(connectedNews(['Claude', 'Claude']), 'Claude is connected')
})

test('two agents that wait on the same deal keep their own links', () => {
  const asks = ['owner_app', 'owner_blog'].map((owner_id) => ({ ...approval, owner_id }))
  assert.deepEqual(openAsks(deals, asks).map(({ href }) => href), ['/owner/deals/deal_waiting?owner=owner_app', '/owner/deals/deal_waiting?owner=owner_blog'])
})

test('a permission row shows the strictest of its steps and changes them all', () => {
  const steps = { match: 'auto', propose: 'auto', counter: 'ask', accept: 'off', publish: 'auto' }
  const before = toPermissions({ steps })
  assert.deepEqual(before, { search: 'agent', negotiate: 'ask', accept: 'off', report: 'agent' })
  assert.deepEqual(changedSteps(before, { ...before, negotiate: 'agent' }), { propose: 'auto', counter: 'auto' })
})

test('the owner reads the terms and says yes to exactly those', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t)
  const { page, sent, text } = await open('/owner/deals')
  assert.match(await text(), /One thing needs you/)
  await page.getByRole('link', { name: 'Read it and decide' }).click()
  await page.getByRole('heading', { name: /They’ll do it for €260/ }).waitFor()
  assert.match(await text(), /Publish a mention in an article with a link to tidyledger\.example by Friday,? 8 January/)
  await page.getByRole('button', { name: 'Yes, make the deal' }).click()
  await page.getByRole('heading', { name: /You said yes/ }).waitFor()
  assert.deepEqual(sent, [['POST', 'approvals/ask_1/approve', '{"terms_hash":"sha256:abc"}']])
})

test('the sponsor says whether a newsletter mention ran', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { deals: { deals: [toConfirm] }, approvals: { approvals: [] } })
  const { page, sent, text } = await open('/owner/deals')
  assert.match(await text(), /One thing needs you/)
  await page.getByRole('link', { name: 'Read it and decide' }).click()
  await page.getByRole('button', { name: 'Yes, it’s done' }).waitFor()
  assert.match(await text(), /They reported it on .*\. Allagio can’t look inside a newsletter issue[\s\S]*What they promised[\s\S]*Publish a mention in a newsletter issue[\s\S]*Marked “Sponsored”[\s\S]*You owe €260 by Sunday,? 10 January, straight to them[\s\S]*Please answer by/)
  await page.getByRole('button', { name: 'Yes, it’s done' }).click()
  await page.waitForFunction(() => !document.querySelector('button[disabled]'))
  assert.deepEqual(sent, [['POST', 'deals/deal_confirm/confirm', '{"obligation":"place","ran":true}']])
})

test('an answer that is still open, or a dispute, comes before an earlier no', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { approvals: { approvals: [] } })
  await (await open('/owner/deals/deal_mixed')).page.getByRole('button', { name: 'Yes, it’s done' }).waitFor()
  assert.match(await (await open('/owner/deals/deal_contested')).text(), /They opened a dispute\./)
})

test('what a yes costs depends on which payment waits for it', () => {
  const euros = (amount) => ({ amount_minor: amount * 100, currency: 'EUR' })
  const mention = (id) => ({ id, by: 'acceptor', action: 'place' })
  const pay = (changes) => ({ id: 'pay', by: 'offerer', action: 'pay', per: 'deal', amount: euros(100), ...changes })
  const deal = (obligations, changes = {}) => ({ role: 'offerer', parties: [], terms: { obligations }, obligations: [{ id: 'letter', state: 'claimed' }, { id: 'post', state: 'pending' }], ...changes })
  const both = [mention('letter'), mention('post')]
  assert.deepEqual(whatIsDue(deal([mention('letter'), pay({ due: 'P7D' })]), 'letter'), { sum: '€100', by: ' within 7 days', allDone: true })
  assert.equal(whatIsDue(deal([...both, pay()]), 'letter').allDone, false)
  assert.equal(whatIsDue(deal([...both, pay({ after: 'post' })]), 'letter'), undefined)
  assert.equal(whatIsDue(deal([...both, pay({ after: 'post' }), pay({ id: 'second', after: 'letter', amount: euros(60) })]), 'letter').sum, '€60')
  assert.equal(whatIsDue(deal([mention('letter'), pay({ per: 'conversion', amount: undefined, rate_bps: 1000 })]), 'letter'), undefined)

  const paid = { obligation: 'pay', state: 'paid' }
  assert.equal(isSettled(deal([mention('letter'), pay()], { payouts: [paid] })), true)
  assert.equal(isSettled(deal([...both, pay({ per: 'placement' })], { payouts: [paid] })), false)
  assert.equal(isSettled(deal([mention('letter'), pay(), pay({ id: 'share', per: 'conversion', rate_bps: 1000 })], { payouts: [paid] })), false)
})

test('a payment by transaction says where it goes', { timeout: 60_000 }, async (t) => {
  const answer = dealAnswer('deal_accepted')
  const payout = { ...answer.deal.payouts[0], needs_transaction: true, pay_to: [{ network: 'eip155:8453', address: '0x00000000000000000000000000000000000000Ab', ref: '<tx hash>' }] }
  const open = await signIn(t, { approvals: { approvals: [] }, 'deals/deal_accepted': { ...answer, deal: { ...answer.deal, payouts: [payout] } } })
  const { page, sent, text } = await open('/owner/deals/deal_accepted', phone)
  assert.match(await text(), /In USDC on Base, to 0x0+Ab/)
  assert.equal(await sidewaysScroll(page), 0)
  await page.getByLabel('Transaction').fill('0x22')
  await page.getByRole('button', { name: 'I’ve paid' }).click()
  await page.getByRole('button', { name: 'I’ve paid' }).and(page.locator(':enabled')).waitFor()
  assert.equal(sent[0][2], '{"answer":"sent","ref":"0x22"}')
})

test('the publisher sees where a reported mention stands', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { approvals: { approvals: [] } })
  const waiting = await open('/owner/deals/deal_reported')
  assert.match(await waiting.text(), /Your part is done\. Now they confirm it\.[\s\S]*Both sides agreed to €260[\s\S]*Last day for their answer[\s\S]*€260 is due by[\s\S]*visits by different people through your tracked link/)
  assert.deepEqual(await accessibilityProblems(waiting.page), [])
  assert.match(await (await open('/owner/deals/deal_silent')).text(), /They never answered\.[\s\S]*No answer from them[\s\S]*open a dispute on deal deal_silent/)
  const denied = await open('/owner/deals/deal_denied', phone)
  assert.match(await denied.text(), /They say it didn’t happen\.[\s\S]*They say it didn’t happen[\s\S]*open a dispute/)
  assert.equal(await sidewaysScroll(denied.page), 0)
})

test('after a yes, the sponsor pays and the publisher says it arrived', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { approvals: { approvals: [] } })
  const sponsor = await open('/owner/deals/deal_accepted')
  assert.match(await sponsor.text(), /You confirmed it\. €260 is due\.[\s\S]*not as something Allagio checked[\s\S]*Pay €260 by/)
  assert.deepEqual(await accessibilityProblems(sponsor.page), [])
  await sponsor.page.getByRole('button', { name: 'I’ve paid' }).click()
  await sponsor.page.getByRole('button', { name: 'I’ve paid' }).and(sponsor.page.locator(':enabled')).waitFor()
  assert.deepEqual(sponsor.sent, [['POST', 'deals/deal_accepted/payouts/payout_1', '{"answer":"sent"}']])

  const publisher = await open('/owner/deals/deal_sent', phone)
  assert.match(await publisher.text(), /They say they’ve paid you\.[\s\S]*Has it arrived\?/)
  assert.equal(await sidewaysScroll(publisher.page), 0)
  await publisher.page.getByRole('button', { name: 'It isn’t here yet' }).click()
  await publisher.page.getByRole('button', { name: 'Yes, €260 arrived' }).and(publisher.page.locator(':enabled')).waitFor()
  assert.deepEqual(publisher.sent, [['POST', 'deals/deal_sent/payouts/payout_1', '{"answer":"not_received"}']])
})

test('the owner can also ask for a change or say no', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { approvals: { approvals: [approval, heldOffer, heldSpace] } })
  const { page, sent, text } = await open('/owner/deals/deal_waiting')
  assert.match(await text(), /above the amount where you want a say/)
  await page.getByRole('button', { name: 'Ask for a change' }).click()
  await page.getByLabel('What should your agent ask for?').fill('One sentence more')
  await page.getByRole('button', { name: 'Send it' }).click()
  await page.getByRole('heading', { name: /will ask for that change/ }).waitFor()
  assert.deepEqual(sent, [['POST', 'approvals/ask_1/change', '{"note":"One sentence more"}']])

  const held = await open('/owner/deals?ask=ask_2')
  assert.match(await held.text(), /Your agent wants to send this offer/)
  await held.page.getByRole('button', { name: 'No, thanks' }).click()
  await held.page.getByRole('heading', { name: /You said no/ }).waitFor()
  assert.equal(held.sent[0][1], 'approvals/ask_2/decline')

  const space = await open('/owner/deals?ask=ask_3')
  assert.match(await space.text(), /wants to list your newsletter[\s\S]*Indie Stack Weekly[\s\S]*1,000 to 10,000[\s\S]*Paid mentions[\s\S]*Partner[\s\S]*No gambling\.[\s\S]*indiestack\.example\/issues/)
  assert.equal(await space.page.getByRole('button', { name: 'Ask for a change' }).count(), 0)
  await space.page.getByRole('button', { name: 'Yes, list it' }).click()
  await space.page.getByRole('heading', { name: /^Done/ }).waitFor()
  assert.deepEqual(space.sent[0].slice(1), ['approvals/ask_3/approve', '{"terms_hash":"sha256:def"}'])
})

test('questions from outside a deal show what the owner agrees to', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { approvals: { approvals: [heldPlacement, heldPayout] } })
  const placement = await open('/owner/deals?ask=ask_4', phone)
  assert.match(await placement.text(), /Read this before it goes out[\s\S]*CodeLens finds bugs before you merge[\s\S]*affiliate link[\s\S]*30% of the first sale/)
  assert.equal(await placement.page.getByRole('button', { name: 'Ask for a change' }).count(), 0)
  assert.equal(await sidewaysScroll(placement.page), 0)
  assert.deepEqual(await accessibilityProblems(placement.page), [])
  await placement.page.getByRole('button', { name: 'Yes, go ahead' }).click()
  await placement.page.getByRole('heading', { name: /^Done/ }).waitFor()
  assert.deepEqual(placement.sent[0].slice(1), ['approvals/ask_4/approve', '{"terms_hash":"sha256:ghi"}'])

  const payout = await open('/owner/deals?ask=ask_5')
  assert.match(await payout.text(), /A payment waits for your yes[\s\S]*Confirm that you received this payment[\s\S]*\$40\.00/)
  await payout.page.getByRole('button', { name: 'No, thanks' }).click()
  await payout.page.getByRole('heading', { name: /Nothing was changed/ }).waitFor()
})

test('each state of a deal has its own page', { timeout: 90_000 }, async (t) => {
  const open = await signIn(t)
  const expected = {
    deal_talking: /your agent’s turn[\s\S]*Asked for a change/,
    deal_agreed: /it’s what you agreed[\s\S]*1 of 1[\s\S]*Pay €260[\s\S]*Checked and found/,
    deal_missing: /Something you agreed is missing[\s\S]*Checked and not found/,
    deal_disputed: /They have 7 days to answer/,
    deal_ended: /ended with a no/,
    deal_unknown: /no such deal/,
  }
  for (const [id, words] of Object.entries(expected)) assert.match(await (await open(`/owner/deals/${id}`)).text(), words)
})

const tradeAnswers = {
  approvals: { approvals: [tradeApproval, heldPayout] },
  trades: { trades: Object.values(trades) },
  ...Object.fromEntries(tradeDeals.map((deal) => [`deals/${deal.id}`, { deal, events }])),
  ...Object.fromEntries(Object.entries(trades).map(([id, trade]) => [`trades/${id}`, trade])),
}

test('an owner reads a trade and says yes to it', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, tradeAnswers)
  const { page, sent, text } = await open('/owner/deals/trade_waiting')
  assert.match(await text(), /Two for one, and no money\.[\s\S]*Freelance Contracts[\s\S]*Show a card in a spot in an app[\s\S]*No money moves/)
  await page.getByRole('button', { name: 'Yes, trade' }).click()
  await page.getByRole('heading', { name: /You said yes/ }).waitFor()
  assert.equal(sent[0][1], 'approvals/ask_6/approve')
})

test('an ask to end a trade is not shown as a new trade', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { ...tradeAnswers, approvals: { approvals: [{ ...tradeApproval, deal_id: 'trade_running', step: 'revoke' }] } })
  const { page, text } = await open('/owner/deals/trade_running')
  assert.match(await text(), /Your agent wants to end this deal/)
  assert.equal(await page.getByRole('button', { name: 'Yes, trade' }).count(), 0)
})

test('a disputed trade shows the dispute', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { ...tradeAnswers, 'trades/trade_running': { ...trades.trade_running, state: 'disputed', actions: [] }, 'deals/trade_running': { deal: { ...tradeDeals.find(({ id }) => id === 'trade_running'), state: 'disputed', disputes: [tradeDispute] }, events } })
  const { text } = await open('/owner/deals/trade_running')
  assert.match(await text(), /They opened a dispute\.[\s\S]*What would settle it/)
})

test('an owner decides what happens when the other side is missing', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, tradeAnswers)
  const day = await open('/owner/deals')
  assert.match(await day.text(), /3 things need you/)
  const { page, sent, text } = await open('/owner/deals/trade_missing')
  assert.match(await text(), /They haven’t yet[\s\S]*Was due by/)
  await page.getByRole('radio', { name: /Give them a week/ }).check()
  await page.getByRole('button', { name: 'Do it' }).click()
  await page.getByRole('button', { name: 'Do it' }).and(page.locator(':enabled')).waitFor()
  assert.deepEqual(sent.map(([method, name]) => [method, name]), [['POST', 'trades/trade_missing/extend']])
})

test('a finished trade shows both sides, and keeps a private value', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, tradeAnswers)
  const { page, sent, text } = await open('/owner/deals/trade_ended')
  assert.match(await text(), /You both did it\.[\s\S]*63[\s\S]*opened from your app[\s\S]*41[\s\S]*Trade again/)
  await page.getByLabel('Value in EUR').fill('80')
  await page.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('button', { name: 'Save' }).and(page.locator(':enabled')).waitFor()
  assert.deepEqual(sent, [['PUT', 'trades/trade_ended/value', '{"amount_minor":8000,"currency":"EUR"}']])
})

test('the spot in an app can be emptied at once', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t)
  const { page, sent, text } = await open('/owner/permissions')
  assert.match(await text(), /Shows “Five clauses I put in every contract”/)
  await page.getByRole('button', { name: 'Empty it now' }).click()
  await page.waitForTimeout(100)
  assert.deepEqual(sent, [['PUT', 'slots/slot_1', '{"empty":true}']])
})

test('an owner of several agents answers for the right one', { timeout: 60_000 }, async (t) => {
  const mine = { ...heldOffer, owner_id: 'owner_app' }
  const theirs = { ...heldOffer, owner_id: 'owner_blog', title: 'An offer to an app' }
  const open = await signIn(t, {
    session: { members },
    deals: { deals: deals.map((deal) => ({ ...deal, owner_id: 'owner_app' })) },
    approvals: { approvals: [mine, theirs] },
    permissions: { ...permissions, agents: members.map(({ owner_id }, index) => ({ ...permissions.agents[0], id: `agent_${index}`, owner_id })) },
  })
  const { page, sent, text } = await open('/owner/deals')
  assert.match(await text(), /For Tidy Ledger\. An offer to a podcast[\s\S]*Tidy Ledger\. /)
  await page.getByRole('link', { name: 'An offer to an app, for allagio.example/blog' }).click()
  await page.getByText('For allagio.example/blog').waitFor()
  assert.match(await text(), /An offer to an app/)
  await page.getByRole('button', { name: 'Yes, go ahead' }).click()
  await page.getByRole('heading', { name: /^Done/ }).waitFor()
  assert.deepEqual(sent.map(([, name]) => name), ['approvals/ask_2/approve?owner_id=owner_blog'])

  const rules = await open('/owner/permissions', phone)
  assert.equal(await rules.page.getByRole('radio', { name: 'Claude, Tidy Ledger' }).count(), 1)
  assert.ok(await sidewaysScroll(rules.page) <= 0)
  assert.deepEqual(await accessibilityProblems(rules.page), [])
})

test('permissions are saved step by step, amount by amount, and agents can be stopped', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { permissions })
  const { page, sent } = await open('/owner/permissions')
  await page.getByRole('radiogroup', { name: 'Say the final yes' }).getByRole('radio', { name: 'Agent decides' }).click()
  await page.getByRole('radio', { name: 'Claude' }).check()
  await page.getByLabel('Most for one deal').fill('250')
  await page.getByLabel('Most for one deal').press('Enter')
  await page.getByLabel('Most for one deal').and(page.locator(':enabled')).waitFor()
  await page.getByRole('button', { name: 'Stop my agents' }).click()
  await page.waitForTimeout(100)
  assert.deepEqual(sent.map(([, name, body]) => [name, JSON.parse(body)]), [
    ['permissions', { steps: { accept: 'auto' } }],
    ['agents/agent_1/permissions', { max_per_deal: { amount_minor: 25000, currency: 'EUR' } }],
    ['permissions/paused', { paused: true }],
  ])
})

test('an agent can be disconnected, and let back in once its access ran out', { timeout: 60_000 }, async (t) => {
  const joined = { ...permissions.agents[0], id: 'agent_2', name: 'Agent ajt_1', kind: 'joined' }
  const open = await signIn(t, { permissions: { ...permissions, agents: [joined, { ...joined, id: 'agent_3', name: 'Agent ajt_2', expires_at: '2026-12-20T12:00:00Z' }] } })
  const { page, sent, text } = await open('/owner/permissions', phone)
  await page.getByRole('radio', { name: 'Agent ajt_1' }).check()
  assert.match(await text(), /Agent ajt_1 has access until 14 January\s*The date moves on/)
  await page.getByRole('button', { name: 'Disconnect' }).click()
  assert.deepEqual(sent, [])
  assert.ok(await sidewaysScroll(page) <= 0)
  await page.getByRole('button', { name: 'Yes, disconnect it' }).click()
  await page.getByRole('radio', { name: 'Agent ajt_2 Access ended' }).check()
  assert.match(await text(), /access ended on 20 December/)
  assert.deepEqual(await accessibilityProblems(page), [])
  await page.getByRole('button', { name: 'Let it back in' }).click()
  await page.waitForTimeout(100)
  assert.deepEqual(sent.map(([method, name]) => [method, name]), [['POST', 'agents/agent_2/disconnect'], ['POST', 'agents/agent_3/reconnect']])
})

test('an amount that is not a number leaves the limit as it was', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t)
  const { page, sent } = await open('/owner/permissions')
  await page.getByLabel('Most for one deal').fill('1,000')
  await page.getByLabel('Most for one deal').press('Enter')
  await page.getByText('Type the amount as a number').waitFor()
  assert.deepEqual(sent, [])
})

test('a new account is asked to connect an agent', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { deals: { deals: [] }, permissions: { ...permissions, agents: [] }, approvals: { approvals: [] } })
  const { page } = await open('/owner/deals')
  assert.equal(await page.locator('main').getByRole('link', { name: 'Connect your agent' }).getAttribute('href'), '/start/')
})

async function fitsEverywhere(open, paths) {
  for (const path of paths) {
    const { page } = await open(path)
    await page.locator('main h1').first().waitFor()
    for (const viewport of everyScreen) {
      await page.setViewportSize(viewport)
      assert.ok(await sidewaysScroll(page) <= 0, `${path} at ${viewport.width}`)
      if (viewport === phone || viewport === desktop) assert.deepEqual(await accessibilityProblems(page), [], `${path} at ${viewport.width}`)
    }
    await page.context().close()
  }
}

test('the signed-in pages fit and are accessible', { timeout: 120_000 }, async (t) => {
  const open = await signIn(t, { ...tradeAnswers, listing: { entries: [listingEntry] }, approvals: { approvals: [approval, tradeApproval, heldRequest] }, requests: { requests: [...requests, waitingRequest] }, matches: { groups: matchGroups }, acts: { acts }, month })
  await fitsEverywhere(open, ['/owner/matches', ...Object.keys(trades).map((id) => `/owner/deals/${id}`), '/owner/deals', `/owner/deals/${waitingDeal.id}`, '/owner/deals/deal_talking', '/owner/deals/deal_agreed', '/owner/deals/deal_missing', '/owner/deals/deal_confirm', '/owner/deals/deal_silent', '/owner/deals/deal_denied', '/owner/permissions', '/owner/listing?as=publisher', '/owner/requests', '/owner/deals?ask=req_waiting'])
})

test('the pages for an owner without an agent fit and are accessible', { timeout: 120_000 }, async (t) => {
  await fitsEverywhere(await signIn(t, { spaces: { spaces } }), ['/owner/answer/req_open', '/owner/answer/req_gone', '/owner/spaces', '/owner/spaces/new', ...offersByHand.map(({ deal: { id } }) => `/owner/deals/${id}`), ...spaces.map(({ id }) => `/owner/spaces/${id}`)])
})

test('the listings say what each one needs from its owner', { timeout: 60_000 }, async (t) => {
  const { page, text } = await (await signIn(t, { spaces: { spaces } }))('/owner/spaces')
  assert.match(await text(), /One listing waits for your yes[\s\S]*Is it right\?[\s\S]*Page proved[\s\S]*Not proved yet[\s\S]*Nobody finds it now/)
  assert.equal(await page.getByRole('link', { name: 'Read it and decide' }).getAttribute('href'), '/owner/deals?ask=sp_waiting&owner=owner_app')
  assert.equal(listHeadline(spaces.slice(0, 2)).headline, 'Sponsors can find two of your places.')
  assert.equal(listHeadline(spaces.slice(2, 3)).headline, 'Sponsors can’t find you now.')
})

test('requests say how many are open, and when they stop', () => {
  const now = Date.now()
  assert.equal(requestsHeadline(requests), 'You’re looking for two things.')
  assert.equal(requestsNews(requests), 'Two requests, two offers')
  assert.equal(requestsHeadline([requests[2]]), 'You’re not looking for anything.')
  assert.equal(requestsNews([]), 'Nothing right now')
  const ended = { ...requests[0], answers: requests[0].answers.map((deal) => ({ ...deal, state: 'declined' })) }
  assert.equal(requestsNews([ended]), 'One request, no offers')
  assert.equal(offersTitle(ended), 'No open offers')
  assert.deepEqual(requests.map((request) => stopsSoon(request, now)), ['', 'It stops in three days.', ''])
  assert.match(requestStatus(requests[2]), /^Stopped on /)
  assert.equal(requestStatus(waitingRequest), 'Not shown yet')
})

test('an owner reads a request before it is listed', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { approvals: { approvals: [heldRequest] } })
  const { page, sent, text } = await open('/owner/deals?ask=req_waiting')
  assert.match(await text(), /ask around for this[\s\S]*What others will see[\s\S]*Price to discuss\s*€250[\s\S]*What stays hidden/)
  assert.equal(await page.getByText('Read everything').count(), 0)
  await page.getByRole('button', { name: 'Yes, list it' }).click()
  await page.getByRole('heading', { name: 'Done. Others can answer it now.' }).waitFor()
  assert.deepEqual(sent, [['POST', 'approvals/req_waiting/approve', '{"terms_hash":"sha256:req"}']])
})

test('an owner sees the offers for a request, shows it longer and takes it down', { timeout: 60_000 }, async (t) => {
  const answers = { requests: { requests } }
  const open = await signIn(t, answers)
  const day = await open('/owner/deals')
  assert.match(await day.page.getByRole('link', { name: /What you’re looking for/ }).innerText(), /Two requests, two offers/)
  const { page, sent, text } = await open('/owner/requests')
  assert.match(await text(), /Two offers[\s\S]*Studio tips channel[\s\S]*Waiting for you[\s\S]*Freelance life channel[\s\S]*No offers yet[\s\S]*It got no offers/)
  await page.getByRole('button', { name: 'Show it for 30 days from today' }).click()
  await page.getByText('Done. It shows for 30 days from today.').waitFor()
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute('role')), 'status')
  await page.getByRole('button', { name: 'Show it again' }).click()
  await page.getByText('Take it down').first().click()
  assert.equal(sent.length, 2)
  answers.requests.requests = []
  await page.getByRole('button', { name: 'Yes, take it down' }).click()
  await page.getByRole('heading', { name: 'You’re not looking for anything.' }).waitFor()
  assert.match(await text(), /list a request for me/)
  assert.deepEqual(sent.map(([, path]) => path), ['requests/req_ending/renew', 'requests/req_stopped/renew', 'requests/req_answered/close'])
})

test('nobody is listed before they have seen what it shows', { timeout: 60_000 }, async (t) => {
  const answers = { listing: { entries: [] } }
  const open = await signIn(t, answers)
  const { page, sent } = await open('/owner/listing?as=publisher')
  const show = page.getByRole('button', { name: 'Show this to everyone' })
  await page.getByLabel('Public name').fill('Field Journal')
  await page.getByLabel('What you publish, in one sentence').fill('Notes on running a small shop alone.')
  await page.getByLabel('Website, starting with https://').fill('https://journal.example')
  await page.getByLabel('Ecommerce').check()
  await page.getByLabel('English').check()
  await page.getByLabel('Readers a month').selectOption('1k-10k')
  assert.equal(await show.count(), 0)

  answers.listing.entries = [listingEntry]
  await page.getByRole('button', { name: 'See what it will show' }).click()
  await show.waitFor()
  assert.match(await page.getByRole('region', { name: 'What everyone sees' }).innerText(), /Domain proved[\s\S]*1,000 to 10,000 readers a month[\s\S]*journal\.example[\s\S]*say no to: Gambling[\s\S]*One open offer[\s\S]*In an article: A mention in an article, €180/)
  await page.getByLabel('Public name').fill('Journal')
  assert.ok(await show.isDisabled())
  await page.getByRole('button', { name: 'See what it will show' }).click()
  await page.waitForFunction(() => ![...document.querySelectorAll('button')].some((button) => button.disabled))

  answers.listing.entries = [{ ...listingEntry, listed: true }]
  await show.click()
  await page.getByRole('button', { name: 'Leave the list' }).click()
  await page.waitForFunction(() => ![...document.querySelectorAll('button')].some((button) => button.textContent === 'Leave the list' && button.disabled))
  assert.deepEqual(sent.map(([method, path, body]) => [method, path, body && JSON.parse(body).listed]), [
    ['PUT', 'listing/publisher', false], ['PUT', 'listing/publisher', false], ['PUT', 'listing/publisher', true], ['DELETE', 'listing/publisher', null],
  ])
})

test('a listing reads as a sentence, and its address and subjects are tidied', () => {
  assert.equal(aboutLine(newsletter), 'Newsletter in English, about freelancing and finance and invoicing')
  assert.equal(aboutLine({ kind: 'web.article', topics: ['ai-writing'] }), 'Blog about AI writing')
  assert.equal(aboutLine({ kind: 'web.article' }), 'Blog')
  assert.equal(topicSlug('Developer tools'), 'dev-tools')
  assert.equal(topicSlug(' Caffè & cucina '), 'caffe-cucina')
  assert.equal(readyToSend({ ...textOf(newsletter), url: ' letter.example ' }).url, 'https://letter.example')
  assert.equal(formProblem({ ...textOf(newsletter), url: 'http://letter.example' }).field, 'url')
  assert.equal(formProblem({ ...textOf(newsletter), url: '' }), undefined)
  assert.deepEqual(spaces.map(spaceState), ['listed', 'unproved', 'withdrawn', 'waiting'])
  assert.equal(spaceState({ ...newsletter, url: '', verified: [], proof_line: undefined }), 'listed')
})

test('an owner lists a newsletter without an agent', { timeout: 60_000 }, async (t) => {
  const answers = { spaces: { spaces: [], space: { ...newsletter } } }
  const open = await signIn(t, answers)
  const { page, sent } = await open('/owner/spaces', phone)
  const list = page.getByRole('button', { name: 'List my newsletter' })
  await page.getByRole('radio', { name: 'Newsletter' }).check()
  await page.getByLabel('Its name').fill('The Self-Employed Letter')
  await page.getByLabel('Readers a month').selectOption('1k-10k')
  await page.getByLabel('Web address').fill('letter')
  await list.click()
  await page.getByText('That isn’t a full web address').waitFor()
  assert.equal(await page.evaluate(() => document.activeElement.name), 'url')
  assert.deepEqual(await accessibilityProblems(page), [])
  await page.getByLabel('Web address').fill('')
  await page.getByRole('button', { name: 'Something else' }).click()
  await page.getByLabel('Another subject').fill('Freelancing')
  await page.getByLabel('Another subject').press('Enter')
  await page.getByRole('button', { name: 'Another', exact: true }).click()
  await page.getByLabel('Another language').selectOption('nl')
  await page.getByRole('checkbox', { name: 'Swaps without money' }).check()
  assert.match(await page.getByRole('complementary', { name: 'What sponsors see' }).innerText(), /The Self-Employed Letter\s*Newsletter in Dutch, about freelancing\s*Readers a month\s*1,000 to 10,000, by their own count\s*Open to\s*Paid mentions and swaps without money/)
  assert.deepEqual(sent, [])
  answers.spaces.spaces = [newsletter]
  await list.click()
  await page.getByRole('heading', { name: 'Sponsors can find you now.' }).waitFor()
  assert.match(page.url(), /\/owner\/spaces\/sp_letter\?owner=owner_app$/)
  assert.deepEqual(sent.map(([method, path, body]) => [method, path, JSON.parse(body)]), [['POST', 'spaces', {
    title: 'The Self-Employed Letter', kind: 'newsletter.issue', url: '', topics: ['freelancing'], languages: ['nl'], audience: '1k-10k', welcomes: ['sponsored', 'swap'], label: 'Sponsored', house_rules: '',
  }]])
})

test('a refused listing says which field to correct', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { spaces: { spaces } })
  const { page } = await open('/owner/spaces/sp_letter')
  await page.route('**/owner/api/spaces/sp_letter?*', (route) => route.fulfill({ status: 400, json: { error: 'Leave contact details out of the house rules.', field: 'house_rules' } }))
  await page.getByRole('button', { name: 'Change the listing' }).click()
  await page.getByLabel('House rules').fill('Write to me at me@letter.example')
  await page.getByRole('button', { name: 'Save the changes' }).click()
  await page.getByText('Leave contact details out').waitFor()
  assert.equal(await page.evaluate(() => document.activeElement.name), 'house_rules')
})

test('a listing changed by an agent meanwhile is shown again before it is saved', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { spaces: { spaces: [{ ...newsletter, version: 'sha256:old' }] } })
  const { page, text } = await open('/owner/spaces/sp_letter')
  const saved = []
  await page.route('**/owner/api/spaces/sp_letter?*', (route) => { saved.push(JSON.parse(route.request().postData()).version); return route.fulfill({ status: 409, json: { error: 'This listing changed since you opened it. Look at it again.', field: 'version' } }) })
  await page.getByRole('button', { name: 'Change the listing' }).click()
  await page.getByRole('button', { name: 'Save the changes' }).click()
  await page.getByText('This listing changed since you opened it').waitFor()
  assert.match(await text(), /See who’s asking/)
  assert.deepEqual(saved, ['sha256:old'])
})

test('an owner proves a page, takes a listing down and lists it again', { timeout: 60_000 }, async (t) => {
  const answers = { spaces: { spaces }, 'spaces/sp_unproved': { space: spaces[1] } }
  const open = await signIn(t, answers)
  const { page, sent, text } = await open('/owner/spaces/sp_unproved')
  assert.match(await text(), /Now show it’s yours[\s\S]*Not proved yet[\s\S]*orp:allagio\.example\/app/)
  await page.getByRole('button', { name: 'It’s there, look now' }).click()
  await page.getByText('didn’t find the line').waitFor()
  const proved = { ...spaces[1], verified: ['challenge_post'] }
  answers['spaces/sp_unproved'].space = proved
  answers.spaces.spaces = [proved]
  await page.getByRole('button', { name: 'It’s there, look now' }).click()
  await page.getByText('Page proved').waitFor()
  answers.spaces.spaces = [{ ...proved, status: 'withdrawn', withdrawn_at: '2026-12-21T09:00:00Z' }]
  await page.getByRole('button', { name: 'Take it down' }).click()
  await page.getByText(/Taken down on Monday,? 21 December/).waitFor()
  await page.getByRole('button', { name: 'List it again' }).click()
  assert.equal(await page.getByLabel('Its name').inputValue(), 'Working for yourself')
  assert.deepEqual(sent.map(([method, path]) => [method, path]), [['POST', 'spaces/sp_unproved/verify?owner_id=owner_app'], ['POST', 'spaces/sp_unproved/verify?owner_id=owner_app'], ['POST', 'spaces/sp_unproved/withdraw?owner_id=owner_app']])
})

test('an offer says where, when and for how much, and leaves out what does not apply', () => {
  const listed = { ...emptyAnswer(marketRequest, [newsletter]), day: '2027-01-15', price: '300' }
  assert.match(offerLine(listed, [newsletter]), /^One mention in The Self-Employed Letter on Friday,? 15 January, marked “Sponsored”, for £300\.$/)
  assert.deepEqual(answerOf(listed, [newsletter]), { space: 'sp_letter', price: { amount_minor: 30000, currency: 'GBP' }, publish_on: '2027-01-15', label: 'Sponsored' })
  const swap = { ...emptyAnswer(marketRequest, []), title: 'Working for yourself', url: 'yourself.example', day: '2027-01-15', paid: false, inReturn: ' A line in their newsletter ', list: true }
  assert.deepEqual(answerOf(swap, []), { place: { kind: 'web.article', title: 'Working for yourself', url: 'https://yourself.example' }, list: true, return: 'A line in their newsletter', publish_on: '2027-01-15', keep: 'P3M', label: 'Sponsored' })
  assert.equal(answerProblem(swap), undefined)
  assert.equal(answerProblem({ ...swap, paid: true, price: '0' }).field, 'price')
  assert.equal(answerProblem({ ...swap, paid: true, price: '1,000' }).field, 'price')
})

test('an owner answers a request without an agent, unless it closed meanwhile', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { spaces: { spaces } })
  const { page, sent, text } = await open('/owner/answer/req_open')
  assert.match(await text(), /Only the sponsor can confirm this one\.[\s\S]*can’t look inside your newsletter/)
  await page.getByRole('radio', { name: 'Somewhere else' }).check()
  assert.match(await text(), /Only the sponsor can confirm this one\.[\s\S]*names no link/)
  await page.getByRole('radio', { name: 'A mention in return' }).check()
  await page.getByLabel('What they show for you').fill('A line in their newsletter')
  await page.getByRole('radio', { name: 'A fixed price' }).check()
  assert.equal(await page.getByRole('checkbox', { name: 'List my blog too' }).isChecked(), false)
  await page.getByRole('radio', { name: 'The Self-Employed Letter' }).check()
  await page.getByLabel('The day it goes out').fill('2099-01-15')
  await page.getByLabel('Your price').fill('free')
  await page.getByRole('button', { name: 'Send my offer' }).click()
  await page.getByText('Type your price as a number').waitFor()
  await page.getByLabel('Your price').fill('300')
  await page.route('**/owner/api/marketplace/requests/req_open/answers', (route) => { sent.push(JSON.parse(route.request().postData())); return route.fulfill({ status: 404, json: { error: 'gone' } }) })
  await page.getByRole('button', { name: 'Send my offer' }).click()
  await page.getByRole('heading', { name: 'This request is gone.' }).waitFor()
  assert.match(await text(), /What you wanted to offer[\s\S]*One mention in The Self-Employed Letter[\s\S]*£300[\s\S]*Somebody else may want it/)
  assert.deepEqual(sent, [{ space: 'sp_letter', price: { amount_minor: 30000, currency: 'GBP' }, publish_on: '2099-01-15', label: 'Sponsored' }])
})

test('two agents can have a listing with the same id', () => {
  assert.equal(spacePage({ id: 'blog', owner_id: 'owner_blog' }), '/owner/spaces/blog?owner=owner_blog')
})

test('a publication day is the same day in every time zone', () => {
  const zone = process.env.TZ
  process.env.TZ = 'America/New_York'
  try {
    assert.match(offerLine({ ...emptyAnswer(marketRequest, [newsletter]), day: '2027-01-15' }, [newsletter]), /15 January/)
  } finally {
    if (zone === undefined) delete process.env.TZ
    else process.env.TZ = zone
  }
})

test('an offer made by hand tells its owner what happens now', () => {
  assert.deepEqual(offersByHand.map(({ deal, events: said }) => offerMoment(deal, said)), ['sent', 'refused', 'taken_back', 'your_turn', 'said_no', undefined])
  const [sent, , , countered, , toRun] = offersByHand
  assert.equal(offerMoment({ ...sent.deal, role: 'acceptor' }, sent.events), undefined)
  assert.equal(offerMoment({ ...sent.deal, state: 'declined' }, [{ type: 'deal', state: 'declined', from: 'orp:allagio.example/host' }]), undefined)
  assert.deepEqual(workToReport(toRun.deal).map(({ id }) => id), ['place'])
  assert.deepEqual(workToReport({ ...toRun.deal, confirm: [{ obligation: 'place', by: sent.deal.answer_by, yours: false }] }), [])
  assert.deepEqual(workToReport({ ...toRun.deal, obligations: [{ id: 'place', state: 'verified' }] }), [])
  const checked = (state, method, proof = ['proof_url']) => workToReport({ ...toRun.deal, obligations: [{ id: 'place', state, method }], terms: { ...toRun.deal.terms, obligations: [{ ...toRun.deal.terms.obligations[0], proof }] } }).length
  assert.deepEqual([checked('failed'), checked('failed', 'attestation'), checked('claimed'), checked('claimed', undefined, ['link'])], [1, 0, 1, 0])
  assert.deepEqual(answerAsks([countered.deal, sent.deal], []).map(({ href, headline }) => [href, headline]), [['/owner/deals/deal_countered', 'They’ll pay you €260.']])
  assert.deepEqual(answerAsks([countered.deal], [{ ...approval, deal_id: 'deal_countered' }]), [])
})

test('an owner without an agent sends, answers and finishes a deal by hand', { timeout: 90_000 }, async (t) => {
  const open = await signIn(t, { deals: { deals: [offersByHand[3].deal] }, permissions: { ...permissions, agents: [] }, approvals: { approvals: [] } })
  const inbox = await open('/owner/deals')
  await inbox.page.getByRole('link', { name: 'Read it and decide' }).click()
  await inbox.page.getByRole('button', { name: 'Yes, make the deal' }).waitFor()
  assert.match(await inbox.text(), /Read the full terms[\s\S]*Only they can confirm this one/)
  await inbox.page.getByRole('button', { name: 'Yes, make the deal' }).click()
  await inbox.page.getByRole('button', { name: 'No, thanks' }).and(inbox.page.locator(':enabled')).click()
  await inbox.page.getByRole('button', { name: 'No, thanks' }).and(inbox.page.locator(':enabled')).waitFor()
  assert.deepEqual(inbox.sent, [['POST', 'deals/deal_countered/accept', '{"terms_hash":"sha256:abc"}'], ['POST', 'deals/deal_countered/decline', '{}']])

  const offered = await open('/owner/deals/deal_offered')
  assert.match(await offered.text(), /Your offer is with the sponsor[\s\S]*The Self-Employed Letter[\s\S]*€260, paid within 2 days after it’s out/)
  await offered.page.getByRole('button', { name: 'Take my offer back' }).click()
  await offered.page.getByRole('button', { name: 'Take my offer back' }).and(offered.page.locator(':enabled')).waitFor()
  assert.deepEqual(offered.sent, [['POST', 'deals/deal_offered/decline', '{}']])

  const refused = await open('/owner/deals/deal_refused')
  assert.equal(await refused.page.getByRole('link', { name: 'Change my offer' }).getAttribute('href'), '/owner/answer/req_open')
  assert.match(await (await open('/owner/deals/deal_taken_back')).text(), /You took your offer back/)
  assert.match(await (await open('/owner/deals/deal_said_no')).text(), /You said no\.[\s\S]*Nobody owes anything[\s\S]*See who’s there/)

  const running = await open('/owner/deals/deal_to_run')
  await running.page.getByLabel('Its web address').fill('letter.example/12')
  await running.page.getByLabel('A word to them, if you like').fill('It opens the issue.')
  await running.page.getByRole('button', { name: 'Yes, it’s out' }).click()
  await running.page.getByRole('button', { name: 'Yes, it’s out' }).and(running.page.locator(':enabled')).waitFor()
  assert.deepEqual(running.sent, [['POST', 'deals/deal_to_run/done', '{"obligation":"place","url":"https://letter.example/12","note":"It opens the issue."}']])
})

test('a match says what speaks for it and against it', () => {
  const [ours, theirs] = matchGroups
  assert.equal(matchesHeadline(matchGroups), 'Four boats could reach you.')
  assert.equal(matchesHeadline([{ ...ours, matches: [] }]), 'No boat in sight yet.')
  assert.equal(matchesHeadline([]), 'Nothing to match yet.')
  assert.equal(matchesNews(matchGroups), 'Four could fit, one is very close')
  assert.equal(matchesNews([theirs]), 'Two could fit')
  assert.equal(lookedAt(matchGroups), 'Allagio compared 41 places and 26 requests from others with yours.')
  assert.equal(reasonsLine('request', ours.matches[1].against), 'You want an article. Not on its list of subjects: Developer tools. It doesn’t say how many people it reaches.')
  assert.equal(reasonsLine('space', theirs.matches[1].against), '€50 is below your lowest price. Only you see this.')
  assert.equal(reasonsLine('space', [{ code: 'something_new' }]), '')
  assert.equal(factsLine(ours.matches[0]), 'A mention in an article. It reaches 1,000 to 10,000 people.')
})

test('the owner sends an agent to a match, or hides it', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { matches: { groups: matchGroups } })
  const { page, sent, text } = await open('/owner/matches')
  assert.match(await text(), /Four boats could reach you[\s\S]*Very close[\s\S]*Blog for freelancers[\s\S]*One hidden[\s\S]*Within reach[\s\S]*Far off/)
  const blog = page.getByRole('article').filter({ hasText: 'Blog for freelancers' })
  await blog.getByRole('button', { name: 'Send my agent' }).click()
  assert.match(await blog.innerText(), /make an offer to orp:allagio\.example\/a\/blog for my request “Promote an invoicing app”\. Show me the offer before you send it/)
  const tracker = page.getByRole('article').filter({ hasText: 'A time tracker' })
  assert.equal(await tracker.getByRole('link', { name: 'See the request' }).getAttribute('href'), '/marketplace/req_theirs')
  await tracker.getByRole('button', { name: 'Send my agent' }).click()
  assert.equal(await tracker.getByRole('link', { name: 'Answer it yourself' }).getAttribute('href'), '/owner/answer/req_theirs')
  await blog.getByRole('button', { name: 'Not for me' }).click()
  await page.getByText('“Blog for freelancers” is hidden. They aren’t told.').waitFor()
  await page.getByRole('button', { name: 'Show it again' }).click()
  await page.getByText('Everything you hid here is back.').waitFor()
  assert.deepEqual(sent, [
    ['POST', 'matches/req_open/hide?owner=owner_app', '{"match":"orp:allagio.example/a/blog"}'],
    ['POST', 'matches/req_open/show?owner=owner_app', null],
  ])
})

test('an owner with nothing listed is told where to start', { timeout: 60_000 }, async (t) => {
  const { page, text } = await (await signIn(t))('/owner/matches')
  assert.match(await text(), /Nothing to match yet/)
  assert.equal(await page.getByRole('link', { name: 'List your blog or newsletter' }).getAttribute('href'), '/owner/spaces')
})

test('the month is measured against its limit', () => {
  const limit = { amount_minor: 90000, currency: 'EUR' }
  const meter = meterOf(month.spent, { max_per_month: limit })
  assert.equal(Math.round(meter.percent), 38)
  assert.deepEqual(meter.others, [month.spent[1]])
  assert.equal(meterOf([{ amount_minor: 95000, currency: 'EUR' }], { max_per_month: limit }).percent, 100)
  assert.equal(meterOf([], { max_per_month: limit }).used.amount_minor, 0)
  assert.equal(meterOf(month.spent, {}), undefined)
  assert.equal(monthName(new Date('2027-01-31T23:30:00Z')), 'January')
})

test('the owner takes back what the agent did alone', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t, { acts: { acts }, month, matches: { groups: matchGroups } })
  const { page, sent, text } = await open('/owner/deals')
  assert.match(await text(), /Matches\s+Four could fit, one is very close[\s\S]*€340 of [^\n]* used[\s\S]*Also agreed: \$50[\s\S]*€264 earned[\s\S]*Made an offer for Freelance designer on Instagram[\s\S]*Said no to A video\s+Can’t be undone[\s\S]*Listed your place The Self-Employed Letter\s+Undone/)
  await page.getByText('Undo', { exact: true }).click()
  assert.match(await text(), /the talks about this deal end/)
  await page.getByRole('button', { name: 'Yes, take it back' }).click()
  await page.getByText('Done. “Freelance designer on Instagram” is taken back.').waitFor()
  assert.deepEqual(sent, [['POST', 'acts/act_offer/undo', null]])
})

test('approvals still show when the rest of the day can’t be loaded', { timeout: 60_000 }, async (t) => {
  const { text } = await (await signIn(t, { matches: undefined, acts: undefined, month: undefined }))('/owner/deals')
  assert.match(await text(), /One thing needs you[\s\S]*See what fits[\s\S]*could not be loaded[\s\S]*did on its own\s+This could not be loaded/)
})
