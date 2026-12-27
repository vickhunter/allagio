import type { AskFacts } from '@/owner/types'
import { money, placeName } from '@/owner/wording'

export type MarketRequest = { id: string; asks: AskFacts & { title: string }; expires_at: string }

const shownAtOnce = 6

export const isRequestId = (id: string) => id.startsWith('req_')

export const requestHref = (id: string) => `/marketplace/${encodeURIComponent(id)}`

export async function fetchRequests(text: string): Promise<MarketRequest[]> {
  const response = await fetch(`/v1/requests?${new URLSearchParams({ text, limit: String(shownAtOnce) })}`)
  if (!response.ok) throw new Error('requests unavailable')
  const { requests } = await response.json() as { requests: { request: MarketRequest }[] | null }
  return requests?.map(({ request }) => request) ?? []
}

export async function fetchRequest(id: string): Promise<MarketRequest | null> {
  const response = await fetch(`/v1/requests/${encodeURIComponent(id)}`)
  if (response.status === 404) return null
  if (!response.ok) throw new Error('request unavailable')
  return (await response.json() as { request: MarketRequest }).request
}

export const wantedPlaces = ({ asks }: MarketRequest) => asks.space_kinds?.map(placeName).join(' or ') ?? ''

export const requestPrice = ({ asks }: MarketRequest) => (asks.price ? money(asks.price) : 'up to you')

export const lastDay = ({ expires_at: ends }: MarketRequest) => new Date(ends).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })
