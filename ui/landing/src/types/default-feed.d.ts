declare module '@/home/default-feed.mjs' {
  export const approvedOfferNames: string[]
  export const defaultFeed: DefaultPost[]
  export function feedFor(channel: string): DefaultPost[]
  export function parseDefaultOffers(body: unknown): Record<string, { name: string; blurb: string; applyUrl: string }>
  export function feedOffer(item: DefaultPost, seed: Record<string, { name?: string; blurb: string; applyUrl: string }> | null | undefined): {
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
    offerKey: string
    offerName: string
  }
}
