import { disputeAsks } from './disputes.ts'
import { needsYou, tradeNews, type Trade } from './trades.ts'
import type { Approval, Deal } from './types'
import { askHeadline, isOverdue, whyItAsks } from './wording.ts'

export const openStates = ['proposed', 'pending', 'awaiting', 'active', 'disputed']
const dayInMs = 24 * 60 * 60 * 1000

export type Ask = { href: string; ownerId?: string; headline: string; title: string; why: string }

export function openAsks(deals: Deal[], approvals: Approval[]): Ask[] {
  return approvals.map(({ id, owner_id: ownerId, kind, deal_id, step, title, reasons }) => {
    const owner = ownerId && { owner: ownerId }
    const dealQuery = owner ? `?${new URLSearchParams(owner)}` : ''
    const deal = deals.find((candidate) => candidate.id === deal_id && candidate.owner_id === ownerId)
    return {
      href: kind === 'deal' ? `/owner/deals/${deal_id}${dealQuery}` : `/owner/deals?${new URLSearchParams({ ask: id, ...owner })}`,
      ownerId,
      headline: askHeadline(step, deal?.side, deal?.pay),
      title,
      why: whyItAsks(reasons),
    }
  })
}

export function answerAsks(deals: Deal[], approvals: Approval[]): (Ask & { dealId: string })[] {
  const isAsked = ({ id, owner_id: ownerId }: Deal) => approvals.some((approval) => approval.deal_id === id && approval.owner_id === ownerId)
  return deals.filter((deal) => deal.your_turn && !isAsked(deal)).map(({ id, owner_id: ownerId, title, side, pay }) => ({
    dealId: id, href: `/owner/deals/${id}${ownerId ? `?${new URLSearchParams({ owner: ownerId })}` : ''}`, ownerId, headline: askHeadline('accept', side, pay), title, why: 'They made this offer, and only you can answer it.',
  }))
}

export function tradeAsks(trades: Trade[]): Ask[] {
  return trades.filter(needsYou).map((trade) => {
    const { headline, detail } = tradeNews(trade)
    return { href: `/owner/deals/${trade.id}`, ownerId: trade.owner_id, headline, title: trade.title, why: detail }
  })
}

export function confirmAsks(deals: Deal[], now: number): Ask[] {
  return deals.filter((deal) => disputeAsks([deal]).length === 0).flatMap(({ id, owner_id: ownerId, title, confirm = [] }) => {
    const ask = { href: `/owner/deals/${id}${ownerId ? `?${new URLSearchParams({ owner: ownerId })}` : ''}`, ownerId, title }
    if (confirm.some(({ yours }) => yours)) return { ...ask, headline: 'Did they do it?', why: 'They say it’s done, and Allagio couldn’t check it. Only you can confirm it.' }
    if (confirm.some((asked) => isOverdue(asked, now))) return { ...ask, headline: 'They didn’t confirm your work.', why: 'They had 7 days. No answer isn’t a yes, and you can open a dispute.' }
    return []
  })
}

export function askedDeals(deals: Deal[], approvals: Approval[], trades: Trade[], now: number) {
  const toConfirm = deals.filter((deal) => confirmAsks([deal], now).length > 0 || disputeAsks([deal]).length > 0).map(({ id }) => id)
  return [...toConfirm, ...approvals.filter(({ kind }) => kind === 'deal').map(({ deal_id: id }) => id), ...trades.filter(needsYou).map(({ id }) => id)]
}

export function splitDay(deals: Deal[], asked: (string | undefined)[], now: number) {
  const others = deals.filter(({ id }) => !asked.includes(id))
  const isRecent = (deal: Deal) => now - Date.parse(deal.updated_at) < dayInMs
  return {
    recent: others.filter(isRecent),
    underWay: others.filter((deal) => !isRecent(deal) && openStates.includes(deal.state)),
  }
}

export const nightTitle = (hour: number) => (hour < 12 ? 'While you slept' : 'Since yesterday')

export const greeting = (hour: number) => (hour < 12 ? 'Good morning.' : hour < 18 ? 'Good afternoon.' : 'Good evening.')

export function dayHeadline(weekday: string, asks: number) {
  if (asks === 0) return `${weekday}. Nothing needs you.`
  return asks === 1 ? `${weekday}. One thing needs you.` : `${weekday}. ${asks} things need you.`
}
