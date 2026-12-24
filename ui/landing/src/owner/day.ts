import type { Approval, Deal } from './types'

const openStates = ['proposed', 'pending', 'awaiting', 'active', 'disputed']
const dayInMs = 24 * 60 * 60 * 1000

export type Ask = { href: string; step: string; title: string; reasons?: string[]; side?: Deal['side']; pay?: Deal['pay'] }

export function openAsks(deals: Deal[], approvals: Approval[]): Ask[] {
  return approvals.map(({ id, kind, deal_id, step, title, reasons }) => {
    const deal = deals.find((candidate) => candidate.id === deal_id)
    return { href: kind === 'deal' ? `/owner/deals/${deal_id}` : `/owner/deals?ask=${encodeURIComponent(id)}`, step, title, reasons, side: deal?.side, pay: deal?.pay }
  })
}

export const askedDeals = (approvals: Approval[]) => approvals.filter(({ kind }) => kind === 'deal').map(({ deal_id: id }) => id)

export function splitDay(deals: Deal[], approvals: Approval[], now: number) {
  const asked = askedDeals(approvals)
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
