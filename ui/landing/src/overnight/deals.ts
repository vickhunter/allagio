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
  traffic_swap: 'Traffic swap',
  data: 'Data sharing',
}

const stages: Record<string, DealStage> = {
  proposed: 'bargaining',
  pending: 'waiting',
  awaiting: 'waiting',
  active: 'agreed',
  disputed: 'agreed',
  completed: 'delivered',
}

export const exampleDeals: DealSummary[] = [
  { name: 'Referral program', stage: 'bargaining' },
  { name: 'Blog article', stage: 'agreed' },
  { name: 'Instagram post', stage: 'delivered' },
  { name: 'Newsletter mention', stage: 'looking' },
  { name: 'Blog article', stage: 'delivered' },
  { name: 'Podcast read', stage: 'looking' },
  { name: 'Newsletter mention', stage: 'bargaining' },
  { name: 'Referral program', stage: 'agreed' },
  { name: 'Banner on a blog', stage: 'agreed' },
  { name: 'Video mention', stage: 'bargaining' },
  { name: 'Newsletter mention', stage: 'delivered' },
  { name: 'Instagram post', stage: 'looking' },
]

export function summarizeDeals(deals: PublicDeal[]): DealSummary[] {
  return deals.flatMap(({ kind = '', state = '' }) => {
    const stage = stages[state]
    return stage ? [{ name: kindNames[kind] ?? 'Deal', stage }] : []
  })
}

export async function fetchRecentDeals(signal?: AbortSignal): Promise<DealSummary[]> {
  const response = await fetch('/v1/deals/recent', { signal })
  if (!response.ok) throw new Error(`recent deals answered ${response.status}`)
  const body: { deals?: PublicDeal[] } = await response.json()
  return summarizeDeals(body.deals ?? [])
}
