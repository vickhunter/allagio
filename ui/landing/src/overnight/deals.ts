import type { DealStage } from './DealBoat'

type PublicDeal = { kind?: string; state?: string }
export type DealSummary = { name: string; stage: DealStage }

const kindNames: Record<string, string> = {
  affiliate: 'Referral program',
  sponsored: 'Sponsored mention',
  swap: 'Mention swap',
  link_exchange: 'Link exchange',
  repost: 'Repost',
  comment: 'Comment',
  cross_sell: 'Cross-promotion',
  partnership: 'Partnership',
}

const stages: Record<string, DealStage> = {
  proposed: 'bargaining',
  awaiting: 'waiting',
  active: 'agreed',
  completed: 'delivered',
}

export const exampleDeals: DealSummary[] = [
  { name: 'Referral program', stage: 'bargaining' },
  { name: 'Blog article', stage: 'agreed' },
  { name: 'Instagram post', stage: 'delivered' },
  { name: 'Newsletter mention', stage: 'looking' },
]

export function summarizeDeals(deals: PublicDeal[]): DealSummary[] {
  return deals.flatMap(({ kind = '', state = '' }) => {
    const name = kindNames[kind]
    const stage = stages[state]
    return name && stage ? [{ name, stage }] : []
  })
}

export async function fetchRecentDeals(signal?: AbortSignal): Promise<DealSummary[]> {
  const response = await fetch('/v1/deals/recent', { signal })
  if (!response.ok) throw new Error(`recent deals answered ${response.status}`)
  const body: { deals?: PublicDeal[] } = await response.json()
  return summarizeDeals(body.deals ?? [])
}
