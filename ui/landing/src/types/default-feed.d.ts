declare module '@/home/default-feed.mjs' {
  export const defaultFeed: DefaultPost[]
  export function feedFor(channel: string): DefaultPost[]
  export function canonicalPostKey(raw: unknown): string
  export function parseDefaultOffers(body: unknown): Record<string, { name: string; blurb: string; applyUrl: string }>
  export function parseDefaultPairings(body: unknown): { url: string; key: string }[]
  export function pairingKey(url: unknown, pairings: { url: string; key: string }[] | null | undefined): string
  export function feedOffer(
    item: { url?: string } | null | undefined,
    seed: Record<string, { name?: string; blurb: string; applyUrl: string }> | null | undefined,
    pairings: { url: string; key: string }[] | null | undefined,
  ): {
    name: string
    blurb: string
    applyUrl: string
  } | null
  type DefaultPost = {
    channel: 'blog' | 'x'
    url: string
    title: string
    text: string
    author: string
    date: string
    dateLabel: string
  }
}
