import type { RecordLine } from './DealRecord'
import { sidesOf } from './sides.ts'
import type { DealDetail, DealEvent, Obligation, ObligationProgress, Terms } from './types'
import { deadline, money, price } from './wording.ts'

export const attested = ({ method }: ObligationProgress) => method === 'attestation'

export function reportedWork({ terms, obligations = [] }: DealDetail, id: string) {
  return { work: terms?.obligations?.find((candidate) => candidate.id === id), progress: obligations.find((row) => row.id === id) }
}

const payments = (terms?: Terms) => terms?.obligations?.filter(({ action }) => action === 'pay') ?? []
const placements = (terms?: Terms) => terms?.obligations?.filter(({ action }) => action !== 'pay') ?? []
const isFixed = ({ per, amount, rate_bps: rate }: Obligation) => Boolean(amount) && !rate && !['click', 'conversion'].includes(per ?? '')

export const isYours = (deal: DealDetail, work?: Obligation) => Boolean(work && sidesOf(deal).isYours(work.by))

export const payBy = (deal: DealDetail, obligation: string) => deadline(payments(deal.terms).find(({ id }) => id === obligation)?.due)

export function whatIsDue(deal: DealDetail, workId: string) {
  const mine = isYours(deal, reportedWork(deal, workId).work)
  const due = payments(deal.terms).filter((pay) => isFixed(pay) && isYours(deal, pay) !== mine && (!pay.after || pay.after === workId))
  if (due.length === 0) return undefined
  const [first, ...rest] = due.map(({ due: by }) => deadline(by))
  const waitsForAll = due.some(({ after, per }) => !after && per !== 'placement')
  const othersDone = placements(deal.terms).every(({ id }) => id === workId || ['verified', 'waived'].includes(reportedWork(deal, id).progress?.state ?? ''))
  return { sum: due.map(price).join(' and '), by: rest.every((by) => by === first) ? first : '', allDone: !waitsForAll || othersDone }
}

export function isSettled({ terms, payouts = [] }: DealDetail) {
  const pays = payments(terms)
  return pays.length > 0 && pays.every((pay) => {
    const expected = pay.per === 'placement' && !pay.after ? placements(terms).filter(({ action }) => action === 'place').length : 1
    return isFixed(pay) && payouts.filter(({ obligation, state }) => obligation === pay.id && state === 'paid').length >= expected
  })
}

export function recordOf(deal: DealDetail, events: DealEvent[], id: string, last: RecordLine): RecordLine[] {
  const { work, progress } = reportedWork(deal, id)
  const agreed = events.find(({ type, state }) => type === 'deal' && state === 'active')
  const pays = payments(deal.terms)
  const sum = pays.length === 1 && pays[0].per !== 'placement' && isFixed(pays[0]) && pays[0].amount ? ` to ${money(pays[0].amount)}` : ''
  return [
    { on: agreed?.ts, text: `${(deal.parties?.length ?? 0) > 2 ? 'Everyone' : 'Both sides'} agreed${sum}` },
    { on: progress?.reported_at, text: isYours(deal, work) ? 'You reported it, and they were asked to confirm it' : 'They reported it' },
    last,
  ]
}
