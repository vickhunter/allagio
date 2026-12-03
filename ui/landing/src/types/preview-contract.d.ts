declare module '@/home/preview-contract.mjs' {
  export const previewCodes: string[]
  export function absoluteHttp(value: unknown): string
  export function safeImageUrl(value: unknown): string
  export function proxyImagePath(value: unknown): string
  export function tabForChannel(channel: string): string
  export function channelFitsTab(tab: string, channel: string): boolean
  export function parseOffer(raw: unknown): {
    id: string
    name: string
    blurb: string
    listingTrust: 'joined'
    applyUrl: string
  } | null
  export function normalizeCardText(channel: string, text: string): string
  export function showCardTitle(channel: string, title: string, text: string): boolean
  export function parsePreviewCard(body: unknown): {
    channel: string
    author: string
    handle?: string
    avatarUrl?: string
    text: string
    title: string
    imageUrl: string
    url: string
    offer: {
      id: string
      name: string
      blurb: string
      listingTrust: 'joined'
      applyUrl: string
    } | null
  } | null
  export function parsePreviewIssue(status: number, body: unknown): { code: string; channel: string }
  export function previewView(tab: string, status: number, body: unknown, wire?: unknown): {
    kind: string
    code?: string
    lines: string[]
    card: {
      channel: string
      author: string
      handle?: string
      avatarUrl?: string
      text: string
      title: string
      imageUrl: string
      url: string
      offer: {
        id: string
        name: string
        blurb: string
        listingTrust: 'joined'
        applyUrl: string
      } | null
    } | null
    applyUrl: string
    imageUrl?: string
  }
}
