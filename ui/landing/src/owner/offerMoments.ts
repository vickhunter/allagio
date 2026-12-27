import { reportedWork } from './confirmed.ts'
import { sidesOf } from './sides.ts'
import type { DealDetail, DealEvent, Obligation, Terms } from './types'
import { day, deadline, hasLink, money, placeName, price, speaker } from './wording.ts'

const openToAnswer = ['proposed', 'pending', 'awaiting']
const reportable = ['place', 'repost', 'comment']

export type OfferMoment = 'your_turn' | 'sent' | 'refused' | 'taken_back'

export function offerMoment(deal: DealDetail, events: DealEvent[]): OfferMoment | undefined {
  const open = openToAnswer.includes(deal.state)
  if (open && deal.your_turn) return 'your_turn'
  const offer = events.find(({ type }) => type === 'offer')
  if (!deal.request || !offer || speaker(offer, deal) !== 'You') return undefined
  if (open) return 'sent'
  if (deal.state !== 'declined') return undefined
  const no = events.findLast(({ type }) => type === 'decline')
  if (!no) return undefined
  return speaker(no, deal) === 'They' ? 'refused' : 'taken_back'
}

const mention = (terms?: Terms) => terms?.obligations?.find(({ action }) => action === 'place')
const payment = (terms?: Terms) => terms?.obligations?.find(({ action }) => action === 'pay')
const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)
const isDate = (value = '') => !Number.isNaN(Date.parse(value))

export const offeredPrice = ({ pay }: DealDetail) => (pay?.amount && !pay.rate_bps && pay.per === 'deal' ? money(pay.amount) : '')

export function offeredFacts({ terms, places, answer_by: answerBy }: DealDetail) {
  const work = mention(terms)
  const pay = payment(terms)
  const paid = pay && `${price(pay)}${pay.due && `, paid${deadline(pay.due)}${pay.after && !isDate(pay.due) ? ' after it’s out' : ''}`}`
  return [
    { name: 'Place', text: places?.find(({ obligation }) => obligation === work?.id)?.title || sentence(placeName(work?.space?.kinds?.[0])) },
    { name: 'Day', text: isDate(work?.due) ? day(work!.due!) : '' },
    { name: 'Price', text: paid || 'No money' },
    { name: 'Answer by', text: answerBy ? day(answerBy) : '', tone: 'now' as const },
  ].filter(({ text }) => text)
}

export const isPublic = ({ action, space }: Obligation) => action !== 'place' || !space?.kinds?.length || space.kinds.some((kind) => kind.startsWith('web.'))

export function waysToCount(work: Obligation) {
  const { proof = [] } = work
  const otherSideConfirms = proof.includes('attestation')
  return { otherSideConfirms, allagioLooks: (proof.includes('proof_url') || proof.includes('platform_check')) && (hasLink(work) || !otherSideConfirms) }
}

export function onlyTheyConfirm(deal: DealDetail) {
  const { isYours } = sidesOf(deal)
  return deal.terms?.obligations?.find((work) => isYours(work.by) && work.proof?.includes('attestation') && (!isPublic(work) || !hasLink(work)))
}

export function workToReport(deal: DealDetail) {
  if (deal.state !== 'active') return []
  const { isYours } = sidesOf(deal)
  return (deal.terms?.obligations ?? []).filter((work) => {
    const { state = 'pending', method } = reportedWork(deal, work.id).progress ?? {}
    const canReport = state === 'pending' || (state === 'claimed' && waysToCount(work).allagioLooks) || (state === 'failed' && method !== 'attestation')
    const isWaiting = deal.confirm?.some(({ obligation }) => obligation === work.id)
    return isYours(work.by) && reportable.includes(work.action) && !work.space?.kinds?.includes('app.slot') && canReport && !isWaiting
  })
}
