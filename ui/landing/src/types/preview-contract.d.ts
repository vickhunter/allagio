declare module '@/home/preview-contract.mjs' {
  export type PreviewVideo = {
    title: string | null
    channelName: string | null
    thumbnailUrl: string | null
    kind: 'video' | null
    durationS: number | null
  }
  export type PreviewArticle = {
    siteName: string | null
    title: string | null
    imageUrl: string | null
    publishedTime: string | null
  }
  export type PreviewX = {
    name: string | null
    handle: string | null
    avatarUrl: string | null
    verified: boolean | null
    createdAt: string | null
    metrics: { replies: number | null; reposts: number | null; likes: number | null; views: number | null }
    media: { type: 'image' | 'video'; kind: 'image' | 'video'; url: string; width: number | null; height: number | null; durationS: number | null }[]
    postUrl: string | null
    cardSource: 'syndication' | 'og' | 'none' | null
  }
  export function formatXTime(iso: string | null, now?: number): string | null
  export function formatXCount(value: number | null): string | null
  export function formatXDuration(seconds: number | null): string | null
  export function xTextRuns(text: string): { kind: 'text' | 'mention' | 'hash' | 'link'; text: string }[]
  export const previewCodes: string[]
  export function absoluteHttp(value: unknown): string
  export function proxyImageUrl(value: unknown): string | null
  export function parseXCard(body: unknown): PreviewX
  export function parseVideoCard(body: unknown): PreviewVideo | null
  export function parseArticleCard(body: unknown): PreviewArticle | null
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
    publicInfo?: boolean
    exampleLabel?: string
  } | null
  export function stripXCardText(text: string): string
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
      publicInfo?: boolean
      exampleLabel?: string
    } | null
    x: PreviewX
    video: PreviewVideo | null
    article: PreviewArticle | null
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
        publicInfo?: boolean
        exampleLabel?: string
      } | null
      x: PreviewX
      video: PreviewVideo | null
      article: PreviewArticle | null
    } | null
    applyUrl: string
    imageUrl?: string
  }
}
