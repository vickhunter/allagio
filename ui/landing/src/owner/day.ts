import { needsYou, tradeNews, type Trade } from './trades.ts'
import type { Approval, Deal } from './types'
import { askHeadline, whyItAsks } from './wording.ts'

const openStates = ['proposed', 'pending', 'awaiting', 'active', 'disputed']
const dayInMs = 24 * 60 * 60 * 1000

export type Ask = { href: string; headline: string; title: string; why: string }

export function openAsks(deals: Deal[], approvals: Approval[]): Ask[] {
  return approvals.map(({ id, kind, deal_id, step, title, reasons }) => {
    const deal = deals.find((candidate) => candidate.id === deal_id)
    return {
      href: kind === 'deal' ? `/owner/deals/${deal_id}` : `/owner/deals?ask=${encodeURIComponent(id)}`,
      headline: askHeadline(step, deal?.side, deal?.pay),
      title,
      why: whyItAsks(reasons),
    }
  })
}

export function tradeAsks(trades: Trade[]): Ask[] {
  return trades.filter(needsYou).map((trade) => {
    const { headline, detail } = tradeNews(trade)
    return { href: `/owner/deals/${trade.id}`, headline, title: trade.title, why: detail }
  })
}

export function askedDeals(approvals: Approval[], trades: Trade[]) {
  return [...approvals.filter(({ kind }) => kind === 'deal').map(({ deal_id: id }) => id), ...trades.filter(needsYou).map(({ id }) => id)]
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
