import type { RecordLine } from './DealRecord'
import { sidesOf } from './sides.ts'
import type { DealDetail, DealEvent, Obligation, ObligationProgress } from './types'
import { deadline, money, price } from './wording.ts'

export const attested = ({ method }: ObligationProgress) => method === 'attestation'

export function reportedWork({ terms, obligations = [] }: DealDetail, id: string) {
  return { work: terms?.obligations?.find((candidate) => candidate.id === id), progress: obligations.find((row) => row.id === id) }
}

function payment({ terms, side }: DealDetail) {
  return side && terms?.obligations?.find(({ action }) => action === 'pay')
}

export const payBy = (deal: DealDetail) => deadline(payment(deal)?.due)

export function whatIsDue(deal: DealDetail, confirmed: string) {
  const pay = payment(deal)
  if (!pay) return undefined
  const waitsFor = (id: string) => (pay.after ? pay.after === id : pay.per !== 'placement')
  const others = deal.terms?.obligations?.filter(({ id, action }) => action !== 'pay' && id !== confirmed && waitsFor(id)) ?? []
  const allDone = others.every(({ id }) => deal.obligations?.some((row) => row.id === id && ['verified', 'waived'].includes(row.state)))
  return { sum: price(pay) || 'what you agreed', by: deadline(pay.due), allDone }
}

export function recordOf(deal: DealDetail, events: DealEvent[], id: string, last: RecordLine): RecordLine[] {
  const { work, progress } = reportedWork(deal, id)
  const agreed = events.find(({ type, state }) => type === 'deal' && state === 'active')
  const amount = payment(deal)?.amount
  return [
    { on: agreed?.ts, text: `Both sides agreed${amount ? ` to ${money(amount)}` : ''}` },
    { on: progress?.reported_at, text: isYours(deal, work) ? 'You reported it, and they were asked to confirm it' : 'They reported it' },
    last,
  ]
}

export const isYours = (deal: DealDetail, work?: Obligation) => Boolean(work && sidesOf(deal).isYours(work.by))
