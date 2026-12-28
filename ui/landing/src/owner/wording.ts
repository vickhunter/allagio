import type { AskFacts, Confirmation, Deal, DealEvent, Money, Obligation, ObligationProgress, Pay } from './types'

const placeNames: Record<string, string> = {
  'web.article': 'an article',
  'web.page': 'a web page',
  'newsletter.issue': 'a newsletter issue',
  'newsletter.dedicated': 'a newsletter of its own',
  'social.post': 'a social post',
  'social.reply': 'a social reply',
  'social.profile': 'a social profile',
  'video.description': 'a video description',
  'video.segment': 'a video',
  'audio.segment': 'a podcast',
  'audio.notes': 'podcast notes',
  'community.post': 'a community post',
  'app.slot': 'a spot in an app',
}

export const placeName = (kind = '') => placeNames[kind] ?? 'a place'

const numbers = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten']

export function counted(count: number, one = '') {
  const number = numbers[count] ?? String(count)
  return one ? `${number} ${one}${count === 1 ? '' : 's'}` : number
}

const durationUnits: Record<string, string> = { Y: 'year', M: 'month', W: 'week', D: 'day' }

export function money({ amount_minor, currency }: Money) {
  const digits = new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2
  const value = amount_minor / 10 ** digits
  return new Intl.NumberFormat('en', { style: 'currency', currency, minimumFractionDigits: Number.isInteger(value) ? 0 : digits }).format(value)
}

export function price({ per, amount, rate_bps }: Pay) {
  const value = [amount && money(amount), rate_bps && `${rate_bps / 100}%`].filter(Boolean).join(' and ')
  if (!value) return ''
  if (per === 'conversion') return `${value} ${rate_bps ? 'of each sale' : 'for each sale'}`
  if (per === 'click') return `${value} for each click`
  if (per === 'placement') return `${value} for each mention`
  return value
}

function duration(value: string) {
  const match = /^P(\d+)([YMWD])$/.exec(value)
  if (!match) return ''
  const unit = durationUnits[match[2]]
  return `${match[1]} ${unit}${match[1] === '1' ? '' : 's'}`
}

const wholeDay = /^\d{4}-\d\d-\d\d(T(00:00:00|23:59:59)(\.0+)?Z)?$/

export function day(value: string) {
  return new Date(value).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', timeZone: wholeDay.test(value) ? 'UTC' : undefined })
}

export function deadline(due?: string) {
  if (!due) return ''
  const wait = duration(due)
  if (wait) return ` within ${wait}`
  return Number.isNaN(Date.parse(due)) ? '' : ` by ${day(due)}`
}

const host = (address: string) => {
  try {
    return new URL(address).host.replace(/^www\./, '')
  } catch {
    return address
  }
}

function placement({ space, content, destination, count = 1, clicks, due, keep }: Obligation) {
  const place = space?.kinds?.map((kind) => placeNames[kind]).find(Boolean)
  const inApp = space?.kinds?.includes('app.slot')
  const what = inApp ? 'Show a card' : count > 1 ? `Publish ${count} mentions` : 'Publish a mention'
  const link = destination ? ` with a link to ${host(destination)}` : content?.link || content?.direct ? ' with a link' : ''
  const kept = keep && duration(keep) ? `, and keep it there for ${duration(keep)}` : ''
  const reached = clicks ? `, until ${clicks.toLocaleString('en')} people have clicked` : ''
  return `${what}${place ? ` in ${place}` : ''}${link}${deadline(due)}${kept}${reached}`
}

export function promise(obligation: Obligation) {
  const { action, target, credits, due, cap } = obligation
  if (action === 'place') return placement(obligation)
  if (action === 'pay') return `Pay ${price(obligation) || 'what was agreed'}${cap ? `, ${money(cap)} at most` : ''}${deadline(due)}, straight to the other side`
  if (action === 'repost') return `Repost ${target ? host(target) : 'their post'}${deadline(due)}`
  if (action === 'comment') return `Comment on ${target ? host(target) : 'their post'}${deadline(due)}`
  if (action === 'credit') return `Give ${credits?.toLocaleString('en') ?? ''} credits`
  if (action === 'share') return `Share totals, never personal data${deadline(due)}`
  return `Do “${action}”${deadline(due)}`
}

export function promiseDetails({ action, content = {} }: Obligation, label?: string) {
  const { brief, copy, must_include: mustInclude = [] } = content
  return [
    action === 'place' && label && `Marked “${label}”`,
    brief,
    copy && `“${copy}”`,
    mustInclude.length > 0 && `Must include ${mustInclude.map((text) => `“${text}”`).join(', ')}`,
  ].filter((detail): detail is string => Boolean(detail))
}

export const hasLink = ({ destination, content }: Partial<Obligation>) => Boolean(destination || content?.link || content?.direct)

export const cannotLook = ({ space, ...work }: Partial<Obligation> = {}) => {
  if (space?.kinds?.some((kind) => kind.startsWith('web.')) && !hasLink(work)) return 'Allagio has no link to look for'
  const place = space?.kinds?.map((kind) => placeNames[kind]).find(Boolean)
  return place ? `Allagio can’t look inside ${place}` : 'Allagio couldn’t check it'
}

export function askHeadline(step: string, side?: Deal['side'], pay?: Pay) {
  if (step === 'accept') {
    const sum = pay?.amount && !pay.rate_bps && pay.per === 'deal' ? money(pay.amount) : ''
    if (sum && side === 'customers') return `They’ll do it for ${sum}.`
    if (sum && side === 'earning') return `They’ll pay you ${sum}.`
    return 'A deal is ready for your yes.'
  }
  if (step === 'propose' || step === 'negotiate') return 'Your agent wants to send this offer.'
  if (step === 'counter' || step === 'amend') return 'Your agent wants to ask for this change.'
  if (step === 'list') return 'Your agent wants to list this.'
  if (step === 'site_signup') return 'Your agent wants to open an account.'
  if (step === 'offer_match') return 'Your agent wants to look for offers for this article.'
  if (step === 'link_change') return 'Your agent wants to promote this product.'
  if (step === 'publish' || step === 'placement_publish' || step === 'execute') return 'Read this before it goes out.'
  if (step === 'pay' || step === 'settle' || step === 'payout') return 'A payment waits for your yes.'
  if (step === 'share') return 'Your agent wants to share this.'
  if (step === 'stop' || step === 'revoke') return 'Your agent wants to end this deal.'
  return 'Your agent needs an answer.'
}

const payoutActions: Record<string, string> = {
  confirm_received: 'Confirm that you received this payment',
  mark_paid: 'Mark this payment as paid',
  report_payment: 'Report that you paid this',
  save_profile: 'Change how you get paid',
  batch: 'Prepare a payment of what you earned',
}

function commission({ commission_type: type, commission_value_minor: value, currency }: NonNullable<AskFacts['terms']>) {
  if (!value) return ''
  if (type === 'percentage') return `${value / 100}% of the first sale to each customer`
  return currency ? `${money({ amount_minor: value, currency })} for the first sale to each customer` : ''
}

export function askFacts(facts: AskFacts) {
  const { action, amount, currency, terms, expires_at: expires } = facts
  const all: [string, string | undefined][] = [
    ['Looking for', facts.looking_for],
    ['In return', facts.gives],
    ['Place', facts.space_kinds?.map(placeName).join(', ')],
    ['Subjects', facts.topics?.map((topic) => topic.replace(/[._-]/g, ' ')).join(', ')],
    ['Price to discuss', facts.price && money(facts.price)],
    ['What', action && (payoutActions[action] ?? action)],
    ['Amount', amount && currency ? new Intl.NumberFormat('en', { style: 'currency', currency }).format(amount) : ''],
    ['Product', facts.product],
    ['Name', facts.name],
    ['Email', facts.email],
    ['Website', facts.domain],
    ['Page', facts.surface_url],
    ['Text', facts.copy],
    ['Marked as', facts.disclosure],
    ['You earn', terms && commission(terms)],
    ['Article', facts.context],
    ['Payment reference', facts.reference ?? facts.provider_reference],
    ['How you get paid', facts.instructions],
    ['Answer by', expires && day(expires)],
  ]
  return all.filter((fact): fact is [string, string] => Boolean(fact[1]))
}

const reasons: Record<string, string> = {
  step_ask: 'You asked to decide this yourself.',
  over_budget: 'It is above the most you allow.',
  over_threshold: 'It is above the amount where you want a say.',
  new_counterparty: 'You have never dealt with them before.',
  low_reputation: 'They have little history on Allagio.',
  category_outside: 'The subject is outside the ones you allow.',
  space_outside: 'The place is outside the ones you allow.',
  kind_outside: 'You have not allowed this kind of deal.',
  duration_over: 'It lasts longer than you allow.',
  mandate_expired: 'The permission you gave has run out.',
  claims_unchecked: 'What they say about the product has not been checked.',
}

export const whyItAsks = (codes: string[] = []) => codes.flatMap((code) => reasons[code] ?? []).join(' ') || 'Your agent needs your answer.'

const stateNews: Record<string, string> = {
  proposed: 'The offer is on the table',
  pending: 'Waiting for the others to join',
  awaiting: 'Waiting for a yes',
  active: 'Agreed. The work can start',
  completed: 'Done, and checked',
  disputed: 'One side says something is wrong',
  declined: 'Ended with a no',
  expired: 'Ran out of time',
  revoked: 'Called off',
}

export const isOverdue = ({ by }: Confirmation, now = Date.now()) => Date.parse(by) < now

const progressNames: Record<string, string> = {
  claimed: 'Reported, not checked yet',
  verified: 'Checked and found',
  failed: 'Checked and not found',
  revoked: 'Called off',
  waived: 'No longer needed',
}

export function progressNews({ state, method, unsettled, gone_since: gone }: Pick<ObligationProgress, 'state' | 'method' | 'unsettled' | 'gone_since'>, isYours: boolean, confirm?: Confirmation, now = Date.now()) {
  if (unsettled) return 'Not settled'
  if (gone && state === 'verified') return 'Found before, but not at the last look'
  if (method === 'attestation' && state === 'verified') return isYours ? 'They confirmed it' : 'Confirmed, without a check by Allagio'
  if (method === 'attestation' && state === 'failed') return isYours ? 'They say it didn’t happen' : 'Reported, then answered with a no'
  if (state !== 'claimed' || !confirm) return progressNames[state] ?? ''
  if (confirm.yours) return 'They say it’s done. Waiting for you to confirm'
  return isOverdue(confirm, now) ? 'Reported. They didn’t confirm it' : `Reported. They can confirm it until ${day(confirm.by)}`
}

export function dealNews({ state, waiting_on_you: agentsTurn, confirm = [] }: Pick<Deal, 'state' | 'waiting_on_you' | 'confirm'>, asked = false) {
  if (asked) return 'Waiting for you'
  if (confirm.length > 0) return 'Waiting for them to confirm'
  return agentsTurn ? 'Your agent’s turn' : stateNews[state] ?? state
}

const eventNews: Record<string, string> = {
  request: 'Asked for an offer.',
  offer: 'Made an offer.',
  counter: 'Asked for a change.',
  accept: 'Said yes.',
  decline: 'Said no.',
  execute: 'Reported the work as done.',
  revoke: 'Called it off.',
  payout: 'Updated the payment.',
  outcome: 'Reported a sale.',
  dispute: 'Said something is wrong.',
}

export function eventLine({ type, state = '', result, method, action }: DealEvent) {
  if (type === 'deal') return `${stateNews[state] ?? 'The deal changed'}.`
  if (type === 'receipt' && method === 'attestation') return result === 'verified' ? 'Confirmed that the work was done.' : 'Said the work was not done.'
  if (type === 'receipt' && result === 'partial') return 'Could not open the page. That counts against nobody.'
  if (type === 'dispute' && action === 'resolve') return 'Closed the dispute.'
  if (type === 'receipt') return result === 'verified' ? 'Checked the work and found it.' : 'Checked the work and did not find it.'
  return eventNews[type] ?? 'Sent a message.'
}

export function speaker(event: DealEvent, deal: Pick<Deal, 'counterparty' | 'parties'>) {
  const from = event.by ?? event.from
  if (from?.endsWith('/host')) return 'Allagio'
  const seat = deal.parties?.find(({ id }) => id === from)
  const theirs = seat ? !seat.you : from === deal.counterparty
  return theirs ? 'They' : 'You'
}
