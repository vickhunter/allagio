import { attested, isYours, reportedWork, whatIsDue } from './confirmed.ts'
import type { RecordLine } from './DealRecord'
import type { CheckReview, Deal, DealDetail, Dispute, Obligation, Payout, WayOut } from './types'
import { day, price } from './wording.ts'

const dayInMs = 24 * 60 * 60 * 1000
const newsLasts = 7 * dayInMs
const reviewDays = 30

export type DisputeMoment =
  | 'asked' | 'sent' | 'talking' | 'yours' | 'theirs' | 'suggested'
  | 'gone' | 'unreadable'
  | 'back' | 'failed' | 'found' | 'settled' | 'withdrawn' | 'unsettled' | 'unpaid'
  | 'reviewing' | 'corrected' | 'stands'

const latest = (reviews: CheckReview[] = []) => reviews.at(-1)

export function theirProposal({ agreed_by: agreedBy, way_out: wayOut, ways_out: waysOut }: Dispute) {
  return agreedBy.includes('them') && !agreedBy.includes('you') && wayOut && waysOut.includes(wayOut) ? wayOut : undefined
}

const isSuggested = ({ suggested, ways_out: waysOut }: Dispute) => Boolean(suggested && waysOut.includes(suggested))

function openMoment(dispute: Dispute, unreadable: boolean): DisputeMoment {
  const { opened_by: openedBy, agreed_by: agreedBy, answered_at: answered, repair_by: repairBy } = dispute
  if (isSuggested(dispute)) return 'suggested'
  if (repairBy) {
    if (theirProposal(dispute)) return 'theirs'
    return unreadable ? 'unreadable' : 'gone'
  }
  if (!answered && openedBy !== 'allagio') return openedBy === 'them' ? 'asked' : 'sent'
  if (agreedBy.includes('you')) return 'yours'
  return theirProposal(dispute) ? 'theirs' : 'talking'
}

function endedMoment(dispute: Dispute, isPayment: boolean): DisputeMoment {
  const { outcome, found, repair_by: repairBy, reviews } = dispute
  if (isSuggested(dispute)) return 'suggested'
  const review = latest(reviews)
  if (review) return !review.answered_at ? 'reviewing' : review.corrected ? 'corrected' : 'stands'
  if (outcome === 'checked') return !found ? 'failed' : repairBy ? 'back' : 'found'
  if (outcome === 'settled' || outcome === 'withdrawn') return outcome
  return isPayment ? 'unpaid' : 'unsettled'
}

export function momentOf(deal: DealDetail, dispute: Dispute): DisputeMoment {
  const { work, progress } = reportedWork(deal, dispute.obligation)
  return dispute.ended_at ? endedMoment(dispute, work?.action === 'pay') : openMoment(dispute, Boolean(progress?.unread_since))
}

export const waitsForYou = (dispute: Dispute) => (dispute.ended_at ? isSuggested(dispute) : ['asked', 'theirs', 'suggested'].includes(openMoment(dispute, false)))

function stillMatters(deal: DealDetail, dispute: Dispute, now: number) {
  const { progress } = reportedWork(deal, dispute.obligation)
  const review = latest(dispute.reviews)
  if (review && !review.answered_at) return true
  if (dispute.outcome === 'not_settled') return Boolean(progress?.unsettled)
  if (dispute.outcome === 'checked' && !dispute.found && !review?.corrected) return progress?.state === 'failed'
  return now - Date.parse(review?.answered_at ?? dispute.ended_at ?? '') < newsLasts
}

export function shownDispute(deal: DealDetail, now = Date.now()) {
  if (deal.state !== 'active' && deal.state !== 'disputed') return undefined
  const newestFirst = [...(deal.disputes ?? [])].reverse()
  const open = newestFirst.filter(({ ended_at: ended }) => !ended)
  const toRepair = (dispute: Dispute) => dispute.repair_by && isYours(deal, reportedWork(deal, dispute.obligation).work)
  const overtaken = (dispute: Dispute) => newestFirst.some((other) => other.obligation === dispute.obligation && other.opened_at > dispute.opened_at)
  const reportedAgain = (dispute: Dispute) => dispute.outcome !== 'not_settled' && deal.confirm?.some(({ obligation }) => obligation === dispute.obligation)
  return open.find(toRepair) ?? newestFirst.find(waitsForYou) ?? open[0]
    ?? newestFirst.find((dispute) => !overtaken(dispute) && !reportedAgain(dispute) && stillMatters(deal, dispute, now))
}

export function disputeAsks(deals: Deal[]) {
  return deals.flatMap(({ id, owner_id: ownerId, title, disputes = [] }) => {
    const ask = { deal: id, href: dealHref({ id, owner_id: ownerId }), ownerId, title }
    const waiting = disputes.find(waitsForYou)
    if (!waiting) return []
    const by = waiting.ended_at ? '' : ` The dispute ends on ${day(waiting.ends_at)}.`
    if (waiting.suggested) return { ...ask, headline: 'Your agent suggests a way out.', why: `It waits for your yes.${by}` }
    if (waiting.answered_at || waiting.repair_by) return { ...ask, headline: 'They propose a way out.', why: `It counts only when you agree.${by}` }
    return { ...ask, headline: 'They opened a dispute.', why: `Please answer by ${day(waiting.answer_by ?? waiting.ends_at)}. No answer is never a yes.` }
  })
}

type DealAddress = Pick<Deal, 'id' | 'owner_id'>

export function dealHref({ id, owner_id: ownerId }: DealAddress, extra: Record<string, string> = {}) {
  const query = new URLSearchParams({ ...(ownerId && { owner: ownerId }), ...extra }).toString()
  return `/owner/deals/${encodeURIComponent(id)}${query && `?${query}`}`
}

export const openDisputeHref = (deal: DealAddress, obligation = '') => dealHref(deal, { dispute: obligation })

export function partName(work?: Obligation) {
  if (work?.action === 'pay') return 'the payment'
  if (work?.action === 'repost') return 'the repost'
  if (work?.action === 'comment') return 'the comment'
  if (work?.action !== 'place') return 'this part'
  if (work.space?.kinds?.includes('app.slot')) return 'the card'
  return work.space?.kinds?.some((kind) => kind.startsWith('social.')) ? 'the post' : 'the mention'
}

export const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

export function moneyFor(deal: DealDetail, obligation: string) {
  const { work } = reportedWork(deal, obligation)
  return work?.action === 'pay' ? price(work) : whatIsDue(deal, obligation)?.sum
}

export const wayOutNames: Record<WayOut, string> = { pay: 'Pay', redo: 'Do it again', void: 'End this part', none: 'Change nothing' }

export function wayOutText(deal: DealDetail, obligation: string, wayOut: WayOut) {
  const { work, progress } = reportedWork(deal, obligation)
  const mine = isYours(deal, work)
  const sum = moneyFor(deal, obligation) ?? 'what was agreed'
  const part = partName(work)
  if (wayOut === 'none') return 'The deal stays as it is.'
  if (wayOut === 'redo') return mine ? 'You do it once more, then report it again.' : 'They do it once more, then report it again.'
  if (work?.action === 'pay') return wayOut === 'pay' ? `${mine ? 'You pay' : 'They pay'} the ${sum}.` : 'This payment is no longer owed. The rest of the deal goes on.'
  if (wayOut === 'pay') return `${mine ? 'They pay' : 'You pay'} ${sum} for ${part} as it is.`
  if (progress?.state === 'verified') return `Allagio found ${part}, so what is due for it stays due. The dispute ends.`
  return `Nothing is owed for ${part}. The rest of the deal goes on.`
}

export type Part = { obligation: string; claim: string; name: string; detail: string; wayOut: WayOut }

const notHeld = ({ state }: Payout) => state === 'payable' || state === 'sent'

function partsOf(deal: DealDetail, work: Obligation): Part[] {
  const { progress } = reportedWork(deal, work.id)
  const part = { obligation: work.id, name: sentence(partName(work)) }
  const mine = isYours(deal, work)
  if (work.action === 'pay') {
    const payouts = deal.payouts?.filter(({ obligation }) => obligation === work.id) ?? []
    if (mine) return payouts.some(({ state }) => state === 'sent') ? [{ ...part, claim: 'other', detail: 'I paid, and they didn’t confirm it.', wayOut: 'none' }] : []
    return payouts.some(notHeld) ? [{ ...part, claim: 'not_paid', detail: 'The money was due and didn’t arrive.', wayOut: 'pay' }] : []
  }
  if (mine) {
    if (progress?.state === 'failed' && attested(progress)) return [{ ...part, claim: 'bad_receipt', detail: 'I did it, and they said it didn’t happen.', wayOut: 'pay' }]
    return progress?.state === 'claimed' ? [{ ...part, claim: 'other', detail: 'I did it, and they didn’t confirm it.', wayOut: 'pay' }] : []
  }
  if (progress?.state !== 'verified') return [{ ...part, claim: 'not_done', detail: 'They didn’t do it.', wayOut: 'redo' }]
  return [
    { ...part, claim: 'removed_early', detail: 'It’s gone, or the text, link or label is missing.', wayOut: 'redo' },
    { ...part, claim: 'content_mismatch', detail: 'It’s there, but it isn’t what we agreed.', wayOut: 'redo' },
  ]
}

export function disputableParts(deal: DealDetail): Part[] {
  return deal.terms?.obligations?.flatMap((work) => partsOf(deal, work)).filter(({ obligation, claim }) => deal.claims?.[obligation]?.includes(claim)) ?? []
}

const claims: Record<string, (part: string) => string> = {
  not_done: (part) => `${sentence(part)} wasn’t done`,
  removed_early: (part) => `${sentence(part)} is gone or not complete`,
  disclosure_missing: () => 'The label that says it’s sponsored is missing',
  content_mismatch: (part) => `${sentence(part)} isn’t what was agreed`,
  not_paid: () => 'The payment didn’t arrive',
  invalid_traffic: () => 'The visits aren’t real',
  bad_receipt: (part) => `${sentence(part)} was done, and the answer says it wasn’t`,
}

export const claimText = (claim: string, part: string) => claims[claim]?.(part) ?? `Something about ${part}`

export const linksIn = (dispute: Dispute) => dispute.notes.filter(({ by }) => by === 'them')
  .flatMap(({ evidence = [] }) => evidence.flatMap(({ url }) => (url?.startsWith('https://') ? [url] : [])))

const names = { you: 'You', them: 'They', allagio: 'Allagio' }

export function disputeRecord(deal: DealDetail, dispute: Dispute): RecordLine[] {
  const { work, progress } = reportedWork(deal, dispute.obligation)
  const { opened_by: openedBy, opened_at: openedAt, repair_by: repairBy, answer_by: answerBy, answered_at: answeredAt, ended_at: endedAt, ends_at: endsAt, outcome } = dispute
  const part = partName(work)
  const review = latest(dispute.reviews)
  const found = foundBefore(dispute)
  const lines: (RecordLine | false | undefined)[] = [
    !endedAt && { on: progress?.gone_since, text: `${sentence(part)} not found` },
    openedBy === 'allagio'
      ? { on: openedAt, text: repairBy || endedAt ? 'Still not found' : `A dispute about ${part} was opened` }
      : { on: openedAt, text: `${names[openedBy]} opened a dispute about ${part}` },
    { on: answeredAt, text: openedBy === 'you' ? 'They answered' : 'You answered' },
    !endedAt && !answeredAt && !repairBy && { on: answerBy, text: openedBy === 'you' ? 'Last day for their answer' : 'Last day for your answer' },
    Boolean(endedAt) && !answeredAt && outcome === 'not_settled' && { on: answerBy, text: openedBy === 'you' ? 'No answer from them' : 'No answer from you' },
    !endedAt && !repairBy && { on: endsAt, text: 'The dispute ends' },
    !endedAt && { on: repairBy, text: 'Last day to put it back' },
    { on: endedAt, text: endingLine(dispute, part) },
    review && { on: review.asked_at, text: `${names[review.asked_by]} asked for another look` },
    review && (review.answered_at
      ? { on: review.answered_at, text: review.corrected ? 'The check was wrong. Corrected' : 'The check was right' }
      : { on: review.answer_by, text: 'Last day for our answer' }),
  ]
  const shown = lines.filter((line): line is RecordLine => Boolean(line && line.on))
  const last = outcome === 'checked' && !found && !review ? 'bad' : 'now'
  const marked = endedAt ? shown.length - 1 : shown.findIndex(({ on }) => on === (repairBy ?? answerBy))
  return shown.map((line, at) => (at === marked ? { ...line, tone: last } : line))
}

const foundBefore = ({ found, reviews = [] }: Dispute) => reviews.reduce((seen, { corrected }) => (corrected ? !seen : seen), found)

function endingLine(dispute: Dispute, part: string) {
  const { outcome, repair_by: repairBy, opened_by: openedBy } = dispute
  if (outcome === 'withdrawn') return openedBy === 'you' ? 'You withdrew it' : 'They withdrew it'
  if (outcome === 'settled') return 'Settled, both agreed'
  if (outcome === 'not_settled') return 'Not settled'
  if (foundBefore(dispute)) return repairBy ? 'Found again' : `Checked, ${part} found`
  return repairBy ? 'Not put back' : `Checked, ${part} not found`
}

export const reviewUntil = ({ ended_at: ended }: Dispute) => day(new Date(Date.parse(ended ?? '') + reviewDays * dayInMs).toISOString())

export const lastReview = (dispute: Dispute) => latest(dispute.reviews)

export function endingNews(deal: DealDetail, dispute: Dispute) {
  const { ended_at: ended, opened_at: opened } = dispute
  const part = partName(reportedWork(deal, dispute.obligation).work)
  return ended ? `${endingLine(dispute, part)}, ${day(ended)}` : `Open since ${day(opened)}`
}
